package api

import (
	"bytes"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/TheHackitect/tsl-telephony/server/internal/config"
	"github.com/go-pdf/fpdf"
)

func (s *Server) resolvedPublicBaseURL(r *http.Request) string {
	if q := strings.TrimSpace(r.URL.Query().Get("base_url")); strings.HasPrefix(q, "http://") || strings.HasPrefix(q, "https://") {
		return strings.TrimRight(q, "/")
	}
	if host := strings.TrimSpace(r.Host); host != "" && !strings.HasPrefix(host, "127.0.0.1") && !strings.HasPrefix(host, "localhost") {
		scheme := "https"
		if r.TLS == nil && !strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
			scheme = "http"
		}
		return scheme + "://" + host
	}
	if s.cfg.PublicURL != "" {
		return strings.TrimRight(s.cfg.PublicURL, "/")
	}
	return "http://127.0.0.1:8450"
}

// handleDocsCatalog returns the structured catalog of every endpoint for the Web API Reference view.
func (s *Server) handleDocsCatalog(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"version":   config.AppVersion,
		"base_url":  s.resolvedPublicBaseURL(r),
		"endpoints": BuildAPICatalog(),
	})
}

// handleDocsOpenAPI serves a complete machine-readable OpenAPI 3.1.0 JSON specification.
func (s *Server) handleDocsOpenAPI(w http.ResponseWriter, r *http.Request) {
	baseURL := s.resolvedPublicBaseURL(r)
	catalog := BuildAPICatalog()

	paths := make(map[string]map[string]any)
	for _, ep := range catalog {
		if strings.HasPrefix(ep.Path, "/ws/") {
			continue
		}
		m := strings.ToLower(ep.Method)
		if paths[ep.Path] == nil {
			paths[ep.Path] = make(map[string]any)
		}

		params := make([]map[string]any, 0)
		bodyProps := make(map[string]any)
		bodyReq := make([]string, 0)
		for _, p := range ep.Params {
			if p.In == "path" || p.In == "query" {
				params = append(params, map[string]any{
					"name":        p.Name,
					"in":          p.In,
					"required":    p.Required || p.In == "path",
					"description": p.Description,
					"schema":      map[string]any{"type": p.Type},
				})
			} else {
				prop := map[string]any{"type": p.Type, "description": p.Description}
				if p.DefaultVal != "" {
					prop["default"] = p.DefaultVal
				}
				bodyProps[p.Name] = prop
				if p.Required {
					bodyReq = append(bodyReq, p.Name)
				}
			}
		}

		op := map[string]any{
			"operationId": ep.ID,
			"tags":        []string{ep.Category},
			"summary":     ep.Title,
			"description": ep.Summary,
			"responses": map[string]any{
				fmt.Sprintf("%d", ep.ResponseStatus): map[string]any{
					"description": "Success",
					"content": map[string]any{
						"application/json": map[string]any{
							"example": ep.ResponseExample,
						},
					},
				},
				"401": map[string]any{"description": "Unauthorized — invalid or missing API key / Bearer token"},
				"429": map[string]any{"description": "Too Many Requests — RPM, hourly, daily, or monthly quota exceeded"},
			},
		}
		if len(params) > 0 {
			op["parameters"] = params
		}
		if len(bodyProps) > 0 {
			schema := map[string]any{"type": "object", "properties": bodyProps}
			if len(bodyReq) > 0 {
				schema["required"] = bodyReq
			}
			op["requestBody"] = map[string]any{
				"required": true,
				"content": map[string]any{
					"application/json": map[string]any{
						"schema":  schema,
						"example": ep.RequestExample,
					},
				},
			}
		}
		if ep.Scope != "" {
			op["security"] = []map[string]any{{"ApiKeyAuth": []string{}}, {"BearerAuth": []string{}}}
		} else if strings.Contains(ep.Auth, "Admin JWT") {
			op["security"] = []map[string]any{{"BearerAuth": []string{}}}
		}
		paths[ep.Path][m] = op
	}

	spec := map[string]any{
		"openapi": "3.1.0",
		"info": map[string]any{
			"title":       "TSL Telephony Official Developer API",
			"version":     config.AppVersion,
			"description": "Self-hosted multi-phone & dual-SIM Android SMS gateway, managed auto-deleting OTP, anti-spam bulk SMS, and two-way conversation follow-up API by Thehackitect Solutions Limited.",
			"contact": map[string]any{
				"name": "Thehackitect Solutions Limited",
				"url":  "https://tslweb.site",
			},
			"license": map[string]any{
				"name": "Apache-2.0",
			},
		},
		"servers": []map[string]any{
			{"url": baseURL, "description": "Active TSL Telephony Server"},
		},
		"components": map[string]any{
			"securitySchemes": map[string]any{
				"ApiKeyAuth": map[string]any{
					"type":        "apiKey",
					"in":          "header",
					"name":        "X-API-Key",
					"description": "Scoped developer API key (tsl_tel_live_...). Also accepted as Authorization: Bearer tsl_tel_live_...",
				},
				"BearerAuth": map[string]any{
					"type":         "http",
					"scheme":       "bearer",
					"bearerFormat": "JWT",
					"description":  "Administrator JWT issued by POST /api/v1/auth/login",
				},
			},
		},
		"paths": paths,
	}

	if r.URL.Query().Get("download") == "1" {
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="tsl-telephony-openapi-v%s.json"`, config.AppVersion))
	}
	writeJSON(w, http.StatusOK, spec)
}

// handleDocsMarkdown streams the entire official API documentation as clean Markdown (.md).
func (s *Server) handleDocsMarkdown(w http.ResponseWriter, r *http.Request) {
	baseURL := s.resolvedPublicBaseURL(r)
	catalog := BuildAPICatalog()
	var sb strings.Builder

	sb.WriteString(fmt.Sprintf("# TSL Telephony Official Developer API Documentation (v%s)\n\n", config.AppVersion))
	sb.WriteString("**Vendor:** Thehackitect Solutions Limited (https://tslweb.site)  \n")
	sb.WriteString(fmt.Sprintf("**Base URL:** `%s`  \n", baseURL))
	sb.WriteString(fmt.Sprintf("**Generated:** %s  \n\n---\n\n", time.Now().UTC().Format("2006-01-02 15:04 UTC")))

	sb.WriteString("## 1. Authentication & Security\n\n")
	sb.WriteString("- **Scoped Developer API Key**: Send `X-API-Key: tsl_tel_live_<token>` (or `Authorization: Bearer tsl_tel_live_<token>`).\n")
	sb.WriteString("- **Available Scopes**: `sms:send`, `otp:manage`, `bulk:send`, `conversations:read`, `conversations:reply`, `devices:read`, `*`.\n")
	sb.WriteString("- **Rate Limiting & Quotas**: Enforced per API key (RPM, hourly, daily, monthly) and per physical SIM card (hourly & daily anti-spam caps). Exceeding quotas returns HTTP `429`.\n")
	sb.WriteString("- **Webhook Signatures**: All outbound webhooks include `X-TSL-Telephony-Event`, `X-TSL-Telephony-Timestamp`, and `X-TSL-Telephony-Signature: sha256=<HMAC-SHA256(secret, timestamp + \".\" + rawBody)>`.\n\n")

	sb.WriteString("## 2. Smart Routing Strategies & OTP Auto-Deletion\n\n")
	sb.WriteString("| Strategy | Behavior |\n|---|---|\n")
	sb.WriteString("| `random` | Cryptographically uniform random selection across eligible online phones & SIMs |\n")
	sb.WriteString("| `round_robin` | Strict rotation across all enabled SIMs in the pool |\n")
	sb.WriteString("| `least_used` | Selects the SIM with the lowest rolling hourly/daily usage (ideal for anti-spam bulk) |\n")
	sb.WriteString("| `carrier_match` | Matches recipient carrier prefix (MTN, Airtel, Glo, 9mobile) to an on-net SIM |\n")
	sb.WriteString("| `sticky_conversation` | Routes follow-up replies through the exact same phone & SIM the customer texted |\n")
	sb.WriteString("| `pinned` | Dispatches through a specific `gateway_id` and/or `sim_slot` (1 or 2) |\n\n")
	sb.WriteString("**Immediate OTP Deletion (`delete_after_send: true`)**: After Android confirms carrier dispatch (`RESULT_OK`), the gateway phone deletes the SMS from `content://sms` via either the **Default SMS App Role** (unrooted) or the **persistent root `su` shell** (rooted), and reports `deleted_from_device` + `delete_note` honestly.\n\n")

	sb.WriteString("## 3. Complete Endpoint Reference\n\n")
	lastCat := ""
	for _, ep := range catalog {
		if ep.Category != lastCat {
			lastCat = ep.Category
			sb.WriteString(fmt.Sprintf("### %s\n\n", lastCat))
		}
		sb.WriteString(fmt.Sprintf("#### `%s %s` — %s\n\n", ep.Method, ep.Path, ep.Title))
		sb.WriteString(fmt.Sprintf("- **Auth:** %s\n", ep.Auth))
		sb.WriteString(fmt.Sprintf("- **Summary:** %s\n\n", ep.Summary))
		if len(ep.Params) > 0 {
			sb.WriteString("| Parameter | In | Type | Required | Default | Description |\n|---|---|---|---|---|---|\n")
			for _, p := range ep.Params {
				req := "No"
				if p.Required {
					req = "Yes"
				}
				sb.WriteString(fmt.Sprintf("| `%s` | %s | `%s` | %s | %s | %s |\n", p.Name, p.In, p.Type, req, p.DefaultVal, p.Description))
			}
			sb.WriteString("\n")
		}
		if ep.RequestExample != "" {
			sb.WriteString("**Request Example:**\n```json\n" + ep.RequestExample + "\n```\n\n")
		}
		sb.WriteString(fmt.Sprintf("**Response (`HTTP %d`):**\n```json\n%s\n```\n\n---\n\n", ep.ResponseStatus, ep.ResponseExample))
	}

	w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="TSL-Telephony-Official-API-Documentation-v%s.md"`, config.AppVersion))
	_, _ = w.Write([]byte(sb.String()))
}

func pdfSafe(s string) string {
	r := strings.NewReplacer(
		"—", "-",
		"–", "-",
		"•", "*",
		"✓", "[OK]",
		"→", "->",
		"←", "<-",
		"“", "\"",
		"”", "\"",
		"‘", "'",
		"’", "'",
		"…", "...",
		"©", "(c)",
		"±", "+/-",
		"\t", "  ",
	)
	out := r.Replace(s)
	var b strings.Builder
	for _, ch := range out {
		if ch == '\n' || ch == '\r' || (ch >= 32 && ch <= 126) {
			b.WriteRune(ch)
		} else {
			b.WriteByte('?')
		}
	}
	return b.String()
}

// handleDocsPDF builds and streams a styled, multi-page official PDF developer manual.
func (s *Server) handleDocsPDF(w http.ResponseWriter, r *http.Request) {
	baseURL := s.resolvedPublicBaseURL(r)
	catalog := BuildAPICatalog()
	genDate := time.Now().UTC().Format("02 Jan 2006 15:04 UTC")

	pdf := fpdf.New("P", "mm", "A4", "")
	pdf.AliasNbPages("{nb}")
	pdf.SetMargins(15, 18, 15)
	pdf.SetAutoPageBreak(true, 18)
	pdf.SetTitle("TSL Telephony Official Developer API Documentation", false)
	pdf.SetAuthor("Thehackitect Solutions Limited", false)
	pdf.SetCreator("TSL Telephony v"+config.AppVersion, false)

	// Header & Footer for pages >= 2
	pdf.SetHeaderFuncMode(func() {
		if pdf.PageNo() == 1 {
			return
		}
		pdf.SetY(8)
		pdf.SetFont("Helvetica", "B", 8)
		pdf.SetTextColor(14, 116, 144)
		pdf.CellFormat(90, 5, pdfSafe("TSL TELEPHONY - OFFICIAL API DOCUMENTATION v"+config.AppVersion), "", 0, "L", false, 0, "")
		pdf.SetFont("Helvetica", "", 8)
		pdf.SetTextColor(100, 116, 139)
		pdf.CellFormat(90, 5, pdfSafe(baseURL), "", 1, "R", false, 0, "")
		pdf.SetDrawColor(203, 213, 225)
		pdf.Line(15, 14, 195, 14)
		pdf.SetY(18)
	}, true)

	pdf.SetFooterFunc(func() {
		if pdf.PageNo() == 1 {
			return
		}
		pdf.SetY(-13)
		pdf.SetDrawColor(203, 213, 225)
		pdf.Line(15, 283, 195, 283)
		pdf.SetFont("Helvetica", "", 8)
		pdf.SetTextColor(100, 116, 139)
		pdf.CellFormat(120, 6, pdfSafe("(c) 2026 Thehackitect Solutions Limited (https://tslweb.site)"), "", 0, "L", false, 0, "")
		pdf.CellFormat(60, 6, fmt.Sprintf("Page %d of {nb}", pdf.PageNo()), "", 0, "R", false, 0, "")
	})

	// ==================== COVER PAGE ====================
	pdf.AddPage()
	// Deep navy top banner
	pdf.SetFillColor(7, 17, 36)
	pdf.Rect(0, 0, 210, 96, "F")
	// Cyan accent strip
	pdf.SetFillColor(6, 182, 212)
	pdf.Rect(0, 96, 210, 3, "F")

	pdf.SetY(24)
	pdf.SetX(18)
	pdf.SetFont("Helvetica", "B", 10)
	pdf.SetTextColor(34, 211, 238)
	pdf.CellFormat(174, 6, "THEHACKITECT SOLUTIONS LIMITED  |  OFFICIAL DEVELOPER REFERENCE", "", 1, "L", false, 0, "")

	pdf.SetX(18)
	pdf.SetFont("Helvetica", "B", 28)
	pdf.SetTextColor(255, 255, 255)
	pdf.CellFormat(174, 14, "TSL Telephony API", "", 1, "L", false, 0, "")

	pdf.SetX(18)
	pdf.SetFont("Helvetica", "", 13)
	pdf.SetTextColor(203, 213, 225)
	pdf.MultiCell(174, 7, pdfSafe("Self-Hosted Multi-Phone & Dual-SIM Android SMS Gateway, Auto-Deleting Managed OTP, Anti-Spam Bulk Campaigns & Two-Way Conversation Follow-Up Ecosystem"), "", "L", false)

	pdf.Ln(6)
	pdf.SetX(18)
	pdf.SetFont("Courier", "B", 10)
	pdf.SetTextColor(16, 185, 129)
	pdf.CellFormat(174, 6, pdfSafe("Version: v"+config.AppVersion+"   |   OpenAPI 3.1.0   |   Base URL: "+baseURL), "", 1, "L", false, 0, "")

	// Metadata Box
	pdf.SetY(112)
	pdf.SetFillColor(248, 250, 252)
	pdf.SetDrawColor(203, 213, 225)
	pdf.Rect(15, 110, 180, 34, "DF")
	pdf.SetXY(20, 114)
	pdf.SetFont("Helvetica", "B", 9.5)
	pdf.SetTextColor(15, 23, 42)
	pdf.CellFormat(45, 6, "Official Website:", "", 0, "L", false, 0, "")
	pdf.SetFont("Courier", "", 9.5)
	pdf.CellFormat(125, 6, "https://tslweb.site", "", 1, "L", false, 0, "")
	pdf.SetX(20)
	pdf.SetFont("Helvetica", "B", 9.5)
	pdf.CellFormat(45, 6, "Production Endpoint:", "", 0, "L", false, 0, "")
	pdf.SetFont("Courier", "", 9.5)
	pdf.CellFormat(125, 6, pdfSafe(baseURL), "", 1, "L", false, 0, "")
	pdf.SetX(20)
	pdf.SetFont("Helvetica", "B", 9.5)
	pdf.CellFormat(45, 6, "Documented Endpoints:", "", 0, "L", false, 0, "")
	pdf.SetFont("Helvetica", "", 9.5)
	pdf.CellFormat(125, 6, fmt.Sprintf("%d REST & WebSocket Endpoints across 8 Categories", len(catalog)), "", 1, "L", false, 0, "")
	pdf.SetX(20)
	pdf.SetFont("Helvetica", "B", 9.5)
	pdf.CellFormat(45, 6, "Generated:", "", 0, "L", false, 0, "")
	pdf.SetFont("Helvetica", "", 9.5)
	pdf.CellFormat(125, 6, pdfSafe(genDate), "", 1, "L", false, 0, "")

	// Table of Contents on Cover
	pdf.SetY(154)
	pdf.SetFont("Helvetica", "B", 13)
	pdf.SetTextColor(15, 23, 42)
	pdf.CellFormat(180, 8, "Contents", "", 1, "L", false, 0, "")
	pdf.SetDrawColor(6, 182, 212)
	pdf.Line(15, pdf.GetY(), 55, pdf.GetY())
	pdf.Ln(4)

	tocItems := []string{
		"1.  Authentication, API Key Scopes & Rate Limiting",
		"2.  Multi-Phone / Dual-SIM Routing Engine & Immediate OTP Auto-Deletion",
		"3.  Quickstart SDK Examples (cURL, Python, TypeScript, Go, PHP)",
		"4.  Complete REST & WebSocket Endpoint Reference (All Endpoints)",
		"5.  Webhook Events & HMAC-SHA256 Signature Verification",
		"6.  HTTP Status & Error Codes Reference",
	}
	pdf.SetFont("Helvetica", "", 10.5)
	pdf.SetTextColor(51, 65, 85)
	for _, item := range tocItems {
		pdf.CellFormat(180, 7.5, pdfSafe(item), "", 1, "L", false, 0, "")
	}

	pdf.SetY(262)
	pdf.SetFont("Helvetica", "", 8.5)
	pdf.SetTextColor(100, 116, 139)
	pdf.MultiCell(180, 4.5, pdfSafe("Copyright (c) 2026 Thehackitect Solutions Limited. All rights reserved. Distributed under Apache-2.0 License. Machine-readable OpenAPI 3.1.0 schema available at "+baseURL+"/api/v1/docs/openapi.json"), "", "L", false)

	// Helper helpers for inner pages
	sectionHeading := func(title string) {
		if pdf.GetY() > 245 {
			pdf.AddPage()
		}
		pdf.Ln(3)
		pdf.SetFillColor(15, 23, 42)
		pdf.SetTextColor(255, 255, 255)
		pdf.SetFont("Helvetica", "B", 11.5)
		pdf.CellFormat(180, 8, "  "+pdfSafe(title), "", 1, "L", true, 0, "")
		pdf.Ln(3)
		pdf.SetTextColor(30, 41, 59)
	}

	codeBlock := func(label, code string) {
		if pdf.GetY() > 245 {
			pdf.AddPage()
		}
		if label != "" {
			pdf.SetFont("Helvetica", "B", 8.5)
			pdf.SetTextColor(71, 85, 105)
			pdf.CellFormat(180, 5, pdfSafe(label), "", 1, "L", false, 0, "")
		}
		pdf.SetFillColor(241, 245, 249)
		pdf.SetDrawColor(203, 213, 225)
		pdf.SetFont("Courier", "", 7.8)
		pdf.SetTextColor(15, 23, 42)
		pdf.MultiCell(180, 4.0, pdfSafe(code), "1", "L", true)
		pdf.Ln(2)
	}

	// ==================== SECTION 1 & 2 ====================
	pdf.AddPage()
	sectionHeading("1. Authentication, API Key Scopes & Rate Limiting")
	pdf.SetFont("Helvetica", "", 9.5)
	pdf.MultiCell(180, 5, pdfSafe("TSL Telephony secures every endpoint using three distinct cryptographic authentication mechanisms:"), "", "L", false)
	pdf.Ln(2)

	authRows := [][]string{
		{"Developer API Key", "X-API-Key: tsl_tel_live_... (or Bearer)", "Scoped per-application tokens with RPM, hourly, daily, monthly quotas & optional IP allowlist."},
		{"Admin Session JWT", "Authorization: Bearer <jwt>", "Short-lived HS256 JWT + rotating refresh token with RBAC roles: viewer, developer, admin, super_admin."},
		{"Android Gateway HMAC", "X-Gateway-ID/Timestamp/Nonce/Signature", "Mutual HMAC-SHA256 with +/-5 min timestamp window & single-use replay-protected nonces."},
	}
	pdf.SetFont("Helvetica", "B", 8.5)
	pdf.SetFillColor(226, 232, 240)
	pdf.CellFormat(38, 6, "Scheme", "1", 0, "L", true, 0, "")
	pdf.CellFormat(62, 6, "Header / Mechanism", "1", 0, "L", true, 0, "")
	pdf.CellFormat(80, 6, "Scope & Security Controls", "1", 1, "L", true, 0, "")
	pdf.SetFont("Helvetica", "", 8)
	for _, row := range authRows {
		y0 := pdf.GetY()
		pdf.SetXY(15+100, y0)
		pdf.MultiCell(80, 4.5, pdfSafe(row[2]), "1", "L", false)
		h := pdf.GetY() - y0
		if h < 6 {
			h = 6
		}
		pdf.SetXY(15, y0)
		pdf.CellFormat(38, h, pdfSafe(row[0]), "1", 0, "L", false, 0, "")
		pdf.CellFormat(62, h, pdfSafe(row[1]), "1", 0, "L", false, 0, "")
		pdf.SetY(y0 + h)
	}

	pdf.Ln(3)
	pdf.SetFont("Helvetica", "B", 9)
	pdf.CellFormat(180, 5, "Developer API Key Scopes:", "", 1, "L", false, 0, "")
	pdf.SetFont("Courier", "", 8.2)
	pdf.MultiCell(180, 4.5, pdfSafe("sms:send            -> POST /api/v1/sms/send\notp:manage          -> POST /api/v1/otp/send, POST /api/v1/otp/verify\nbulk:send           -> POST /api/v1/sms/bulk, GET /api/v1/campaigns\nconversations:read  -> GET /api/v1/conversations, /messages, /suppression\nconversations:reply -> POST /api/v1/conversations/{id}/reply, PATCH /conversations/{id}\ndevices:read        -> GET /api/v1/pools, GET /api/v1/gateways\n*                   -> Full developer API access across all messaging scopes"), "", "L", false)

	sectionHeading("2. Smart Multi-Phone / Dual-SIM Routing & OTP Auto-Deletion")
	pdf.SetFont("Helvetica", "", 9.2)
	pdf.MultiCell(180, 4.8, pdfSafe("Connect unlimited single- or dual-SIM Android phones into pools. Every dispatch evaluates online phones, active SIM slots, cooldown timers, and per-SIM rolling hourly/daily limits before routing:"), "", "L", false)
	pdf.Ln(1.5)
	strats := [][]string{
		{"random", "Cryptographically uniform random selection across eligible online phones & SIMs."},
		{"round_robin", "Deterministic rotation across every active SIM card in the pool."},
		{"least_used", "Selects the SIM with lowest hourly/daily send count (recommended for anti-spam bulk)."},
		{"carrier_match", "Matches recipient carrier prefix (e.g. MTN, Airtel, Glo, 9mobile) to an on-net SIM."},
		{"sticky_conversation", "Pins follow-up replies to the exact phone & SIM previously used with that contact."},
		{"pinned", "Dispatches explicitly through caller-provided gateway_id and/or sim_slot (1 or 2)."},
	}
	for _, st := range strats {
		pdf.SetFont("Courier", "B", 8.5)
		pdf.SetTextColor(14, 116, 144)
		pdf.CellFormat(40, 5, st[0], "", 0, "L", false, 0, "")
		pdf.SetFont("Helvetica", "", 8.5)
		pdf.SetTextColor(30, 41, 59)
		pdf.MultiCell(140, 5, pdfSafe(st[1]), "", "L", false)
	}
	pdf.Ln(2)
	pdf.SetFont("Helvetica", "B", 9)
	pdf.CellFormat(180, 5, "Immediate OTP Deletion on Gateway Phones (delete_after_send: true):", "", 1, "L", false, 0, "")
	pdf.SetFont("Helvetica", "", 8.8)
	pdf.MultiCell(180, 4.6, pdfSafe("When delete_after_send is true (default for /api/v1/otp/send), once the carrier confirms dispatch (RESULT_OK), the Android Gateway Client immediately removes the sent SMS from content://sms using either (1) Android Default SMS App Role (works without root) or (2) a single persistent root su shell (zero Superuser toast spam). The exact result is reported back in deleted_from_device and delete_note."), "", "L", false)

	// ==================== SECTION 3: SDK QUICKSTARTS ====================
	sectionHeading("3. Multi-Language Quickstart Examples")
	codeBlock("cURL — Send Auto-Deleting OTP", fmt.Sprintf(`curl -X POST "%s/api/v1/otp/send" \
  -H "Content-Type: application/json" \
  -H "X-API-Key: tsl_tel_live_YOUR_API_KEY" \
  -d '{"to":"+2348031234567","app_name":"TSL Pay","pool":"otp","strategy":"carrier_match","delete_after_send":true}'`, baseURL))

	codeBlock("Python (requests) — Send Smart Bulk Campaign with Follow-Up", fmt.Sprintf(`import requests

resp = requests.post(
    "%s/api/v1/sms/bulk",
    headers={"X-API-Key": "tsl_tel_live_YOUR_API_KEY"},
    json={
        "name": "VIP Launch", "pool": "marketing", "strategy": "least_used",
        "template": "Hi {{name}}, reply YES for early access or STOP to opt out.",
        "jitter_min_ms": 2500, "jitter_max_ms": 6500, "track_conversation": True,
        "recipients": [{"to": "+2348031234567", "name": "Adaeze"}],
    },
    timeout=15,
)
print(resp.json())`, baseURL))

	codeBlock("TypeScript / Node.js (fetch) — Send SMS & Check Status", fmt.Sprintf(`const res = await fetch("%s/api/v1/sms/send", {
  method: "POST",
  headers: { "Content-Type": "application/json", "X-API-Key": "tsl_tel_live_YOUR_API_KEY" },
  body: JSON.stringify({ to: "+2348031234567", message: "Order confirmed!", strategy: "random" }),
});
console.log(await res.json());`, baseURL))

	// ==================== SECTION 4: ALL ENDPOINTS ====================
	pdf.AddPage()
	sectionHeading(fmt.Sprintf("4. Complete API Endpoint Reference (%d Endpoints)", len(catalog)))

	// Compact Summary Index Table of ALL endpoints first!
	pdf.SetFont("Helvetica", "B", 8)
	pdf.SetFillColor(226, 232, 240)
	pdf.CellFormat(16, 6, "Method", "1", 0, "C", true, 0, "")
	pdf.CellFormat(68, 6, "Endpoint Path", "1", 0, "L", true, 0, "")
	pdf.CellFormat(50, 6, "Title", "1", 0, "L", true, 0, "")
	pdf.CellFormat(46, 6, "Auth / Scope", "1", 1, "L", true, 0, "")

	pdf.SetFont("Courier", "", 7.4)
	for _, ep := range catalog {
		if pdf.GetY() > 268 {
			pdf.AddPage()
			pdf.SetFont("Helvetica", "B", 8)
			pdf.SetFillColor(226, 232, 240)
			pdf.CellFormat(16, 6, "Method", "1", 0, "C", true, 0, "")
			pdf.CellFormat(68, 6, "Endpoint Path", "1", 0, "L", true, 0, "")
			pdf.CellFormat(50, 6, "Title", "1", 0, "L", true, 0, "")
			pdf.CellFormat(46, 6, "Auth / Scope", "1", 1, "L", true, 0, "")
			pdf.SetFont("Courier", "", 7.4)
		}
		authShort := ep.Scope
		if authShort == "" {
			authShort = ep.Auth
		}
		if len(authShort) > 26 {
			authShort = authShort[:26]
		}
		titleShort := ep.Title
		if len(titleShort) > 30 {
			titleShort = titleShort[:29] + "."
		}
		pdf.CellFormat(16, 5.2, ep.Method, "1", 0, "C", false, 0, "")
		pdf.CellFormat(68, 5.2, pdfSafe(ep.Path), "1", 0, "L", false, 0, "")
		pdf.SetFont("Helvetica", "", 7.6)
		pdf.CellFormat(50, 5.2, pdfSafe(titleShort), "1", 0, "L", false, 0, "")
		pdf.SetFont("Courier", "", 7.2)
		pdf.CellFormat(46, 5.2, pdfSafe(authShort), "1", 1, "L", false, 0, "")
	}

	// Detailed Specification for EVERY Endpoint
	lastCat := ""
	for _, ep := range catalog {
		if ep.Category != lastCat {
			lastCat = ep.Category
			sectionHeading("Category: " + lastCat)
		}
		if pdf.GetY() > 235 {
			pdf.AddPage()
		}

		// Method badge color
		switch ep.Method {
		case "GET":
			pdf.SetFillColor(2, 132, 199)
		case "POST":
			pdf.SetFillColor(5, 150, 105)
		case "PATCH", "PUT":
			pdf.SetFillColor(217, 119, 6)
		case "DELETE":
			pdf.SetFillColor(220, 38, 38)
		default:
			pdf.SetFillColor(71, 85, 105)
		}
		pdf.SetTextColor(255, 255, 255)
		pdf.SetFont("Courier", "B", 8.5)
		pdf.CellFormat(18, 6.2, ep.Method, "", 0, "C", true, 0, "")

		pdf.SetFillColor(241, 245, 249)
		pdf.SetTextColor(15, 23, 42)
		pdf.SetFont("Courier", "B", 9)
		pdf.CellFormat(96, 6.2, "  "+pdfSafe(ep.Path), "", 0, "L", true, 0, "")
		pdf.SetFont("Helvetica", "B", 8.5)
		pdf.SetTextColor(14, 116, 144)
		pdf.CellFormat(66, 6.2, pdfSafe(ep.Title)+"  ", "", 1, "R", true, 0, "")

		pdf.SetFont("Helvetica", "I", 8)
		pdf.SetTextColor(100, 116, 139)
		pdf.CellFormat(180, 5, pdfSafe("Auth: "+ep.Auth), "", 1, "L", false, 0, "")

		pdf.SetFont("Helvetica", "", 8.6)
		pdf.SetTextColor(30, 41, 59)
		pdf.MultiCell(180, 4.4, pdfSafe(ep.Summary), "", "L", false)
		pdf.Ln(1)

		if len(ep.Params) > 0 {
			pdf.SetFont("Helvetica", "B", 7.6)
			pdf.SetFillColor(226, 232, 240)
			pdf.CellFormat(34, 5, "Field", "1", 0, "L", true, 0, "")
			pdf.CellFormat(16, 5, "In", "1", 0, "C", true, 0, "")
			pdf.CellFormat(18, 5, "Type", "1", 0, "C", true, 0, "")
			pdf.CellFormat(12, 5, "Req", "1", 0, "C", true, 0, "")
			pdf.CellFormat(100, 5, "Description", "1", 1, "L", true, 0, "")
			for _, p := range ep.Params {
				if pdf.GetY() > 266 {
					pdf.AddPage()
				}
				desc := p.Description
				if p.DefaultVal != "" {
					desc += " (Default: " + p.DefaultVal + ")"
				}
				reqStr := "No"
				if p.Required {
					reqStr = "Yes"
				}
				y0 := pdf.GetY()
				pdf.SetFont("Helvetica", "", 7.6)
				pdf.SetXY(15+80, y0)
				pdf.MultiCell(100, 4.2, pdfSafe(desc), "1", "L", false)
				h := pdf.GetY() - y0
				if h < 5 {
					h = 5
				}
				pdf.SetXY(15, y0)
				pdf.SetFont("Courier", "", 7.5)
				pdf.CellFormat(34, h, pdfSafe(p.Name), "1", 0, "L", false, 0, "")
				pdf.SetFont("Helvetica", "", 7.4)
				pdf.CellFormat(16, h, p.In, "1", 0, "C", false, 0, "")
				pdf.CellFormat(18, h, p.Type, "1", 0, "C", false, 0, "")
				pdf.CellFormat(12, h, reqStr, "1", 0, "C", false, 0, "")
				pdf.SetY(y0 + h)
			}
			pdf.Ln(1.5)
		}

		if ep.RequestExample != "" {
			codeBlock("Request Body Example:", ep.RequestExample)
		}
		if ep.ResponseExample != "" {
			codeBlock(fmt.Sprintf("Response Example (HTTP %d):", ep.ResponseStatus), ep.ResponseExample)
		}
		pdf.Ln(2)
	}

	// ==================== SECTION 5 & 6: WEBHOOKS & ERRORS ====================
	sectionHeading("5. Webhook Events & HMAC-SHA256 Verification")
	pdf.SetFont("Helvetica", "", 9)
	pdf.MultiCell(180, 4.6, pdfSafe("TSL Telephony signs every webhook delivery with headers X-TSL-Telephony-Event, X-TSL-Telephony-Timestamp, and X-TSL-Telephony-Signature. Supported events: sms.sent, sms.delivered, sms.failed, sms.received, opt_out.detected."), "", "L", false)
	pdf.Ln(1.5)
	codeBlock("HMAC-SHA256 Verification (Python)", `import hmac, hashlib
def verify_tsl_webhook(secret: str, timestamp: str, raw_body: bytes, sig_header: str) -> bool:
    expected = "sha256=" + hmac.new(secret.encode(), f"{timestamp}.".encode() + raw_body, hashlib.sha256).hexdigest()
    return hmac.compare_digest(expected, sig_header)`)

	sectionHeading("6. HTTP Status & Error Codes")
	errs := [][]string{
		{"200 OK", "Request succeeded cleanly."},
		{"201 Created", "New resource (pool, token, API key, webhook, gateway) created."},
		{"202 Accepted", "SMS, OTP, reply, or bulk campaign accepted and dispatched to online gateway fleet."},
		{"400 Bad Request", "Missing or malformed JSON payload / phone number / parameter."},
		{"401 Unauthorized", "Missing, expired, invalid, or revoked API key, JWT, OTP code, or HMAC signature."},
		{"403 Forbidden", "Insufficient RBAC role, missing API key scope, or client IP outside IP allowlist."},
		{"404 Not Found", "Message, conversation, campaign, or gateway ID does not exist."},
		{"429 Too Many Requests", "Rate limit (RPM), hourly cap, daily cap, or monthly quota exceeded."},
		{"503 Service Unavailable", "No online eligible phone/SIM in target pool (check phones or SIM limits) or SMTP unconfigured."},
	}
	for _, er := range errs {
		if pdf.GetY() > 268 {
			pdf.AddPage()
		}
		pdf.SetFont("Courier", "B", 8.2)
		pdf.CellFormat(46, 5.2, er[0], "1", 0, "L", false, 0, "")
		pdf.SetFont("Helvetica", "", 8.2)
		pdf.CellFormat(134, 5.2, pdfSafe(er[1]), "1", 1, "L", false, 0, "")
	}

	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		writeError(w, http.StatusInternalServerError, "PDF generation failed: "+err.Error())
		return
	}

	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="TSL-Telephony-Official-API-Documentation-v%s.pdf"`, config.AppVersion))
	w.Header().Set("Content-Length", fmt.Sprintf("%d", buf.Len()))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(buf.Bytes())
}
