package api_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/TheHackitect/tsl-telephony/server/internal/api"
	"github.com/TheHackitect/tsl-telephony/server/internal/config"
	"github.com/TheHackitect/tsl-telephony/server/internal/security"
	"github.com/TheHackitect/tsl-telephony/server/internal/storage"
	"github.com/gorilla/websocket"
)

func doReq(t *testing.T, method, url, bearer, apiKey string, body any) (*http.Response, map[string]any) {
	t.Helper()
	var r io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		r = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, url, r)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	if apiKey != "" {
		req.Header.Set("X-API-Key", apiKey)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("%s %s failed: %v", method, url, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	var out map[string]any
	_ = json.Unmarshal(raw, &out)
	return resp, out
}

func dialGateway(t *testing.T, baseURL, gwID, gwSecret string) *websocket.Conn {
	t.Helper()
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	nonce := security.RandomHex(12)
	sig := security.ComputeGatewaySignature(gwSecret, "GET", "/ws/gateway", ts, nonce, nil)
	wsURL := "ws" + strings.TrimPrefix(baseURL, "http") + "/ws/gateway?gateway_id=" + gwID + "&ts=" + ts + "&nonce=" + nonce + "&sig=" + sig
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial gateway ws failed: %v", err)
	}
	return conn
}

func TestTelephonyPoolOTPBulkAndConversations(t *testing.T) {
	tmp := t.TempDir()
	cfg := &config.Config{
		DataDir:             tmp,
		PublicURL:           "http://localhost:8450",
		JWTSecret:           security.RandomHex(32),
		EncKeyHex:           security.RandomHex(32),
		AccessTokenTTLMin:   30,
		RefreshTokenTTLDays: 7,
		RateLimitRPM:        600,
	}
	store, err := storage.Open(tmp)
	if err != nil {
		t.Fatalf("store open: %v", err)
	}
	defer store.Close()
	srv, err := api.NewServer(cfg, store)
	if err != nil {
		t.Fatalf("new server: %v", err)
	}
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	// 1. Initial Admin Setup
	resp, setupRes := doReq(t, "POST", ts.URL+"/api/v1/auth/setup", "", "", map[string]any{
		"email": "founder@tslweb.site", "name": "TSL Admin", "password": "StrongPassword!2026",
	})
	if resp.StatusCode != 200 {
		t.Fatalf("setup failed: %d %v", resp.StatusCode, setupRes)
	}
	jwt := setupRes["access_token"].(string)

	// 2. Create Gateway Enrollment Token & Enroll TWO Dual-SIM Android Phones into the Pool
	resp, tokRes := doReq(t, "POST", ts.URL+"/api/v1/gateway-tokens", jwt, "", map[string]any{
		"label": "Multi-Phone Pool", "max_uses": 5, "ttl_hours": 24,
	})
	if resp.StatusCode != 201 {
		t.Fatalf("create gateway token failed: %d", resp.StatusCode)
	}
	enrollToken := tokRes["token"].(map[string]any)["token"].(string)

	enrollPhone := func(name, carrier1, carrier2 string) (string, string) {
		resp, res := doReq(t, "POST", ts.URL+"/api/v1/gateway/enroll", "", "", map[string]any{
			"enrollment_token":   enrollToken,
			"name":               name,
			"manufacturer":       "Xiaomi",
			"model":              "Redmi",
			"root_status":        "rooted",
			"is_default_sms_app": true,
			"battery_pct":        88,
			"sims": []map[string]any{
				{"slot_index": 1, "subscription_id": 11, "carrier_name": carrier1, "phone_number": "+2348030000001"},
				{"slot_index": 2, "subscription_id": 22, "carrier_name": carrier2, "phone_number": "+2348020000002"},
			},
		})
		if resp.StatusCode != 201 {
			t.Fatalf("enroll %s failed: %d %v", name, resp.StatusCode, res)
		}
		return res["gateway_id"].(string), res["gateway_secret"].(string)
	}

	gw1ID, gw1Sec := enrollPhone("Gateway-Phone-1", "MTN NG", "Airtel NG")
	gw2ID, gw2Sec := enrollPhone("Gateway-Phone-2", "Glo NG", "9mobile")

	conn1 := dialGateway(t, ts.URL, gw1ID, gw1Sec)
	defer conn1.Close()
	conn2 := dialGateway(t, ts.URL, gw2ID, gw2Sec)
	defer conn2.Close()

	// 3. Issue a Scoped Developer API Key
	resp, keyRes := doReq(t, "POST", ts.URL+"/api/v1/api-keys", jwt, "", map[string]any{
		"name":           "Checkout Service",
		"scopes":         []string{"sms:send", "otp:manage", "bulk:send", "conversations:read", "conversations:reply", "devices:read"},
		"rate_limit_rpm": 60,
		"hourly_limit":   100,
		"daily_limit":    1000,
	})
	if resp.StatusCode != 201 {
		t.Fatalf("create api key failed: %d %v", resp.StatusCode, keyRes)
	}
	rawKey := keyRes["raw_key"].(string)

	// 4. Send Managed OTP via Developer API Key (with carrier_match -> should select MTN SIM on Phone 1 + delete_after_send=true!)
	resp, otpRes := doReq(t, "POST", ts.URL+"/api/v1/otp/send", "", rawKey, map[string]any{
		"to":       "+2348031234567",
		"app_name": "TSL Pay",
		"strategy": "carrier_match",
	})
	if resp.StatusCode != 202 || otpRes["delete_after_send"] != true {
		t.Fatalf("otp send failed: %d %v", resp.StatusCode, otpRes)
	}
	challengeID := otpRes["challenge_id"].(string)
	otpMsgID := otpRes["message_id"].(string)

	// Read dispatched SMS frame from Phone 1 & extract 6-digit OTP code
	_ = conn1.SetReadDeadline(time.Now().Add(3 * time.Second))
	_, frameRaw, err := conn1.ReadMessage()
	if err != nil {
		t.Fatalf("gateway 1 did not receive OTP sms.send: %v", err)
	}
	var env struct {
		Type    string `json:"type"`
		Payload struct {
			MessageID       string `json:"message_id"`
			Body            string `json:"body"`
			DeleteAfterSend bool   `json:"delete_after_send"`
		} `json:"payload"`
	}
	_ = json.Unmarshal(frameRaw, &env)
	if env.Type != "sms.send" || !env.Payload.DeleteAfterSend || env.Payload.MessageID != otpMsgID {
		t.Fatalf("unexpected sms.send frame: %s", string(frameRaw))
	}

	// Phone 1 reports SENT + DELETED_FROM_DEVICE = true
	_ = conn1.WriteJSON(map[string]any{
		"type": "sms.report",
		"payload": map[string]any{
			"message_id":          otpMsgID,
			"status":              "sent",
			"deleted_from_device": true,
			"delete_note":         "Deleted from SMS DB via root",
		},
	})
	time.Sleep(150 * time.Millisecond)

	resp, msgCheck := doReq(t, "GET", ts.URL+"/api/v1/messages/"+otpMsgID, "", rawKey, nil)
	if resp.StatusCode != 200 || msgCheck["message"].(map[string]any)["deleted_from_device"] != true {
		t.Fatalf("expected deleted_from_device=true, got %d %v", resp.StatusCode, msgCheck)
	}

	// Extract 6-digit code from SMS body and verify via /api/v1/otp/verify
	var code string
	for _, tok := range strings.Fields(env.Payload.Body) {
		clean := strings.Trim(tok, ".,!")
		if len(clean) == 6 {
			if _, err := strconv.Atoi(clean); err == nil {
				code = clean
				break
			}
		}
	}
	if code == "" {
		t.Fatalf("could not parse 6-digit OTP from body: %s", env.Payload.Body)
	}
	resp, verRes := doReq(t, "POST", ts.URL+"/api/v1/otp/verify", "", rawKey, map[string]any{
		"challenge_id": challengeID, "code": code,
	})
	if resp.StatusCode != 200 || verRes["verified"] != true {
		t.Fatalf("OTP verification failed: %d %v", resp.StatusCode, verRes)
	}

	// 5. Simulate Inbound Customer Reply -> Conversation Thread + Sticky Reply + STOP Opt-Out Suppression
	_ = conn1.WriteJSON(map[string]any{
		"type": "sms.inbound",
		"payload": map[string]any{
			"from": "+2348095551111", "body": "Hi, is the promo still active?", "sim_slot": 1, "subscription_id": 11,
		},
	})
	_ = conn2.WriteJSON(map[string]any{
		"type": "sms.inbound",
		"payload": map[string]any{
			"from": "+2348099990000", "body": "STOP", "sim_slot": 1, "subscription_id": 11,
		},
	})
	time.Sleep(200 * time.Millisecond)

	// Bulk marketing campaign should automatically skip the STOP-suppressed number!
	resp, bulkRes := doReq(t, "POST", ts.URL+"/api/v1/sms/bulk", "", rawKey, map[string]any{
		"name":          "Holiday Promo",
		"mode":          "marketing",
		"strategy":      "random",
		"template":      "Hi {{name}}, enjoy 20% off today!",
		"jitter_min_ms": 10,
		"jitter_max_ms": 20,
		"recipients": []map[string]any{
			{"to": "+2348095551111", "name": "Ada"},
			{"to": "+2348099990000", "name": "OptedOutUser"},
		},
	})
	if resp.StatusCode != 202 {
		t.Fatalf("bulk campaign failed: %d %v", resp.StatusCode, bulkRes)
	}
	camp := bulkRes["campaign"].(map[string]any)
	if camp["total_count"].(float64) != 1 || camp["opted_out_skipped"].(float64) != 1 {
		t.Fatalf("expected 1 eligible + 1 opted_out_skipped, got %v", camp)
	}

	// 6. Verify Conversations & Sticky Reply + Hash-Chained Audit Integrity
	resp, convRes := doReq(t, "GET", ts.URL+"/api/v1/conversations", "", rawKey, nil)
	if resp.StatusCode != 200 || len(convRes["conversations"].([]any)) < 1 {
		t.Fatalf("expected conversations list, got %d %v", resp.StatusCode, convRes)
	}
	resp, audRes := doReq(t, "GET", ts.URL+"/api/v1/audit/verify", jwt, "", nil)
	if resp.StatusCode != 200 || audRes["valid"] != true {
		t.Fatalf("audit chain verify failed: %d %v", resp.StatusCode, audRes)
	}

	// 7. Verify Official API Documentation Endpoints (Catalog, OpenAPI 3.1, Markdown, and Multi-Page PDF)
	resp, catRes := doReq(t, "GET", ts.URL+"/api/v1/docs/catalog", "", "", nil)
	if resp.StatusCode != 200 || len(catRes["endpoints"].([]any)) < 30 {
		t.Fatalf("expected 30+ documented endpoints in catalog, got %d %v", resp.StatusCode, catRes)
	}

	resp, oaRes := doReq(t, "GET", ts.URL+"/api/v1/docs/openapi.json", "", "", nil)
	if resp.StatusCode != 200 || oaRes["openapi"] != "3.1.0" {
		t.Fatalf("openapi 3.1 failed: %d %v", resp.StatusCode, oaRes)
	}

	pdfResp, err := http.Get(ts.URL + "/api/v1/docs/pdf")
	if err != nil {
		t.Fatalf("GET /api/v1/docs/pdf failed: %v", err)
	}
	defer pdfResp.Body.Close()
	pdfBytes, _ := io.ReadAll(pdfResp.Body)
	if pdfResp.StatusCode != 200 || !strings.Contains(pdfResp.Header.Get("Content-Type"), "application/pdf") {
		t.Fatalf("expected application/pdf 200, got %d %s", pdfResp.StatusCode, pdfResp.Header.Get("Content-Type"))
	}
	if !bytes.HasPrefix(pdfBytes, []byte("%PDF-")) || len(pdfBytes) < 10000 {
		t.Fatalf("expected valid multi-page PDF (>10KB), got %d bytes", len(pdfBytes))
	}

	mdResp, err := http.Get(ts.URL + "/api/v1/docs/markdown")
	if err != nil {
		t.Fatalf("GET /api/v1/docs/markdown failed: %v", err)
	}
	defer mdResp.Body.Close()
	mdBytes, _ := io.ReadAll(mdResp.Body)
	if mdResp.StatusCode != 200 || !strings.Contains(string(mdBytes), "/api/v1/otp/send") {
		t.Fatalf("markdown docs invalid: %d", mdResp.StatusCode)
	}
}
