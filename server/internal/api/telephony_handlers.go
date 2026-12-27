package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/TheHackitect/tsl-telephony/server/internal/config"
	"github.com/TheHackitect/tsl-telephony/server/internal/dispatcher"
	"github.com/TheHackitect/tsl-telephony/server/internal/realtime"
	"github.com/TheHackitect/tsl-telephony/server/internal/security"
	"github.com/TheHackitect/tsl-telephony/server/internal/storage"
	"github.com/google/uuid"
	"github.com/gorilla/websocket"
)

var wsUpgrader = websocket.Upgrader{
	ReadBufferSize:  8192,
	WriteBufferSize: 8192,
	CheckOrigin:     func(r *http.Request) bool { return true },
}

// ---------------- Pools, Gateway Tokens & Fleet ----------------

func (s *Server) handleListPools(w http.ResponseWriter, r *http.Request) {
	pools, err := s.store.ListPools()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to load pools")
		return
	}
	gws, _ := s.store.ListGateways("")
	for i := range pools {
		for _, g := range gws {
			if g.PoolID == pools[i].ID {
				pools[i].TotalGateways++
				if s.hub.IsGatewayOnline(g.ID) {
					pools[i].ActiveGateways++
				}
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"pools": pools})
}

func (s *Server) handleCreatePool(w http.ResponseWriter, r *http.Request) {
	c := getClaims(r)
	var req struct {
		Name                string `json:"name"`
		Slug                string `json:"slug"`
		Description         string `json:"description"`
		DefaultStrategy     string `json:"default_strategy"`
		DefaultJitterMinMs  int    `json:"default_jitter_min_ms"`
		DefaultJitterMaxMs  int    `json:"default_jitter_max_ms"`
		DefaultHourlySimCap int    `json:"default_hourly_sim_cap"`
		DefaultDailySimCap  int    `json:"default_daily_sim_cap"`
	}
	if err := readJSON(r, &req); err != nil || strings.TrimSpace(req.Name) == "" {
		writeError(w, http.StatusBadRequest, "pool name is required")
		return
	}
	p, err := s.store.CreatePool(req.Name, req.Slug, req.Description, req.DefaultStrategy, req.DefaultJitterMinMs, req.DefaultJitterMaxMs, req.DefaultHourlySimCap, req.DefaultDailySimCap)
	if err != nil {
		writeError(w, http.StatusConflict, "pool name or slug already exists")
		return
	}
	_ = s.store.AppendAudit(c.UserID, c.Email, c.Role, "pool.create", "pool", p.ID, clientIP(r), p)
	writeJSON(w, http.StatusCreated, map[string]any{"pool": p})
}

func (s *Server) handleDeletePool(w http.ResponseWriter, r *http.Request) {
	c := getClaims(r)
	id := r.PathValue("id")
	_ = s.store.DeletePool(id)
	_ = s.store.AppendAudit(c.UserID, c.Email, c.Role, "pool.delete", "pool", id, clientIP(r), nil)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleListGatewayTokens(w http.ResponseWriter, r *http.Request) {
	tokens, _ := s.store.ListGatewayTokens()
	writeJSON(w, http.StatusOK, map[string]any{"tokens": tokens})
}

func (s *Server) handleCreateGatewayToken(w http.ResponseWriter, r *http.Request) {
	c := getClaims(r)
	var req struct {
		Label    string `json:"label"`
		PoolID   string `json:"pool_id"`
		MaxUses  int    `json:"max_uses"`
		TTLHours int    `json:"ttl_hours"`
	}
	_ = readJSON(r, &req)
	if req.TTLHours <= 0 || req.TTLHours > 720 {
		req.TTLHours = 48
	}
	if req.MaxUses <= 0 {
		req.MaxUses = 5
	}
	if req.PoolID == "" {
		if def, err := s.store.ResolvePool("default"); err == nil {
			req.PoolID = def.ID
		}
	}
	code := security.GenerateGatewayEnrollCode()
	gt, err := s.store.CreateGatewayToken(code, req.Label, req.PoolID, c.Email, req.MaxUses, time.Duration(req.TTLHours)*time.Hour)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create gateway token")
		return
	}
	_ = s.store.AppendAudit(c.UserID, c.Email, c.Role, "gateway.create_token", "gateway_token", gt.Token, clientIP(r), gt)
	writeJSON(w, http.StatusCreated, map[string]any{"token": gt})
}

func (s *Server) handleRevokeGatewayToken(w http.ResponseWriter, r *http.Request) {
	c := getClaims(r)
	tok := r.PathValue("token")
	_ = s.store.RevokeGatewayToken(tok)
	_ = s.store.AppendAudit(c.UserID, c.Email, c.Role, "gateway.revoke_token", "gateway_token", tok, clientIP(r), nil)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleListGateways(w http.ResponseWriter, r *http.Request) {
	poolQ := r.URL.Query().Get("pool")
	poolID := ""
	if poolQ != "" {
		if p, err := s.store.ResolvePool(poolQ); err == nil {
			poolID = p.ID
		}
	}
	gws, err := s.store.ListGateways(poolID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list gateways")
		return
	}
	for i := range gws {
		gws[i].Online = s.hub.IsGatewayOnline(gws[i].ID)
	}
	writeJSON(w, http.StatusOK, map[string]any{"gateways": gws})
}

func (s *Server) handleUpdateGateway(w http.ResponseWriter, r *http.Request) {
	c := getClaims(r)
	id := r.PathValue("id")
	gw, err := s.store.GetGateway(id)
	if err != nil {
		writeError(w, http.StatusNotFound, "gateway not found")
		return
	}
	var req struct {
		Name   string `json:"name"`
		PoolID string `json:"pool_id"`
		Active *bool  `json:"active"`
	}
	_ = readJSON(r, &req)
	name := gw.Name
	if strings.TrimSpace(req.Name) != "" {
		name = strings.TrimSpace(req.Name)
	}
	poolID := gw.PoolID
	if req.PoolID != "" {
		poolID = req.PoolID
	}
	active := gw.Active
	if req.Active != nil {
		active = *req.Active
	}
	_ = s.store.UpdateGateway(id, name, poolID, active)
	_ = s.store.AppendAudit(c.UserID, c.Email, c.Role, "gateway.update", "gateway", id, clientIP(r), req)
	updated, _ := s.store.GetGateway(id)
	if updated != nil {
		updated.Online = s.hub.IsGatewayOnline(id)
	}
	writeJSON(w, http.StatusOK, map[string]any{"gateway": updated})
}

func (s *Server) handleDeleteGateway(w http.ResponseWriter, r *http.Request) {
	c := getClaims(r)
	id := r.PathValue("id")
	s.hub.KickGateway(id)
	_ = s.store.DeleteGateway(id)
	_ = s.store.AppendAudit(c.UserID, c.Email, c.Role, "gateway.delete", "gateway", id, clientIP(r), nil)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleUpdateSIM(w http.ResponseWriter, r *http.Request) {
	c := getClaims(r)
	simID := r.PathValue("id")
	var req struct {
		Enabled     bool   `json:"enabled"`
		HourlyLimit int    `json:"hourly_limit"`
		DailyLimit  int    `json:"daily_limit"`
		PhoneNumber string `json:"phone_number"`
	}
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	if err := s.store.UpdateGatewaySIMSettings(simID, req.Enabled, req.HourlyLimit, req.DailyLimit, req.PhoneNumber); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	_ = s.store.AppendAudit(c.UserID, c.Email, c.Role, "sim.update", "gateway_sim", simID, clientIP(r), req)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// ---------------- Scoped Developer API Keys ----------------

func (s *Server) handleListAPIKeys(w http.ResponseWriter, r *http.Request) {
	keys, _ := s.store.ListAPIKeys()
	writeJSON(w, http.StatusOK, map[string]any{"api_keys": keys})
}

func (s *Server) handleCreateAPIKey(w http.ResponseWriter, r *http.Request) {
	c := getClaims(r)
	var req struct {
		Name         string   `json:"name"`
		Scopes       []string `json:"scopes"`
		PoolID       string   `json:"pool_id"`
		RateLimitRPM int      `json:"rate_limit_rpm"`
		HourlyLimit  int      `json:"hourly_limit"`
		DailyLimit   int      `json:"daily_limit"`
		MonthlyQuota int      `json:"monthly_quota"`
		IPAllowlist  string   `json:"ip_allowlist"`
		ExpiresDays  int      `json:"expires_days"`
	}
	if err := readJSON(r, &req); err != nil || strings.TrimSpace(req.Name) == "" {
		writeError(w, http.StatusBadRequest, "API key name is required")
		return
	}
	rawKey, prefix, hash := security.GenerateAPIKey()
	k := &storage.APIKey{
		Name:         strings.TrimSpace(req.Name),
		KeyPrefix:    prefix,
		Scopes:       req.Scopes,
		PoolID:       req.PoolID,
		RateLimitRPM: req.RateLimitRPM,
		HourlyLimit:  req.HourlyLimit,
		DailyLimit:   req.DailyLimit,
		MonthlyQuota: req.MonthlyQuota,
		IPAllowlist:  strings.TrimSpace(req.IPAllowlist),
		CreatedBy:    c.Email,
	}
	if req.ExpiresDays > 0 {
		exp := time.Now().UTC().Add(time.Duration(req.ExpiresDays) * 24 * time.Hour)
		k.ExpiresAt = &exp
	}
	if err := s.store.CreateAPIKey(k, hash); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create API key")
		return
	}
	_ = s.store.AppendAudit(c.UserID, c.Email, c.Role, "apikey.create", "api_key", k.ID, clientIP(r), map[string]any{"name": k.Name, "scopes": k.Scopes})
	writeJSON(w, http.StatusCreated, map[string]any{
		"api_key": k,
		"raw_key": rawKey,
		"notice":  "Copy and store raw_key securely now — it will never be displayed again.",
	})
}

func (s *Server) handleRevokeAPIKey(w http.ResponseWriter, r *http.Request) {
	c := getClaims(r)
	id := r.PathValue("id")
	_ = s.store.RevokeAPIKey(id)
	_ = s.store.AppendAudit(c.UserID, c.Email, c.Role, "apikey.revoke", "api_key", id, clientIP(r), nil)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleDeleteAPIKey(w http.ResponseWriter, r *http.Request) {
	c := getClaims(r)
	id := r.PathValue("id")
	_ = s.store.DeleteAPIKey(id)
	_ = s.store.AppendAudit(c.UserID, c.Email, c.Role, "apikey.delete", "api_key", id, clientIP(r), nil)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// ---------------- Developer & Admin SMS / OTP / Bulk / Conversation APIs ----------------

func (s *Server) handleSendSMS(w http.ResponseWriter, r *http.Request) {
	apiKey := getAPIKey(r)
	var req struct {
		To                string         `json:"to"`
		ContactName       string         `json:"contact_name"`
		Message           string         `json:"message"`
		Mode              string         `json:"mode"`     // otp | transactional | marketing | conversation
		Pool              string         `json:"pool"`     // pool slug or id
		Strategy          string         `json:"strategy"` // random | round_robin | least_used | carrier_match | sticky_conversation | pinned
		GatewayID         string         `json:"gateway_id"`
		SIMSlot           int            `json:"sim_slot"` // 0=auto, 1=SIM1, 2=SIM2
		DeleteAfterSend   *bool          `json:"delete_after_send"`
		TrackConversation *bool          `json:"track_conversation"`
		WebhookURL        string         `json:"webhook_url"`
		Metadata          map[string]any `json:"metadata"`
	}
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	apiKeyID := ""
	pool := req.Pool
	if apiKey != nil {
		apiKeyID = apiKey.ID
		if pool == "" && apiKey.PoolID != "" {
			pool = apiKey.PoolID
		}
	}
	msg, err := s.dispatch.SendSingle(dispatcher.SendOptions{
		APIKeyID:          apiKeyID,
		PoolIDOrSlug:      pool,
		Strategy:          req.Strategy,
		PinnedGatewayID:   req.GatewayID,
		PinnedSIMSlot:     req.SIMSlot,
		Mode:              req.Mode,
		To:                req.To,
		ContactName:       req.ContactName,
		Body:              req.Message,
		DeleteAfterSend:   req.DeleteAfterSend,
		TrackConversation: req.TrackConversation,
		WebhookURL:        req.WebhookURL,
		Metadata:          req.Metadata,
	})
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, err.Error())
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{
		"ok":                true,
		"message":           msg,
		"routed_gateway_id": msg.GatewayID,
		"routed_gateway":    msg.GatewayName,
		"routed_sim_slot":   msg.SIMSlot,
		"routed_carrier":    msg.CarrierName,
		"delete_after_send": msg.DeleteAfterSend,
	})
}

func (s *Server) handleSendOTP(w http.ResponseWriter, r *http.Request) {
	apiKey := getAPIKey(r)
	var req struct {
		To              string `json:"to"`
		AppName         string `json:"app_name"`
		Template        string `json:"template"` // e.g. "Your {{app}} verification code is {{code}}. Valid for {{ttl}} min."
		Length          int    `json:"length"`
		TTLMinutes      int    `json:"ttl_minutes"`
		MaxAttempts     int    `json:"max_attempts"`
		Pool            string `json:"pool"`
		Strategy        string `json:"strategy"`
		SIMSlot         int    `json:"sim_slot"`
		DeleteAfterSend *bool  `json:"delete_after_send"` // defaults to TRUE for OTP!
		WebhookURL      string `json:"webhook_url"`
	}
	if err := readJSON(r, &req); err != nil || strings.TrimSpace(req.To) == "" {
		writeError(w, http.StatusBadRequest, "recipient phone number (to) is required")
		return
	}
	if req.Length < 4 || req.Length > 8 {
		req.Length = 6
	}
	if req.TTLMinutes <= 0 || req.TTLMinutes > 60 {
		req.TTLMinutes = 10
	}
	if req.AppName == "" {
		req.AppName = "TSL"
	}
	code, err := security.GenerateOTP(req.Length)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "OTP generation failed")
		return
	}
	tmpl := strings.TrimSpace(req.Template)
	if tmpl == "" {
		tmpl = "Your {{app}} verification code is {{code}}. Expires in {{ttl}} minutes. Do not share."
	}
	body := strings.ReplaceAll(tmpl, "{{app}}", req.AppName)
	body = strings.ReplaceAll(body, "{{code}}", code)
	body = strings.ReplaceAll(body, "{{ttl}}", strconv.Itoa(req.TTLMinutes))

	delAfter := true
	if req.DeleteAfterSend != nil {
		delAfter = *req.DeleteAfterSend
	}
	trackConv := false
	apiKeyID := ""
	pool := req.Pool
	if apiKey != nil {
		apiKeyID = apiKey.ID
		if pool == "" && apiKey.PoolID != "" {
			pool = apiKey.PoolID
		}
	}

	msg, err := s.dispatch.SendSingle(dispatcher.SendOptions{
		APIKeyID:          apiKeyID,
		PoolIDOrSlug:      pool,
		Strategy:          req.Strategy,
		PinnedSIMSlot:     req.SIMSlot,
		Mode:              "otp",
		To:                req.To,
		Body:              body,
		DeleteAfterSend:   &delAfter,
		TrackConversation: &trackConv,
		WebhookURL:        req.WebhookURL,
	})
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, err.Error())
		return
	}

	ch := &storage.OTPChallenge{
		APIKeyID:    apiKeyID,
		PhoneNumber: req.To,
		MessageID:   msg.ID,
		CodeHash:    security.SHA256Hex([]byte(code)),
		MaxAttempts: req.MaxAttempts,
		ExpiresAt:   time.Now().UTC().Add(time.Duration(req.TTLMinutes) * time.Minute),
	}
	_ = s.store.CreateOTPChallenge(ch)

	writeJSON(w, http.StatusAccepted, map[string]any{
		"ok":                true,
		"challenge_id":      ch.ID,
		"message_id":        msg.ID,
		"expires_at":        ch.ExpiresAt,
		"routed_gateway":    msg.GatewayName,
		"routed_sim_slot":   msg.SIMSlot,
		"delete_after_send": delAfter,
	})
}

func (s *Server) handleVerifyManagedOTP(w http.ResponseWriter, r *http.Request) {
	var req struct {
		To          string `json:"to"`
		ChallengeID string `json:"challenge_id"`
		Code        string `json:"code"`
	}
	if err := readJSON(r, &req); err != nil || strings.TrimSpace(req.Code) == "" {
		writeError(w, http.StatusBadRequest, "code and either challenge_id or to are required")
		return
	}
	ch, err := s.store.VerifyOTPChallenge(req.To, req.ChallengeID, security.SHA256Hex([]byte(strings.TrimSpace(req.Code))))
	if err != nil {
		writeError(w, http.StatusUnauthorized, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":           true,
		"verified":     true,
		"challenge_id": ch.ID,
		"phone_number": ch.PhoneNumber,
		"verified_at":  ch.VerifiedAt,
	})
}

func (s *Server) handleSendBulk(w http.ResponseWriter, r *http.Request) {
	apiKey := getAPIKey(r)
	var req struct {
		Name              string                     `json:"name"`
		Pool              string                     `json:"pool"`
		Mode              string                     `json:"mode"` // marketing | transactional | conversation
		Strategy          string                     `json:"strategy"`
		Template          string                     `json:"template"`
		Recipients        []dispatcher.BulkRecipient `json:"recipients"`
		DeleteAfterSend   bool                       `json:"delete_after_send"`
		TrackConversation *bool                      `json:"track_conversation"`
		JitterMinMs       int                        `json:"jitter_min_ms"`
		JitterMaxMs       int                        `json:"jitter_max_ms"`
		WebhookURL        string                     `json:"webhook_url"`
	}
	if err := readJSON(r, &req); err != nil || strings.TrimSpace(req.Template) == "" || len(req.Recipients) == 0 {
		writeError(w, http.StatusBadRequest, "template and non-empty recipients array are required")
		return
	}
	if strings.TrimSpace(req.Name) == "" {
		req.Name = "Bulk Campaign " + time.Now().UTC().Format("2006-01-02 15:04")
	}
	trackConv := true
	if req.TrackConversation != nil {
		trackConv = *req.TrackConversation
	}
	apiKeyID := ""
	pool := req.Pool
	if apiKey != nil {
		apiKeyID = apiKey.ID
		if pool == "" && apiKey.PoolID != "" {
			pool = apiKey.PoolID
		}
	}
	camp, err := s.dispatch.StartBulkCampaign(
		req.Name, apiKeyID, pool, req.Mode, req.Strategy, req.Template, req.Recipients,
		req.DeleteAfterSend, trackConv, req.JitterMinMs, req.JitterMaxMs, req.WebhookURL,
	)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"ok": true, "campaign": camp})
}

func (s *Server) handleListMessages(w http.ResponseWriter, r *http.Request) {
	mode := r.URL.Query().Get("mode")
	lim, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	msgs, _ := s.store.ListMessages("", mode, lim)
	writeJSON(w, http.StatusOK, map[string]any{"messages": msgs})
}

func (s *Server) handleGetMessage(w http.ResponseWriter, r *http.Request) {
	msg, err := s.store.GetMessage(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "message not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"message": msg})
}

func (s *Server) handleListCampaigns(w http.ResponseWriter, r *http.Request) {
	camps, _ := s.store.ListCampaigns()
	writeJSON(w, http.StatusOK, map[string]any{"campaigns": camps})
}

func (s *Server) handleGetCampaign(w http.ResponseWriter, r *http.Request) {
	camp, err := s.store.GetCampaign(r.PathValue("id"))
	if err != nil {
		writeError(w, http.StatusNotFound, "campaign not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"campaign": camp})
}

func (s *Server) handleCampaignStatus(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		Status string `json:"status"` // running | paused | cancelled
	}
	if err := readJSON(r, &req); err != nil || (req.Status != "running" && req.Status != "paused" && req.Status != "cancelled") {
		writeError(w, http.StatusBadRequest, "status must be running, paused, or cancelled")
		return
	}
	_ = s.store.SetCampaignStatus(id, req.Status)
	camp, _ := s.store.GetCampaign(id)
	writeJSON(w, http.StatusOK, map[string]any{"campaign": camp})
}

func (s *Server) handleListConversations(w http.ResponseWriter, r *http.Request) {
	st := r.URL.Query().Get("status")
	lim, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	convs, _ := s.store.ListConversations(st, lim)
	writeJSON(w, http.StatusOK, map[string]any{"conversations": convs})
}

func (s *Server) handleConversationMessages(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	conv, err := s.store.GetConversation(id)
	if err != nil {
		writeError(w, http.StatusNotFound, "conversation not found")
		return
	}
	_ = s.store.UpdateConversationStatus(id, "", true)
	msgs, _ := s.store.ListMessages(id, "", 200)
	writeJSON(w, http.StatusOK, map[string]any{"conversation": conv, "messages": msgs})
}

func (s *Server) handleConversationReply(w http.ResponseWriter, r *http.Request) {
	apiKey := getAPIKey(r)
	id := r.PathValue("id")
	conv, err := s.store.GetConversation(id)
	if err != nil {
		writeError(w, http.StatusNotFound, "conversation not found")
		return
	}
	var req struct {
		Message string `json:"message"`
	}
	if err := readJSON(r, &req); err != nil || strings.TrimSpace(req.Message) == "" {
		writeError(w, http.StatusBadRequest, "message is required")
		return
	}
	delFalse := false
	trkTrue := true
	apiKeyID := ""
	if apiKey != nil {
		apiKeyID = apiKey.ID
	}
	msg, err := s.dispatch.SendSingle(dispatcher.SendOptions{
		APIKeyID:          apiKeyID,
		PoolIDOrSlug:      conv.PoolID,
		Strategy:          "sticky_conversation",
		PinnedGatewayID:   conv.StickyGatewayID,
		PinnedSIMSlot:     conv.StickySIMSlot,
		Mode:              "conversation",
		To:                conv.PhoneNumber,
		ContactName:       conv.ContactName,
		Body:              req.Message,
		DeleteAfterSend:   &delFalse,
		TrackConversation: &trkTrue,
		CampaignID:        conv.CampaignID,
	})
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, err.Error())
		return
	}
	_ = s.store.UpdateConversationStatus(id, "awaiting_reply", true)
	writeJSON(w, http.StatusAccepted, map[string]any{"ok": true, "message": msg})
}

func (s *Server) handleUpdateConversation(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var req struct {
		Status   string `json:"status"`
		MarkRead bool   `json:"mark_read"`
	}
	_ = readJSON(r, &req)
	_ = s.store.UpdateConversationStatus(id, req.Status, req.MarkRead)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleListSuppressions(w http.ResponseWriter, r *http.Request) {
	list, _ := s.store.ListSuppressions()
	writeJSON(w, http.StatusOK, map[string]any{"suppressions": list})
}

func (s *Server) handleAddSuppression(w http.ResponseWriter, r *http.Request) {
	var req struct {
		PhoneNumber string `json:"phone_number"`
		Reason      string `json:"reason"`
	}
	if err := readJSON(r, &req); err != nil || strings.TrimSpace(req.PhoneNumber) == "" {
		writeError(w, http.StatusBadRequest, "phone_number required")
		return
	}
	if req.Reason == "" {
		req.Reason = "manual_dnd"
	}
	_ = s.store.AddSuppression(req.PhoneNumber, req.Reason, "admin")
	writeJSON(w, http.StatusCreated, map[string]any{"ok": true})
}

func (s *Server) handleRemoveSuppression(w http.ResponseWriter, r *http.Request) {
	_ = s.store.RemoveSuppression(r.PathValue("phone"))
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleListWebhooks(w http.ResponseWriter, r *http.Request) {
	hooks, _ := s.store.ListWebhooks()
	writeJSON(w, http.StatusOK, map[string]any{"webhooks": hooks})
}

func (s *Server) handleCreateWebhook(w http.ResponseWriter, r *http.Request) {
	c := getClaims(r)
	var req struct {
		Name   string   `json:"name"`
		URL    string   `json:"url"`
		Events []string `json:"events"`
	}
	if err := readJSON(r, &req); err != nil || strings.TrimSpace(req.URL) == "" {
		writeError(w, http.StatusBadRequest, "webhook url required")
		return
	}
	rawSecret := "whsec_" + security.RandomHex(24)
	encSecret, _ := s.box.Encrypt(rawSecret)
	wh := &storage.Webhook{Name: req.Name, URL: strings.TrimSpace(req.URL), SecretEnc: encSecret, Events: req.Events}
	if err := s.store.CreateWebhook(wh); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	_ = s.store.AppendAudit(c.UserID, c.Email, c.Role, "webhook.create", "webhook", wh.ID, clientIP(r), map[string]any{"url": wh.URL})
	writeJSON(w, http.StatusCreated, map[string]any{"webhook": wh, "signing_secret": rawSecret})
}

func (s *Server) handleDeleteWebhook(w http.ResponseWriter, r *http.Request) {
	_ = s.store.DeleteWebhook(r.PathValue("id"))
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleAnalyticsSummary(w http.ResponseWriter, r *http.Request) {
	sum := s.store.GetAnalyticsSummary()
	gws, _ := s.store.ListGateways("")
	online := 0
	activeSims := 0
	for _, g := range gws {
		if s.hub.IsGatewayOnline(g.ID) {
			online++
			for _, sim := range g.SIMs {
				if sim.Enabled {
					activeSims++
				}
			}
		}
	}
	pools, _ := s.store.ListPools()
	keys, _ := s.store.ListAPIKeys()
	sum["gateways_total"] = len(gws)
	sum["gateways_online"] = online
	sum["active_sims_online"] = activeSims
	sum["pools_count"] = len(pools)
	sum["api_keys_count"] = len(keys)
	writeJSON(w, http.StatusOK, sum)
}

// ---------------- Android Phone Gateway Enrollment, Sync & WebSockets ----------------

func (s *Server) handleGatewayEnroll(w http.ResponseWriter, r *http.Request) {
	var req struct {
		EnrollmentToken string               `json:"enrollment_token"`
		Name            string               `json:"name"`
		Manufacturer    string               `json:"manufacturer"`
		Model           string               `json:"model"`
		OSVersion       string               `json:"os_version"`
		AppVersion      string               `json:"app_version"`
		RootStatus      string               `json:"root_status"`
		IsDefaultSmsApp bool                 `json:"is_default_sms_app"`
		BatteryPct      int                  `json:"battery_pct"`
		Charging        bool                 `json:"charging"`
		NetworkType     string               `json:"network_type"`
		SIMs            []storage.GatewaySIM `json:"sims"`
	}
	if err := readJSON(r, &req); err != nil || strings.TrimSpace(req.EnrollmentToken) == "" {
		writeError(w, http.StatusBadRequest, "enrollment_token required")
		return
	}
	gt, err := s.store.ConsumeGatewayToken(req.EnrollmentToken)
	if err != nil {
		writeError(w, http.StatusUnauthorized, err.Error())
		return
	}
	if strings.TrimSpace(req.Name) == "" {
		req.Name = strings.TrimSpace(req.Manufacturer + " " + req.Model)
		if req.Name == "" {
			req.Name = "Android SMS Gateway"
		}
	}
	rawSecret := security.RandomHex(32)
	encSecret, _ := s.box.Encrypt(rawSecret)
	gw := &storage.Gateway{
		ID:              uuid.NewString(),
		Name:            req.Name,
		PoolID:          gt.PoolID,
		Manufacturer:    req.Manufacturer,
		Model:           req.Model,
		OSVersion:       req.OSVersion,
		AppVersion:      req.AppVersion,
		RootStatus:      req.RootStatus,
		IsDefaultSmsApp: req.IsDefaultSmsApp,
		BatteryPct:      req.BatteryPct,
		Charging:        req.Charging,
		NetworkType:     req.NetworkType,
		SecretEnc:       encSecret,
		LastIP:          clientIP(r),
	}
	if err := s.store.CreateGateway(gw); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to enroll gateway")
		return
	}
	hCap, dCap := 40, 250
	if p, err := s.store.ResolvePool(gt.PoolID); err == nil {
		hCap, dCap = p.DefaultHourlySimCap, p.DefaultDailySimCap
	}
	if len(req.SIMs) > 0 {
		for i := range req.SIMs {
			req.SIMs[i].Enabled = true
		}
		_ = s.store.UpsertGatewaySIMs(gw.ID, req.SIMs, hCap, dCap)
	}
	_ = s.store.AppendAudit("gw:"+gw.ID, gt.CreatedBy, "gateway", "gateway.enroll", "gateway", gw.ID, clientIP(r), map[string]any{"name": gw.Name, "sims": len(req.SIMs)})
	s.hub.BroadcastAdmins("gateway.enrolled", gw.ID, gw)
	writeJSON(w, http.StatusCreated, map[string]any{
		"gateway_id":     gw.ID,
		"gateway_secret": rawSecret,
		"pool_id":        gw.PoolID,
		"server_url":     s.cfg.PublicURL,
	})
}

func (s *Server) handleGatewaySync(w http.ResponseWriter, r *http.Request) {
	gw := getGateway(r)
	var req struct {
		BatteryPct      int                  `json:"battery_pct"`
		Charging        bool                 `json:"charging"`
		NetworkType     string               `json:"network_type"`
		RootStatus      string               `json:"root_status"`
		IsDefaultSmsApp bool                 `json:"is_default_sms_app"`
		AppVersion      string               `json:"app_version"`
		SIMs            []storage.GatewaySIM `json:"sims"`
	}
	if err := readJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON")
		return
	}
	_ = s.store.TouchGateway(gw.ID, clientIP(r), req.BatteryPct, req.Charging, req.NetworkType, req.RootStatus, req.IsDefaultSmsApp, req.AppVersion)
	if len(req.SIMs) > 0 {
		hCap, dCap := 40, 250
		if p, err := s.store.ResolvePool(gw.PoolID); err == nil {
			hCap, dCap = p.DefaultHourlySimCap, p.DefaultDailySimCap
		}
		_ = s.store.UpsertGatewaySIMs(gw.ID, req.SIMs, hCap, dCap)
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleGatewayWS(w http.ResponseWriter, r *http.Request) {
	gwID := r.URL.Query().Get("gateway_id")
	ts := r.URL.Query().Get("ts")
	nonce := r.URL.Query().Get("nonce")
	sig := r.URL.Query().Get("sig")
	gw, err := s.store.GetGateway(gwID)
	if err != nil || gw.Revoked {
		writeError(w, http.StatusUnauthorized, "gateway not found or revoked")
		return
	}
	secret, err := s.box.Decrypt(gw.SecretEnc)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "credential error")
		return
	}
	if err := s.nonces.VerifyGatewayRequest(secret, gwID, "GET", "/ws/gateway", ts, nonce, sig, nil); err != nil {
		writeError(w, http.StatusUnauthorized, err.Error())
		return
	}
	conn, err := wsUpgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	client := realtime.NewClient(conn, gw.ID, false)
	s.hub.RegisterGateway(gw.ID, client)
	go client.WritePump()
	defer s.hub.UnregisterGateway(gw.ID, client)

	conn.SetReadLimit(4 * 1024 * 1024)
	_ = conn.SetReadDeadline(time.Now().Add(120 * time.Second))
	conn.SetPongHandler(func(string) error { _ = conn.SetReadDeadline(time.Now().Add(120 * time.Second)); return nil })
	conn.SetPingHandler(func(appData string) error {
		_ = conn.SetReadDeadline(time.Now().Add(120 * time.Second))
		return conn.WriteControl(websocket.PongMessage, []byte(appData), time.Now().Add(5*time.Second))
	})

	ip := clientIP(r)
	for {
		_, data, err := conn.ReadMessage()
		if err != nil {
			break
		}
		_ = conn.SetReadDeadline(time.Now().Add(120 * time.Second))
		var env realtime.Envelope
		if err := json.Unmarshal(data, &env); err != nil {
			continue
		}
		switch env.Type {
		case "heartbeat", "gateway.status":
			var st struct {
				BatteryPct      int                  `json:"battery_pct"`
				Charging        bool                 `json:"charging"`
				NetworkType     string               `json:"network_type"`
				RootStatus      string               `json:"root_status"`
				IsDefaultSmsApp bool                 `json:"is_default_sms_app"`
				AppVersion      string               `json:"app_version"`
				SIMs            []storage.GatewaySIM `json:"sims"`
			}
			_ = json.Unmarshal(env.Payload, &st)
			_ = s.store.TouchGateway(gw.ID, ip, st.BatteryPct, st.Charging, st.NetworkType, st.RootStatus, st.IsDefaultSmsApp, st.AppVersion)
			if len(st.SIMs) > 0 {
				hCap, dCap := 40, 250
				if p, err := s.store.ResolvePool(gw.PoolID); err == nil {
					hCap, dCap = p.DefaultHourlySimCap, p.DefaultDailySimCap
				}
				_ = s.store.UpsertGatewaySIMs(gw.ID, st.SIMs, hCap, dCap)
				if refreshed, err := s.store.GetGateway(gw.ID); err == nil {
					gw = refreshed
					refreshed.Online = true
					s.hub.BroadcastAdmins("gateway.updated", gw.ID, refreshed)
				}
			}
		case "sms.report":
			var rep struct {
				MessageID         string `json:"message_id"`
				Status            string `json:"status"` // sent | delivered | failed
				Error             string `json:"error"`
				DeletedFromDevice bool   `json:"deleted_from_device"`
				DeleteNote        string `json:"delete_note"`
			}
			if err := json.Unmarshal(env.Payload, &rep); err == nil && rep.MessageID != "" {
				s.dispatch.HandleDeliveryReport(gw.ID, rep.MessageID, rep.Status, rep.Error, rep.DeletedFromDevice, rep.DeleteNote)
			}
		case "sms.inbound":
			var inb struct {
				From           string `json:"from"`
				Body           string `json:"body"`
				SIMSlot        int    `json:"sim_slot"`
				SubscriptionID int    `json:"subscription_id"`
			}
			if err := json.Unmarshal(env.Payload, &inb); err == nil {
				if fresh, err := s.store.GetGateway(gw.ID); err == nil {
					gw = fresh
				}
				s.dispatch.HandleInboundSMS(gw, inb.From, inb.Body, inb.SIMSlot, inb.SubscriptionID)
			}
		}
	}
}

func (s *Server) handleAdminWS(w http.ResponseWriter, r *http.Request) {
	token := r.URL.Query().Get("token")
	if token == "" {
		token = strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	}
	claims, err := s.tokens.ParseAccessToken(token)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "invalid ws token")
		return
	}
	conn, err := wsUpgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	client := realtime.NewClient(conn, claims.UserID, true)
	s.hub.RegisterAdmin(client)
	go client.WritePump()
	defer s.hub.UnregisterAdmin(client)

	conn.SetReadLimit(1024 * 1024)
	_ = conn.SetReadDeadline(time.Now().Add(120 * time.Second))
	conn.SetPongHandler(func(string) error { _ = conn.SetReadDeadline(time.Now().Add(120 * time.Second)); return nil })
	for {
		if _, _, err := conn.ReadMessage(); err != nil {
			break
		}
		_ = conn.SetReadDeadline(time.Now().Add(120 * time.Second))
	}
}

func (s *Server) handleLatestRelease(w http.ResponseWriter, r *http.Request) {
	force := r.URL.Query().Get("force") == "true"
	s.updateCacheMu.Lock()
	if !force && s.updateCache != nil && time.Since(s.updateCachedAt) < 5*time.Minute {
		cached := s.updateCache
		s.updateCacheMu.Unlock()
		writeJSON(w, http.StatusOK, cached)
		return
	}
	s.updateCacheMu.Unlock()

	httpClient := &http.Client{Timeout: 8 * time.Second}
	req, _ := http.NewRequest("GET", "https://api.github.com/repos/TheHackitect/tsl-telephony/releases/latest", nil)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "TSL-Telephony/"+config.AppVersion)
	resp, err := httpClient.Do(req)
	if err != nil || resp.StatusCode != 200 {
		if resp != nil {
			resp.Body.Close()
		}
		writeJSON(w, http.StatusOK, map[string]any{"version": config.AppVersion, "tag_name": "v" + config.AppVersion, "source": "local_fallback"})
		return
	}
	defer resp.Body.Close()
	var gh struct {
		TagName string `json:"tag_name"`
		Body    string `json:"body"`
		HTMLURL string `json:"html_url"`
		Assets  []struct {
			Name               string `json:"name"`
			Size               int64  `json:"size"`
			BrowserDownloadURL string `json:"browser_download_url"`
		} `json:"assets"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&gh)
	apkURL := ""
	for _, a := range gh.Assets {
		if strings.HasSuffix(strings.ToLower(a.Name), ".apk") {
			apkURL = a.BrowserDownloadURL
			break
		}
	}
	res := map[string]any{
		"tag_name":       gh.TagName,
		"version":        strings.TrimPrefix(gh.TagName, "v"),
		"release_notes":  gh.Body,
		"html_url":       gh.HTMLURL,
		"client_apk_url": apkURL,
		"server_version": config.AppVersion,
		"source":         fmt.Sprintf("github"),
	}
	s.updateCacheMu.Lock()
	s.updateCache = res
	s.updateCachedAt = time.Now()
	s.updateCacheMu.Unlock()
	writeJSON(w, http.StatusOK, res)
}
