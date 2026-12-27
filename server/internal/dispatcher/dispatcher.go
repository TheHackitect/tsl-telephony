package dispatcher

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/TheHackitect/tsl-telephony/server/internal/realtime"
	"github.com/TheHackitect/tsl-telephony/server/internal/security"
	"github.com/TheHackitect/tsl-telephony/server/internal/storage"
)

type Candidate struct {
	Gateway    storage.Gateway
	SIM        storage.GatewaySIM
	HourlyUsed int
	DailyUsed  int
}

type SendOptions struct {
	APIKeyID          string
	PoolIDOrSlug      string
	Strategy          string // random | round_robin | least_used | carrier_match | sticky_conversation | pinned
	PinnedGatewayID   string
	PinnedSIMSlot     int // 0 = auto, 1 = SIM1, 2 = SIM2
	Mode              string // otp | transactional | marketing | conversation
	To                string
	ContactName       string
	Body              string
	DeleteAfterSend   *bool
	TrackConversation *bool
	CampaignID        string
	WebhookURL        string
	Metadata          map[string]any
	ExcludeSIMIDs     map[string]bool
	Retries           int
}

type BulkRecipient struct {
	To   string            `json:"to"`
	Name string            `json:"name,omitempty"`
	Vars map[string]string `json:"vars,omitempty"`
}

type Dispatcher struct {
	store     *storage.Store
	hub       *realtime.Hub
	box       *security.SecretBox
	rrCounter atomic.Uint64
	http      *http.Client
	mu        sync.Mutex
	failedMap map[string]map[string]bool // messageID -> set of failed simIDs
}

func New(store *storage.Store, hub *realtime.Hub, box *security.SecretBox) *Dispatcher {
	return &Dispatcher{
		store:     store,
		hub:       hub,
		box:       box,
		http:      &http.Client{Timeout: 10 * time.Second},
		failedMap: make(map[string]map[string]bool),
	}
}

func (d *Dispatcher) SelectCandidate(opts SendOptions) (*Candidate, error) {
	poolID := ""
	strategy := strings.ToLower(strings.TrimSpace(opts.Strategy))
	if opts.PoolIDOrSlug != "" {
		if p, err := d.store.ResolvePool(opts.PoolIDOrSlug); err == nil {
			poolID = p.ID
			if strategy == "" {
				strategy = p.DefaultStrategy
			}
		}
	}
	if strategy == "" {
		strategy = "random"
	}

	gateways, err := d.store.ListGateways(poolID)
	if err != nil {
		return nil, err
	}
	// Fallback to all pools if poolID was empty or default had none and user didn't pin a custom pool
	if len(gateways) == 0 && opts.PoolIDOrSlug == "" {
		gateways, _ = d.store.ListGateways("")
	}

	now := time.Now().UTC()
	hourAgo := now.Add(-1 * time.Hour)
	dayAgo := now.Add(-24 * time.Hour)

	candidates := make([]Candidate, 0)
	for _, gw := range gateways {
		if !gw.Active || gw.Revoked || !d.hub.IsGatewayOnline(gw.ID) {
			continue
		}
		if opts.PinnedGatewayID != "" && gw.ID != opts.PinnedGatewayID {
			continue
		}
		sims := gw.SIMs
		if len(sims) == 0 {
			// Synthesize default SIM slot 1 if phone connected before reporting SIMs
			sims = []storage.GatewaySIM{{
				ID: gw.ID + ":sim1", GatewayID: gw.ID, SlotIndex: 1, SubscriptionID: -1,
				CarrierName: "Default SIM", Enabled: true, HourlyLimit: 40, DailyLimit: 250,
			}}
		}
		for _, sim := range sims {
			if !sim.Enabled {
				continue
			}
			if opts.PinnedSIMSlot > 0 && sim.SlotIndex != opts.PinnedSIMSlot {
				continue
			}
			if opts.ExcludeSIMIDs != nil && opts.ExcludeSIMIDs[sim.ID] {
				continue
			}
			if sim.CooldownUntil != nil && now.Before(*sim.CooldownUntil) {
				continue
			}
			hUsed := d.store.CountSIMRecentSends(sim.ID, hourAgo)
			dUsed := d.store.CountSIMRecentSends(sim.ID, dayAgo)
			if sim.HourlyLimit > 0 && hUsed >= sim.HourlyLimit {
				continue
			}
			if sim.DailyLimit > 0 && dUsed >= sim.DailyLimit {
				continue
			}
			candidates = append(candidates, Candidate{
				Gateway:    gw,
				SIM:        sim,
				HourlyUsed: hUsed,
				DailyUsed:  dUsed,
			})
		}
	}

	if len(candidates) == 0 {
		return nil, errors.New("no online, eligible phone/SIM available in pool (check connected gateway phones or SIM rate limits)")
	}

	switch strategy {
	case "least_used":
		sort.Slice(candidates, func(i, j int) bool {
			if candidates[i].HourlyUsed != candidates[j].HourlyUsed {
				return candidates[i].HourlyUsed < candidates[j].HourlyUsed
			}
			return candidates[i].DailyUsed < candidates[j].DailyUsed
		})
		return &candidates[0], nil

	case "round_robin":
		sort.Slice(candidates, func(i, j int) bool { return candidates[i].SIM.ID < candidates[j].SIM.ID })
		idx := d.rrCounter.Add(1) - 1
		return &candidates[idx%uint64(len(candidates))], nil

	case "carrier_match":
		targetCarrier := detectCarrierHint(opts.To)
		if targetCarrier != "" {
			var matched []Candidate
			for _, c := range candidates {
				if strings.Contains(strings.ToLower(c.SIM.CarrierName), targetCarrier) {
					matched = append(matched, c)
				}
			}
			if len(matched) > 0 {
				return &matched[randIndex(len(matched))], nil
			}
		}
		// Fallback to least_used when no carrier match exists
		sort.Slice(candidates, func(i, j int) bool { return candidates[i].HourlyUsed < candidates[j].HourlyUsed })
		return &candidates[0], nil

	case "pinned":
		return &candidates[0], nil

	default: // "random" (cryptographically uniform random across eligible online phones & SIMs)
		return &candidates[randIndex(len(candidates))], nil
	}
}

func (d *Dispatcher) SendSingle(opts SendOptions) (*storage.SMSMessage, error) {
	toNorm := storage.NormalizePhone(opts.To)
	if len(toNorm) < 6 {
		return nil, errors.New("valid recipient phone number (to) is required")
	}
	if strings.TrimSpace(opts.Body) == "" {
		return nil, errors.New("message body is required")
	}
	mode := strings.ToLower(strings.TrimSpace(opts.Mode))
	if mode == "" {
		mode = "transactional"
	}

	// Respect suppression list for marketing campaigns (OTPs/transactional security codes still deliver)
	if (mode == "marketing") && d.store.IsSuppressed(toNorm) {
		return nil, errors.New("recipient opted out (in suppression list)")
	}

	deleteAfter := mode == "otp"
	if opts.DeleteAfterSend != nil {
		deleteAfter = *opts.DeleteAfterSend
	}
	trackConv := mode == "marketing" || mode == "conversation"
	if opts.TrackConversation != nil {
		trackConv = *opts.TrackConversation
	}

	// Sticky conversation routing when replying to an existing thread
	if opts.Strategy == "sticky_conversation" && opts.PinnedGatewayID == "" {
		if convs, err := d.store.ListConversations("all", 200); err == nil {
			for _, cv := range convs {
				if cv.PhoneNumber == toNorm && cv.StickyGatewayID != "" && d.hub.IsGatewayOnline(cv.StickyGatewayID) {
					opts.PinnedGatewayID = cv.StickyGatewayID
					opts.PinnedSIMSlot = cv.StickySIMSlot
					break
				}
			}
		}
	}

	cand, err := d.SelectCandidate(opts)
	if err != nil && opts.PinnedGatewayID != "" && opts.Strategy == "sticky_conversation" {
		// Automatic failover if sticky phone went offline
		opts.PinnedGatewayID = ""
		opts.PinnedSIMSlot = 0
		cand, err = d.SelectCandidate(opts)
	}
	if err != nil {
		return nil, err
	}

	var convID string
	if trackConv {
		if conv, err := d.store.GetOrCreateConversation(
			toNorm, opts.ContactName, cand.Gateway.PoolID, cand.Gateway.ID, cand.SIM.ID, cand.SIM.SlotIndex, opts.CampaignID, opts.Body, "outbound",
		); err == nil {
			convID = conv.ID
		}
	}

	metaBytes, _ := json.Marshal(opts.Metadata)
	if len(metaBytes) == 0 || string(metaBytes) == "null" {
		metaBytes = []byte("{}")
	}

	msg := &storage.SMSMessage{
		ConversationID:  convID,
		CampaignID:      opts.CampaignID,
		APIKeyID:        opts.APIKeyID,
		PoolID:          cand.Gateway.PoolID,
		GatewayID:       cand.Gateway.ID,
		GatewayName:     cand.Gateway.Name,
		SIMID:           cand.SIM.ID,
		SIMSlot:         cand.SIM.SlotIndex,
		SubscriptionID:  cand.SIM.SubscriptionID,
		CarrierName:     cand.SIM.CarrierName,
		Direction:       "outbound",
		Mode:            mode,
		ToNumber:        toNorm,
		FromNumber:      cand.SIM.PhoneNumber,
		Body:            opts.Body,
		Status:          "dispatched",
		DeleteAfterSend: deleteAfter,
		Retries:         opts.Retries,
		WebhookURL:      opts.WebhookURL,
		MetadataJSON:    string(metaBytes),
	}
	if err := d.store.InsertMessage(msg); err != nil {
		return nil, err
	}
	d.store.IncrementSIMUsage(cand.SIM.ID)
	d.store.RecordAPIKeyUsage(opts.APIKeyID, 1)

	sent := d.hub.SendToGateway(cand.Gateway.ID, "sms.send", map[string]any{
		"message_id":        msg.ID,
		"to":                msg.ToNumber,
		"body":              msg.Body,
		"sim_slot":          msg.SIMSlot,
		"subscription_id":   msg.SubscriptionID,
		"mode":              msg.Mode,
		"delete_after_send": msg.DeleteAfterSend,
	})
	if !sent {
		_, _ = d.store.UpdateMessageStatus(msg.ID, "failed", "gateway socket send buffer unavailable", false, "")
		return msg, errors.New("gateway went offline during dispatch")
	}

	d.hub.BroadcastAdmins("sms.dispatched", cand.Gateway.ID, msg)
	return msg, nil
}

// StartBulkCampaign validates recipients, filters opt-outs, creates the campaign, and runs an anti-spam paced worker.
func (d *Dispatcher) StartBulkCampaign(
	name, apiKeyID, poolIDOrSlug, mode, strategy, template string,
	recipients []BulkRecipient,
	deleteAfterSend, trackConversation bool,
	jitterMinMs, jitterMaxMs int,
	webhookURL string,
) (*storage.Campaign, error) {
	if len(recipients) == 0 {
		return nil, errors.New("at least one recipient is required")
	}
	if mode == "" {
		mode = "marketing"
	}
	if strategy == "" {
		strategy = "random"
	}
	poolID := ""
	if p, err := d.store.ResolvePool(poolIDOrSlug); err == nil {
		poolID = p.ID
		if jitterMinMs <= 0 {
			jitterMinMs = p.DefaultJitterMinMs
		}
		if jitterMaxMs <= 0 {
			jitterMaxMs = p.DefaultJitterMaxMs
		}
	}
	if jitterMinMs < 0 {
		jitterMinMs = 0
	}
	if jitterMaxMs < jitterMinMs {
		jitterMaxMs = jitterMinMs
	}

	eligible := make([]BulkRecipient, 0, len(recipients))
	skippedOptOut := 0
	seen := make(map[string]bool)
	for _, r := range recipients {
		norm := storage.NormalizePhone(r.To)
		if len(norm) < 6 || seen[norm] {
			continue
		}
		seen[norm] = true
		if mode == "marketing" && d.store.IsSuppressed(norm) {
			skippedOptOut++
			continue
		}
		r.To = norm
		eligible = append(eligible, r)
	}

	camp := &storage.Campaign{
		Name:              name,
		APIKeyID:          apiKeyID,
		PoolID:            poolID,
		Mode:              mode,
		Strategy:          strategy,
		Template:          template,
		DeleteAfterSend:   deleteAfterSend,
		TrackConversation: trackConversation,
		JitterMinMs:       jitterMinMs,
		JitterMaxMs:       jitterMaxMs,
		WebhookURL:        webhookURL,
		Status:            "running",
		TotalCount:        len(eligible),
		OptedOutSkipped:   skippedOptOut,
	}
	if len(eligible) == 0 {
		camp.Status = "completed"
	}
	if err := d.store.CreateCampaign(camp); err != nil {
		return nil, err
	}

	if len(eligible) > 0 {
		go d.runBulkWorker(camp, eligible)
	}
	return camp, nil
}

func (d *Dispatcher) runBulkWorker(camp *storage.Campaign, recipients []BulkRecipient) {
	del := camp.DeleteAfterSend
	trk := camp.TrackConversation
	for i, rec := range recipients {
		// Check pause / cancel state before every dispatch
		for {
			cur, err := d.store.GetCampaign(camp.ID)
			if err != nil || cur.Status == "cancelled" {
				return
			}
			if cur.Status == "paused" {
				time.Sleep(1500 * time.Millisecond)
				continue
			}
			break
		}

		body := renderTemplate(camp.Template, rec)
		_, _ = d.SendSingle(SendOptions{
			APIKeyID:          camp.APIKeyID,
			PoolIDOrSlug:      camp.PoolID,
			Strategy:          camp.Strategy,
			Mode:              camp.Mode,
			To:                rec.To,
			ContactName:       rec.Name,
			Body:              body,
			DeleteAfterSend:   &del,
			TrackConversation: &trk,
			CampaignID:        camp.ID,
			WebhookURL:        camp.WebhookURL,
		})
		d.store.UpdateCampaignStats(camp.ID)

		// Human-like non-spamming randomized jitter pacing between messages
		if i < len(recipients)-1 && camp.JitterMaxMs > 0 {
			span := camp.JitterMaxMs - camp.JitterMinMs
			delayMs := camp.JitterMinMs
			if span > 0 {
				delayMs += randIndex(span + 1)
			}
			if delayMs > 0 {
				time.Sleep(time.Duration(delayMs) * time.Millisecond)
			}
		}
	}
	d.store.UpdateCampaignStats(camp.ID)
	_ = d.store.SetCampaignStatus(camp.ID, "completed")
	if updated, err := d.store.GetCampaign(camp.ID); err == nil {
		d.hub.BroadcastAdmins("campaign.updated", "", updated)
	}
}

func (d *Dispatcher) HandleDeliveryReport(gwID, msgID, status, errMsg string, deletedFromDevice bool, deleteNote string) {
	msg, err := d.store.GetMessage(msgID)
	if err != nil {
		return
	}
	// Failover retry on a different phone/SIM if failed and retries < 2
	if status == "failed" && msg.Retries < 2 {
		if msg.SIMID != "" {
			d.store.SetSIMCooldown(msg.SIMID, 2*time.Minute)
		}
		d.mu.Lock()
		if d.failedMap[msgID] == nil {
			d.failedMap[msgID] = make(map[string]bool)
		}
		if msg.SIMID != "" {
			d.failedMap[msgID][msg.SIMID] = true
		}
		excl := make(map[string]bool, len(d.failedMap[msgID]))
		for k, v := range d.failedMap[msgID] {
			excl[k] = v
		}
		d.mu.Unlock()

		cand, selErr := d.SelectCandidate(SendOptions{
			PoolIDOrSlug:  msg.PoolID,
			Strategy:      "least_used",
			To:            msg.ToNumber,
			ExcludeSIMIDs: excl,
		})
		if selErr == nil && cand != nil {
			nextRetries := msg.Retries + 1
			_ = d.store.UpdateMessageRouting(msg.ID, cand.Gateway.ID, cand.Gateway.Name, cand.SIM.ID, cand.SIM.SlotIndex, cand.SIM.SubscriptionID, cand.SIM.CarrierName, "dispatched", nextRetries)
			d.store.IncrementSIMUsage(cand.SIM.ID)
			d.hub.SendToGateway(cand.Gateway.ID, "sms.send", map[string]any{
				"message_id":        msg.ID,
				"to":                msg.ToNumber,
				"body":              msg.Body,
				"sim_slot":          cand.SIM.SlotIndex,
				"subscription_id":   cand.SIM.SubscriptionID,
				"mode":              msg.Mode,
				"delete_after_send": msg.DeleteAfterSend,
			})
			return
		}
	}

	updated, err := d.store.UpdateMessageStatus(msgID, status, errMsg, deletedFromDevice, deleteNote)
	if err != nil {
		return
	}
	if updated.CampaignID != "" {
		d.store.UpdateCampaignStats(updated.CampaignID)
	}
	d.hub.BroadcastAdmins("sms.status", gwID, updated)
	d.fireWebhooks("sms."+status, updated.WebhookURL, updated)
}

func (d *Dispatcher) HandleInboundSMS(gw *storage.Gateway, fromNumber, body string, simSlot, subID int) {
	normFrom := storage.NormalizePhone(fromNumber)
	if normFrom == "" || strings.TrimSpace(body) == "" {
		return
	}
	simID := ""
	carrier := ""
	toNum := ""
	for _, s := range gw.SIMs {
		if s.SlotIndex == simSlot || (subID > 0 && s.SubscriptionID == subID) {
			simID = s.ID
			carrier = s.CarrierName
			toNum = s.PhoneNumber
			break
		}
	}

	conv, _ := d.store.GetOrCreateConversation(normFrom, "", gw.PoolID, gw.ID, simID, simSlot, "", body, "inbound")
	convID := ""
	if conv != nil {
		convID = conv.ID
		if conv.CampaignID != "" {
			d.store.IncrementCampaignReplies(conv.CampaignID)
		}
	}

	msg := &storage.SMSMessage{
		ConversationID: convID,
		PoolID:         gw.PoolID,
		GatewayID:      gw.ID,
		GatewayName:    gw.Name,
		SIMID:          simID,
		SIMSlot:        simSlot,
		SubscriptionID: subID,
		CarrierName:    carrier,
		Direction:      "inbound",
		Mode:           "conversation",
		ToNumber:       toNum,
		FromNumber:     normFrom,
		Body:           body,
		Status:         "received",
	}
	_ = d.store.InsertMessage(msg)

	// Automatic STOP / UNSUBSCRIBE opt-out detection
	upper := strings.ToUpper(strings.TrimSpace(body))
	if upper == "STOP" || upper == "UNSUBSCRIBE" || upper == "CANCEL" || upper == "OPT OUT" || upper == "OPTOUT" || upper == "QUIT" {
		_ = d.store.AddSuppression(normFrom, "recipient_replied_"+strings.ToLower(upper), "inbound_sms")
		if convID != "" {
			_ = d.store.UpdateConversationStatus(convID, "opted_out", false)
		}
		d.fireWebhooks("opt_out.detected", "", map[string]any{
			"phone_number": normFrom,
			"keyword":      upper,
			"gateway_id":   gw.ID,
			"message_id":   msg.ID,
		})
	}

	d.hub.BroadcastAdmins("sms.received", gw.ID, map[string]any{"message": msg, "conversation": conv})
	d.fireWebhooks("sms.received", "", map[string]any{"message": msg, "conversation": conv})
}

func (d *Dispatcher) fireWebhooks(eventName, perMsgURL string, payload any) {
	bodyBytes, err := json.Marshal(map[string]any{
		"event":     eventName,
		"timestamp": time.Now().UTC().Format(time.RFC3339),
		"data":      payload,
	})
	if err != nil {
		return
	}
	if strings.HasPrefix(perMsgURL, "http://") || strings.HasPrefix(perMsgURL, "https://") {
		go d.deliverWebhook("", perMsgURL, "", eventName, bodyBytes)
	}
	hooks, err := d.store.ListWebhooks()
	if err != nil {
		return
	}
	for _, h := range hooks {
		if !h.Active {
			continue
		}
		matched := false
		for _, ev := range h.Events {
			if ev == "*" || ev == eventName {
				matched = true
				break
			}
		}
		if !matched {
			continue
		}
		secret := ""
		if h.SecretEnc != "" && d.box != nil {
			secret, _ = d.box.Decrypt(h.SecretEnc)
		}
		go d.deliverWebhook(h.ID, h.URL, secret, eventName, bodyBytes)
	}
}

func (d *Dispatcher) deliverWebhook(hookID, url, secret, eventName string, body []byte) {
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	req, err := http.NewRequest("POST", url, bytes.NewReader(body))
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "TSL-Telephony-Webhook/1.0")
	req.Header.Set("X-TSL-Telephony-Event", eventName)
	req.Header.Set("X-TSL-Telephony-Timestamp", ts)
	if secret != "" {
		sig := security.ComputeHMAC(secret, append([]byte(ts+"."), body...))
		req.Header.Set("X-TSL-Telephony-Signature", "sha256="+sig)
	}
	resp, err := d.http.Do(req)
	if err != nil {
		if hookID != "" {
			d.store.UpdateWebhookStatus(hookID, "error: "+err.Error())
		}
		return
	}
	defer resp.Body.Close()
	if hookID != "" {
		d.store.UpdateWebhookStatus(hookID, fmt.Sprintf("HTTP %d @ %s", resp.StatusCode, time.Now().UTC().Format("15:04:05Z")))
	}
}

func renderTemplate(tmpl string, rec BulkRecipient) string {
	out := tmpl
	if rec.Name != "" {
		out = strings.ReplaceAll(out, "{{name}}", rec.Name)
	}
	out = strings.ReplaceAll(out, "{{to}}", rec.To)
	for k, v := range rec.Vars {
		out = strings.ReplaceAll(out, "{{"+k+"}}", v)
	}
	return out
}

func detectCarrierHint(phone string) string {
	p := strings.TrimPrefix(storage.NormalizePhone(phone), "+")
	if strings.HasPrefix(p, "234") && len(p) >= 6 {
		prefix := "0" + p[3:6]
		switch prefix {
		case "0803", "0806", "0703", "0706", "0810", "0813", "0814", "0816", "0903", "0906", "0913", "0916":
			return "mtn"
		case "0802", "0808", "0708", "0812", "0701", "0902", "0901", "0904", "0907", "0912":
			return "airtel"
		case "0805", "0807", "0705", "0815", "0811", "0905", "0915":
			return "glo"
		case "0809", "0818", "0817", "0909", "0908":
			return "9mobile"
		}
	}
	return ""
}

func randIndex(n int) int {
	if n <= 1 {
		return 0
	}
	v, err := rand.Int(rand.Reader, big.NewInt(int64(n)))
	if err != nil {
		return 0
	}
	return int(v.Int64())
}
