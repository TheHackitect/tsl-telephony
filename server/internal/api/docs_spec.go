package api

// DocParam describes a query, path, or JSON body field for an endpoint.
type DocParam struct {
	Name        string `json:"name"`
	In          string `json:"in"` // path | query | body
	Type        string `json:"type"`
	Required    bool   `json:"required"`
	DefaultVal  string `json:"default,omitempty"`
	Description string `json:"description"`
}

// DocEndpoint is the canonical documentation entry for every TSL Telephony API endpoint.
type DocEndpoint struct {
	ID              string     `json:"id"`
	Category        string     `json:"category"`
	Method          string     `json:"method"`
	Path            string     `json:"path"`
	Title           string     `json:"title"`
	Auth            string     `json:"auth"` // Public | API Key (<scope>) or Admin JWT | Admin JWT (<role>+) | Gateway HMAC
	Scope           string     `json:"scope,omitempty"`
	Summary         string     `json:"summary"`
	Params          []DocParam `json:"params,omitempty"`
	RequestExample  string     `json:"request_example,omitempty"`
	ResponseStatus  int        `json:"response_status"`
	ResponseExample string     `json:"response_example"`
}

// BuildAPICatalog returns the complete authoritative catalog of all TSL Telephony REST & WebSocket endpoints.
func BuildAPICatalog() []DocEndpoint {
	return []DocEndpoint{
		// 1. Core Messaging & Smart Routing
		{
			ID: "sms_send", Category: "Core Messaging & Smart Routing",
			Method: "POST", Path: "/api/v1/sms/send", Title: "Send Smart SMS",
			Auth: "API Key (sms:send) or Admin JWT", Scope: "sms:send",
			Summary: "Routes a single SMS through an online phone & SIM in the selected pool using intelligent routing, anti-spam caps, automatic failover, optional instant OTP deletion, and optional two-way conversation tracking.",
			Params: []DocParam{
				{Name: "to", In: "body", Type: "string", Required: true, Description: "Recipient phone number in E.164 format (e.g. +2348031234567)."},
				{Name: "message", In: "body", Type: "string", Required: true, Description: "SMS message text (multipart messages >160 chars are split automatically)."},
				{Name: "mode", In: "body", Type: "string", DefaultVal: "transactional", Description: "Message classification: otp | transactional | marketing | conversation. Marketing respects STOP opt-outs."},
				{Name: "pool", In: "body", Type: "string", DefaultVal: "default", Description: "Target phone pool slug or ID (e.g. default, otp, marketing)."},
				{Name: "strategy", In: "body", Type: "string", DefaultVal: "random", Description: "Routing strategy: random | round_robin | least_used | carrier_match | sticky_conversation | pinned."},
				{Name: "gateway_id", In: "body", Type: "string", Description: "Specific Android gateway ID (used with strategy=pinned)."},
				{Name: "sim_slot", In: "body", Type: "integer", DefaultVal: "0", Description: "0 = auto-select eligible SIM, 1 = force SIM 1, 2 = force SIM 2."},
				{Name: "delete_after_send", In: "body", Type: "boolean", DefaultVal: "true (otp) / false", Description: "If true, gateway phone immediately deletes the sent SMS from content://sms after carrier send confirmation."},
				{Name: "track_conversation", In: "body", Type: "boolean", DefaultVal: "true (marketing/conversation)", Description: "If true, creates/updates a two-way conversation thread pinned to the routed phone & SIM."},
				{Name: "contact_name", In: "body", Type: "string", Description: "Optional contact display name stored on the tracked conversation."},
				{Name: "webhook_url", In: "body", Type: "string", Description: "Optional per-message delivery receipt webhook callback URL."},
				{Name: "metadata", In: "body", Type: "object", Description: "Arbitrary key-value metadata stored with the message record."},
			},
			RequestExample: `{
  "to": "+2348031234567",
  "message": "Your TSL order #4821 has shipped!",
  "mode": "transactional",
  "pool": "default",
  "strategy": "carrier_match",
  "sim_slot": 0,
  "delete_after_send": false,
  "track_conversation": true,
  "webhook_url": "https://yourapp.com/webhooks/tsl-sms"
}`,
			ResponseStatus: 202,
			ResponseExample: `{
  "ok": true,
  "routed_gateway_id": "gw_01J9...",
  "routed_gateway": "Office Samsung S22",
  "routed_sim_slot": 1,
  "routed_carrier": "MTN NG",
  "delete_after_send": false,
  "message": { "id": "msg_9f3a...", "status": "dispatched", "to_number": "+2348031234567" }
}`,
		},
		{
			ID: "messages_list", Category: "Core Messaging & Smart Routing",
			Method: "GET", Path: "/api/v1/messages", Title: "List SMS Messages",
			Auth: "API Key (conversations:read) or Admin JWT", Scope: "conversations:read",
			Summary: "Lists recent outbound and inbound SMS messages with routing metadata, delivery status, and device OTP deletion confirmation.",
			Params: []DocParam{
				{Name: "mode", In: "query", Type: "string", Description: "Optional filter: otp | transactional | marketing | conversation."},
				{Name: "limit", In: "query", Type: "integer", DefaultVal: "100", Description: "Max rows to return (1-500)."},
			},
			ResponseStatus:  200,
			ResponseExample: `{ "messages": [{ "id": "msg_9f3a...", "direction": "outbound", "mode": "otp", "status": "sent", "deleted_from_device": true, "delete_note": "Purged via Default SMS App role" }] }`,
		},
		{
			ID: "message_get", Category: "Core Messaging & Smart Routing",
			Method: "GET", Path: "/api/v1/messages/{id}", Title: "Get SMS Delivery & Purge Status",
			Auth: "API Key (conversations:read) or Admin JWT", Scope: "conversations:read",
			Summary: "Fetches full audit & delivery state of a single SMS message including routed gateway, SIM slot, carrier, delivery timestamps, and deleted_from_device status.",
			Params: []DocParam{
				{Name: "id", In: "path", Type: "string", Required: true, Description: "Unique message UUID returned from /sms/send or /otp/send."},
			},
			ResponseStatus:  200,
			ResponseExample: `{ "message": { "id": "msg_9f3a...", "status": "delivered", "routed_sim_slot": 1, "deleted_from_device": true, "delete_note": "Purged via persistent root shell", "sent_at": "2026-12-27T12:00:01Z", "delivered_at": "2026-12-27T12:00:04Z" } }`,
		},

		// 2. Managed OTP & Auto-Deletion
		{
			ID: "otp_send", Category: "Managed OTP & Auto-Deletion",
			Method: "POST", Path: "/api/v1/otp/send", Title: "Send Managed OTP (Auto-Delete)",
			Auth: "API Key (otp:manage) or Admin JWT", Scope: "otp:manage",
			Summary: "Cryptographically generates a numeric OTP, stores its SHA-256 hash as an expiring challenge, dispatches it over an online phone/SIM, and defaults delete_after_send=true so the code is purged from the sending phone immediately.",
			Params: []DocParam{
				{Name: "to", In: "body", Type: "string", Required: true, Description: "Recipient phone number (E.164)."},
				{Name: "app_name", In: "body", Type: "string", DefaultVal: "TSL", Description: "Application name injected into {{app}}."},
				{Name: "length", In: "body", Type: "integer", DefaultVal: "6", Description: "OTP digit length (4 to 8)."},
				{Name: "ttl_minutes", In: "body", Type: "integer", DefaultVal: "10", Description: "Expiration window in minutes (1 to 60)."},
				{Name: "max_attempts", In: "body", Type: "integer", DefaultVal: "5", Description: "Maximum failed verification attempts before challenge invalidation."},
				{Name: "template", In: "body", Type: "string", Description: "Custom template supporting {{app}}, {{code}}, and {{ttl}}."},
				{Name: "pool", In: "body", Type: "string", DefaultVal: "default", Description: "Pool slug or ID (e.g. otp)."},
				{Name: "strategy", In: "body", Type: "string", DefaultVal: "random", Description: "Routing strategy across pool phones/SIMs."},
				{Name: "sim_slot", In: "body", Type: "integer", DefaultVal: "0", Description: "0=Auto, 1=SIM 1, 2=SIM 2."},
				{Name: "delete_after_send", In: "body", Type: "boolean", DefaultVal: "true", Description: "Immediately purge sent OTP SMS from the Android gateway inbox."},
				{Name: "webhook_url", In: "body", Type: "string", Description: "Optional delivery/deletion status webhook."},
			},
			RequestExample: `{
  "to": "+2348031234567",
  "app_name": "TSL Pay",
  "length": 6,
  "ttl_minutes": 10,
  "pool": "otp",
  "strategy": "carrier_match",
  "delete_after_send": true
}`,
			ResponseStatus: 202,
			ResponseExample: `{
  "ok": true,
  "challenge_id": "chal_7b21...",
  "message_id": "msg_19e4...",
  "expires_at": "2026-12-27T12:15:00Z",
  "routed_gateway": "OTP Phone 1",
  "routed_sim_slot": 1,
  "delete_after_send": true
}`,
		},
		{
			ID: "otp_verify", Category: "Managed OTP & Auto-Deletion",
			Method: "POST", Path: "/api/v1/otp/verify", Title: "Verify Managed OTP",
			Auth: "API Key (otp:manage) or Admin JWT", Scope: "otp:manage",
			Summary: "Verifies a user-submitted OTP code against an active challenge with constant-time hash comparison, single-use enforcement, and attempt-limit protection.",
			Params: []DocParam{
				{Name: "code", In: "body", Type: "string", Required: true, Description: "The OTP code submitted by the end user."},
				{Name: "challenge_id", In: "body", Type: "string", Description: "Challenge UUID from /otp/send (recommended)."},
				{Name: "to", In: "body", Type: "string", Description: "Recipient phone number (used if challenge_id is omitted to verify latest active challenge)."},
			},
			RequestExample:  `{ "challenge_id": "chal_7b21...", "to": "+2348031234567", "code": "492817" }`,
			ResponseStatus:  200,
			ResponseExample: `{ "ok": true, "verified": true, "challenge_id": "chal_7b21...", "phone_number": "+2348031234567", "verified_at": "2026-12-27T12:06:12Z" }`,
		},

		// 3. Smart Anti-Spam Bulk Campaigns
		{
			ID: "sms_bulk", Category: "Smart Anti-Spam Bulk Campaigns",
			Method: "POST", Path: "/api/v1/sms/bulk", Title: "Launch Anti-Spam Bulk Campaign",
			Auth: "API Key (bulk:send) or Admin JWT", Scope: "bulk:send",
			Summary: "Launches a paced bulk SMS campaign across multiple phones and SIMs with {{name}}/custom variable personalization, randomized human-like jitter delays, automatic duplicate removal, STOP opt-out skipping, and optional two-way reply tracking.",
			Params: []DocParam{
				{Name: "name", In: "body", Type: "string", Description: "Human-friendly campaign title."},
				{Name: "pool", In: "body", Type: "string", DefaultVal: "default", Description: "Pool slug or ID (e.g. marketing)."},
				{Name: "mode", In: "body", Type: "string", DefaultVal: "marketing", Description: "marketing | transactional | conversation."},
				{Name: "strategy", In: "body", Type: "string", DefaultVal: "random", Description: "random | round_robin | least_used | carrier_match."},
				{Name: "template", In: "body", Type: "string", Required: true, Description: "SMS body template supporting {{name}}, {{to}}, and custom recipient vars."},
				{Name: "recipients", In: "body", Type: "array", Required: true, Description: "Array of objects: [{ \"to\": \"+234...\", \"name\": \"Ada\", \"vars\": {\"promo\": \"TSL20\"} }]."},
				{Name: "jitter_min_ms", In: "body", Type: "integer", DefaultVal: "pool default", Description: "Minimum random pause (ms) between consecutive sends."},
				{Name: "jitter_max_ms", In: "body", Type: "integer", DefaultVal: "pool default", Description: "Maximum random pause (ms) between consecutive sends."},
				{Name: "track_conversation", In: "body", Type: "boolean", DefaultVal: "true", Description: "Automatically track follow-up replies from recipients."},
				{Name: "delete_after_send", In: "body", Type: "boolean", DefaultVal: "false", Description: "Optionally purge bulk SMS from sending phones."},
				{Name: "webhook_url", In: "body", Type: "string", Description: "Optional webhook for campaign delivery events."},
			},
			RequestExample: `{
  "name": "VIP Weekend Follow-Up",
  "pool": "marketing",
  "mode": "marketing",
  "strategy": "least_used",
  "template": "Hi {{name}}, use code {{promo}} for 20% off today! Reply STOP to opt out.",
  "jitter_min_ms": 2500,
  "jitter_max_ms": 7000,
  "track_conversation": true,
  "recipients": [
    { "to": "+2348031234567", "name": "Adaeze", "vars": { "promo": "TSL20" } },
    { "to": "+2348099876543", "name": "Chinedu", "vars": { "promo": "TSL20" } }
  ]
}`,
			ResponseStatus:  202,
			ResponseExample: `{ "ok": true, "campaign": { "id": "camp_5d2a...", "status": "running", "total_count": 2, "opted_out_skipped": 0 } }`,
		},
		{
			ID: "campaigns_list", Category: "Smart Anti-Spam Bulk Campaigns",
			Method: "GET", Path: "/api/v1/campaigns", Title: "List Campaigns",
			Auth: "API Key (bulk:send) or Admin JWT", Scope: "bulk:send",
			Summary:         "Returns all running, paused, completed, and cancelled bulk campaigns with live delivery, reply, failure, and opt-out metrics.",
			ResponseStatus:  200,
			ResponseExample: `{ "campaigns": [{ "id": "camp_5d2a...", "name": "VIP Weekend", "status": "completed", "total_count": 2, "sent_count": 2, "delivered_count": 2, "replied_count": 1 }] }`,
		},
		{
			ID: "campaign_get", Category: "Smart Anti-Spam Bulk Campaigns",
			Method: "GET", Path: "/api/v1/campaigns/{id}", Title: "Get Campaign Details",
			Auth: "API Key (bulk:send) or Admin JWT", Scope: "bulk:send",
			Summary: "Fetches real-time progress counters for a specific bulk campaign.",
			Params: []DocParam{
				{Name: "id", In: "path", Type: "string", Required: true, Description: "Campaign UUID."},
			},
			ResponseStatus:  200,
			ResponseExample: `{ "campaign": { "id": "camp_5d2a...", "status": "running", "total_count": 500, "sent_count": 140, "opted_out_skipped": 4 } }`,
		},
		{
			ID: "campaign_status", Category: "Smart Anti-Spam Bulk Campaigns",
			Method: "POST", Path: "/api/v1/campaigns/{id}/status", Title: "Pause / Resume / Cancel Campaign",
			Auth: "Admin JWT (developer+)",
			Summary: "Dynamically pauses, resumes, or cancels an active bulk campaign worker between dispatches.",
			Params: []DocParam{
				{Name: "id", In: "path", Type: "string", Required: true, Description: "Campaign UUID."},
				{Name: "status", In: "body", Type: "string", Required: true, Description: "One of: running | paused | cancelled."},
			},
			RequestExample:  `{ "status": "paused" }`,
			ResponseStatus:  200,
			ResponseExample: `{ "campaign": { "id": "camp_5d2a...", "status": "paused" } }`,
		},

		// 4. Two-Way Conversations & Opt-Out Guard
		{
			ID: "conversations_list", Category: "Two-Way Conversations & Opt-Out Guard",
			Method: "GET", Path: "/api/v1/conversations", Title: "List Tracked Conversations",
			Auth: "API Key (conversations:read) or Admin JWT", Scope: "conversations:read",
			Summary: "Lists two-way SMS threads with unread counts, last message previews, and sticky gateway/SIM bindings.",
			Params: []DocParam{
				{Name: "status", In: "query", Type: "string", DefaultVal: "all", Description: "Filter: all | open | awaiting_reply | resolved | opted_out."},
				{Name: "limit", In: "query", Type: "integer", DefaultVal: "100", Description: "Maximum conversations to return."},
			},
			ResponseStatus:  200,
			ResponseExample: `{ "conversations": [{ "id": "conv_8c11...", "phone_number": "+2348031234567", "status": "open", "unread_count": 1, "sticky_sim_slot": 1, "last_message_preview": "YES please tell me more" }] }`,
		},
		{
			ID: "conversation_messages", Category: "Two-Way Conversations & Opt-Out Guard",
			Method: "GET", Path: "/api/v1/conversations/{id}/messages", Title: "Get Conversation History",
			Auth: "API Key (conversations:read) or Admin JWT", Scope: "conversations:read",
			Summary: "Retrieves the full bidirectional outbound + inbound SMS timeline for a conversation and marks unread replies as read.",
			Params: []DocParam{
				{Name: "id", In: "path", Type: "string", Required: true, Description: "Conversation UUID."},
			},
			ResponseStatus:  200,
			ResponseExample: `{ "conversation": { "id": "conv_8c11..." }, "messages": [{ "direction": "outbound", "body": "Hi Adaeze..." }, { "direction": "inbound", "body": "Interested!" }] }`,
		},
		{
			ID: "conversation_reply", Category: "Two-Way Conversations & Opt-Out Guard",
			Method: "POST", Path: "/api/v1/conversations/{id}/reply", Title: "Reply to Conversation (Sticky SIM)",
			Auth: "API Key (conversations:reply) or Admin JWT", Scope: "conversations:reply",
			Summary: "Sends a follow-up reply automatically pinned to the exact same Android gateway phone & SIM slot that previously interacted with this recipient (falling back safely if that phone is offline).",
			Params: []DocParam{
				{Name: "id", In: "path", Type: "string", Required: true, Description: "Conversation UUID."},
				{Name: "message", In: "body", Type: "string", Required: true, Description: "Reply SMS text."},
			},
			RequestExample:  `{ "message": "Great! Your 20% link is https://tslweb.site/vip" }`,
			ResponseStatus:  202,
			ResponseExample: `{ "ok": true, "message": { "id": "msg_82c1...", "status": "dispatched", "sim_slot": 1 } }`,
		},
		{
			ID: "conversation_update", Category: "Two-Way Conversations & Opt-Out Guard",
			Method: "PATCH", Path: "/api/v1/conversations/{id}", Title: "Update Conversation Status",
			Auth: "API Key (conversations:reply) or Admin JWT", Scope: "conversations:reply",
			Summary: "Marks a conversation as open, awaiting_reply, resolved, or opted_out and/or resets unread_count.",
			Params: []DocParam{
				{Name: "id", In: "path", Type: "string", Required: true, Description: "Conversation UUID."},
				{Name: "status", In: "body", Type: "string", Description: "open | awaiting_reply | resolved | opted_out."},
				{Name: "mark_read", In: "body", Type: "boolean", Description: "Set true to reset unread_count to 0."},
			},
			RequestExample:  `{ "status": "resolved", "mark_read": true }`,
			ResponseStatus:  200,
			ResponseExample: `{ "ok": true }`,
		},
		{
			ID: "suppression_list", Category: "Two-Way Conversations & Opt-Out Guard",
			Method: "GET", Path: "/api/v1/suppression", Title: "List STOP / DND Opt-Outs",
			Auth: "API Key (conversations:read) or Admin JWT", Scope: "conversations:read",
			Summary:         "Lists all phone numbers suppressed from marketing bulk campaigns (auto-populated when recipients reply STOP, UNSUBSCRIBE, CANCEL, QUIT, or OPTOUT).",
			ResponseStatus:  200,
			ResponseExample: `{ "suppressions": [{ "phone_number": "+2348099876543", "reason": "recipient_replied_stop", "source": "inbound_sms" }] }`,
		},
		{
			ID: "suppression_add", Category: "Two-Way Conversations & Opt-Out Guard",
			Method: "POST", Path: "/api/v1/suppression", Title: "Add Number to Suppression List",
			Auth: "Admin JWT (developer+)",
			Summary: "Manually adds a phone number to the DND opt-out suppression list.",
			Params: []DocParam{
				{Name: "phone_number", In: "body", Type: "string", Required: true, Description: "Phone number to suppress."},
				{Name: "reason", In: "body", Type: "string", DefaultVal: "manual_dnd", Description: "Audit reason."},
			},
			RequestExample:  `{ "phone_number": "+2348099876543", "reason": "customer_requested_dnd" }`,
			ResponseStatus:  201,
			ResponseExample: `{ "ok": true }`,
		},
		{
			ID: "suppression_remove", Category: "Two-Way Conversations & Opt-Out Guard",
			Method: "DELETE", Path: "/api/v1/suppression/{phone}", Title: "Remove Number from Suppression List",
			Auth: "Admin JWT (developer+)",
			Summary: "Removes a phone number from the suppression list after re-consent.",
			Params: []DocParam{
				{Name: "phone", In: "path", Type: "string", Required: true, Description: "URL-encoded E.164 phone number."},
			},
			ResponseStatus:  200,
			ResponseExample: `{ "ok": true }`,
		},

		// 5. Pools, Phone Gateways & Dual-SIM Fleet
		{
			ID: "pools_list", Category: "Pools, Phone Gateways & Dual-SIM Fleet",
			Method: "GET", Path: "/api/v1/pools", Title: "List Gateway Pools",
			Auth: "API Key (devices:read) or Admin JWT", Scope: "devices:read",
			Summary:         "Lists all logical phone gateway pools with default routing strategies, jitter windows, SIM safety limits, and online phone counts.",
			ResponseStatus:  200,
			ResponseExample: `{ "pools": [{ "id": "pool_1", "slug": "otp", "name": "OTP Express Pool", "default_strategy": "random", "active_gateways": 3, "total_gateways": 3 }] }`,
		},
		{
			ID: "pools_create", Category: "Pools, Phone Gateways & Dual-SIM Fleet",
			Method: "POST", Path: "/api/v1/pools", Title: "Create Gateway Pool",
			Auth: "Admin JWT (admin+)",
			Summary: "Creates a new logical pool for grouping Android gateway phones by region, purpose (OTP vs marketing), or client tenant.",
			Params: []DocParam{
				{Name: "name", In: "body", Type: "string", Required: true, Description: "Display name."},
				{Name: "slug", In: "body", Type: "string", Description: "URL-safe identifier used in API requests."},
				{Name: "default_strategy", In: "body", Type: "string", DefaultVal: "random", Description: "Default pool routing strategy."},
				{Name: "default_jitter_min_ms", In: "body", Type: "integer", DefaultVal: "1500", Description: "Default min jitter delay."},
				{Name: "default_jitter_max_ms", In: "body", Type: "integer", DefaultVal: "4500", Description: "Default max jitter delay."},
				{Name: "default_hourly_sim_cap", In: "body", Type: "integer", DefaultVal: "40", Description: "Default per-SIM hourly safety cap."},
				{Name: "default_daily_sim_cap", In: "body", Type: "integer", DefaultVal: "250", Description: "Default per-SIM daily safety cap."},
			},
			RequestExample:  `{ "name": "Lagos OTP Express", "slug": "lagos-otp", "default_strategy": "carrier_match", "default_hourly_sim_cap": 60, "default_daily_sim_cap": 400 }`,
			ResponseStatus:  201,
			ResponseExample: `{ "pool": { "id": "pool_9a...", "slug": "lagos-otp" } }`,
		},
		{
			ID: "pools_delete", Category: "Pools, Phone Gateways & Dual-SIM Fleet",
			Method: "DELETE", Path: "/api/v1/pools/{id}", Title: "Delete Pool",
			Auth: "Admin JWT (admin+)",
			Summary: "Deletes a custom pool (default pool cannot be deleted).",
			Params: []DocParam{
				{Name: "id", In: "path", Type: "string", Required: true, Description: "Pool ID."},
			},
			ResponseStatus:  200,
			ResponseExample: `{ "ok": true }`,
		},
		{
			ID: "gateways_list", Category: "Pools, Phone Gateways & Dual-SIM Fleet",
			Method: "GET", Path: "/api/v1/gateways", Title: "List Enrolled Android Gateways & SIMs",
			Auth: "API Key (devices:read) or Admin JWT", Scope: "devices:read",
			Summary: "Returns enrolled Android gateway phones, real-time online status, battery, root/Default-SMS capabilities, and all active SIM 1 / SIM 2 cards with remaining hourly & daily quotas.",
			Params: []DocParam{
				{Name: "pool", In: "query", Type: "string", Description: "Optional pool slug or ID filter."},
			},
			ResponseStatus:  200,
			ResponseExample: `{ "gateways": [{ "id": "gw_1", "name": "Xiaomi Redmi", "online": true, "battery_pct": 92, "root_status": "rooted", "is_default_sms_app": true, "sims": [{ "slot_index": 1, "carrier_name": "MTN NG", "hourly_sent": 4, "hourly_limit": 40 }] }] }`,
		},
		{
			ID: "gateway_update", Category: "Pools, Phone Gateways & Dual-SIM Fleet",
			Method: "PATCH", Path: "/api/v1/gateways/{id}", Title: "Update Gateway Pool / Pause Routing",
			Auth: "Admin JWT (admin+)",
			Summary: "Renames a gateway phone, reassigns its pool, or toggles active routing on/off.",
			Params: []DocParam{
				{Name: "id", In: "path", Type: "string", Required: true, Description: "Gateway UUID."},
				{Name: "name", In: "body", Type: "string", Description: "New display name."},
				{Name: "pool_id", In: "body", Type: "string", Description: "Destination pool ID."},
				{Name: "active", In: "body", Type: "boolean", Description: "Enable or pause routing through this phone."},
			},
			RequestExample:  `{ "active": true, "pool_id": "pool_otp" }`,
			ResponseStatus:  200,
			ResponseExample: `{ "gateway": { "id": "gw_1", "active": true } }`,
		},
		{
			ID: "gateway_delete", Category: "Pools, Phone Gateways & Dual-SIM Fleet",
			Method: "DELETE", Path: "/api/v1/gateways/{id}", Title: "Disconnect & Remove Gateway",
			Auth: "Admin JWT (admin+)",
			Summary:         "Immediately terminates the gateway WebSocket and removes the phone from the fleet.",
			Params:          []DocParam{{Name: "id", In: "path", Type: "string", Required: true, Description: "Gateway UUID."}},
			ResponseStatus:  200,
			ResponseExample: `{ "ok": true }`,
		},
		{
			ID: "sim_update", Category: "Pools, Phone Gateways & Dual-SIM Fleet",
			Method: "PATCH", Path: "/api/v1/sims/{id}", Title: "Configure SIM Safety Limits & Enable",
			Auth: "Admin JWT (admin+)",
			Summary: "Updates an individual SIM card's enabled state, phone number label, and per-SIM hourly & daily anti-spam dispatch limits.",
			Params: []DocParam{
				{Name: "id", In: "path", Type: "string", Required: true, Description: "SIM ID (e.g. <gateway_id>:sim1)."},
				{Name: "enabled", In: "body", Type: "boolean", Required: true, Description: "Include or exclude this SIM from routing."},
				{Name: "hourly_limit", In: "body", Type: "integer", Description: "Max SMS per rolling 60 minutes."},
				{Name: "daily_limit", In: "body", Type: "integer", Description: "Max SMS per rolling 24 hours."},
				{Name: "phone_number", In: "body", Type: "string", Description: "Optional MSISDN number label."},
			},
			RequestExample:  `{ "enabled": true, "hourly_limit": 50, "daily_limit": 300, "phone_number": "+2348030001111" }`,
			ResponseStatus:  200,
			ResponseExample: `{ "ok": true }`,
		},
		{
			ID: "gw_tokens_list", Category: "Pools, Phone Gateways & Dual-SIM Fleet",
			Method: "GET", Path: "/api/v1/gateway-tokens", Title: "List Phone Enrollment Codes",
			Auth: "Admin JWT (admin+)",
			Summary:         "Lists all TEL-XXXX-XXXX-XXXX enrollment tokens, remaining uses, and expiration dates.",
			ResponseStatus:  200,
			ResponseExample: `{ "tokens": [{ "token": "TEL-A4K9-M2P7-X8Q2", "pool_id": "pool_1", "uses": 1, "max_uses": 5 }] }`,
		},
		{
			ID: "gw_tokens_create", Category: "Pools, Phone Gateways & Dual-SIM Fleet",
			Method: "POST", Path: "/api/v1/gateway-tokens", Title: "Generate Phone Enrollment Code",
			Auth: "Admin JWT (admin+)",
			Summary: "Issues a time-limited, use-capped TEL-XXXX-XXXX-XXXX code used inside the TSL Telephony Android Gateway app.",
			Params: []DocParam{
				{Name: "label", In: "body", Type: "string", Description: "Descriptive label."},
				{Name: "pool_id", In: "body", Type: "string", Description: "Pool ID to assign enrolled phones to."},
				{Name: "max_uses", In: "body", Type: "integer", DefaultVal: "5", Description: "Maximum phones allowed to enroll with this code."},
				{Name: "ttl_hours", In: "body", Type: "integer", DefaultVal: "48", Description: "Token validity hours (max 720)."},
			},
			RequestExample:  `{ "label": "Office Phones Batch 1", "max_uses": 5, "ttl_hours": 72 }`,
			ResponseStatus:  201,
			ResponseExample: `{ "token": { "token": "TEL-A4K9-M2P7-X8Q2", "expires_at": "2026-12-30T12:00:00Z" } }`,
		},
		{
			ID: "gw_tokens_revoke", Category: "Pools, Phone Gateways & Dual-SIM Fleet",
			Method: "DELETE", Path: "/api/v1/gateway-tokens/{token}", Title: "Revoke Enrollment Code",
			Auth: "Admin JWT (admin+)",
			Summary:         "Revokes an unused or active enrollment token without disconnecting already-enrolled phones.",
			Params:          []DocParam{{Name: "token", In: "path", Type: "string", Required: true, Description: "TEL-... code."}},
			ResponseStatus:  200,
			ResponseExample: `{ "ok": true }`,
		},
		{
			ID: "gw_enroll", Category: "Pools, Phone Gateways & Dual-SIM Fleet",
			Method: "POST", Path: "/api/v1/gateway/enroll", Title: "Android Gateway Self-Enrollment",
			Auth: "Public (requires valid TEL-... enrollment_token)",
			Summary: "Called by the TSL Telephony Android Client to exchange a TEL-... enrollment token for a permanent unique gateway_id and 256-bit HMAC gateway_secret.",
			Params: []DocParam{
				{Name: "enrollment_token", In: "body", Type: "string", Required: true, Description: "Active TEL-XXXX-XXXX-XXXX token."},
				{Name: "name", In: "body", Type: "string", Description: "Device display name."},
				{Name: "sims", In: "body", Type: "array", Description: "Detected SIM 1 / SIM 2 metadata array."},
			},
			RequestExample:  `{ "enrollment_token": "TEL-A4K9-M2P7-X8Q2", "name": "Samsung A54", "root_status": "unrooted", "is_default_sms_app": true, "sims": [{ "slot_index": 1, "subscription_id": 2, "carrier_name": "MTN NG" }] }`,
			ResponseStatus:  201,
			ResponseExample: `{ "gateway_id": "gw_01J9...", "gateway_secret": "<64-hex-hmac-secret>", "pool_id": "pool_1" }`,
		},
		{
			ID: "gw_sync", Category: "Pools, Phone Gateways & Dual-SIM Fleet",
			Method: "POST", Path: "/api/v1/gateway/sync", Title: "HTTP Gateway Telemetry Sync",
			Auth: "Gateway HMAC (X-Gateway-ID, X-Gateway-Timestamp, X-Gateway-Nonce, X-Gateway-Signature)",
			Summary:         "Authenticated HTTP fallback allowing Android gateway phones to refresh battery, root/Default-SMS state, and SIM telemetry.",
			RequestExample:  `{ "battery_pct": 85, "charging": true, "network_type": "WIFI", "root_status": "rooted", "is_default_sms_app": true, "sims": [] }`,
			ResponseStatus:  200,
			ResponseExample: `{ "ok": true }`,
		},

		// 6. Developer API Keys & Signed Webhooks
		{
			ID: "apikeys_list", Category: "Developer API Keys & Signed Webhooks",
			Method: "GET", Path: "/api/v1/api-keys", Title: "List Developer API Keys",
			Auth: "Admin JWT (admin+)",
			Summary:         "Lists all issued developer API keys (prefix only; raw key hashes are stored one-way via SHA-256) with quotas and usage stats.",
			ResponseStatus:  200,
			ResponseExample: `{ "api_keys": [{ "id": "key_1", "name": "Checkout OTP", "key_prefix": "tsl_tel_live_9a2c4f", "scopes": ["otp:manage"], "used_today": 12, "daily_limit": 5000 }] }`,
		},
		{
			ID: "apikeys_create", Category: "Developer API Keys & Signed Webhooks",
			Method: "POST", Path: "/api/v1/api-keys", Title: "Issue Scoped Developer API Key",
			Auth: "Admin JWT (admin+)",
			Summary: "Issues a new scoped tsl_tel_live_... developer token with per-minute, hourly, daily, and monthly quotas, optional pool pinning, IP allowlist, and expiration.",
			Params: []DocParam{
				{Name: "name", In: "body", Type: "string", Required: true, Description: "Application or service name."},
				{Name: "scopes", In: "body", Type: "array", Description: "Subset of: sms:send, otp:manage, bulk:send, conversations:read, conversations:reply, devices:read, *."},
				{Name: "pool_id", In: "body", Type: "string", Description: "Optional pool restriction."},
				{Name: "rate_limit_rpm", In: "body", Type: "integer", DefaultVal: "60", Description: "Requests per minute limit."},
				{Name: "hourly_limit", In: "body", Type: "integer", DefaultVal: "500", Description: "Rolling 1-hour SMS cap."},
				{Name: "daily_limit", In: "body", Type: "integer", DefaultVal: "5000", Description: "Rolling 24-hour SMS cap."},
				{Name: "monthly_quota", In: "body", Type: "integer", DefaultVal: "50000", Description: "Monthly SMS quota."},
				{Name: "ip_allowlist", In: "body", Type: "string", Description: "Comma-separated allowed client IPs (blank = allow all)."},
				{Name: "expires_days", In: "body", Type: "integer", Description: "Optional key lifetime in days."},
			},
			RequestExample:  `{ "name": "Fintech OTP Backend", "scopes": ["otp:manage", "sms:send"], "rate_limit_rpm": 120, "daily_limit": 10000 }`,
			ResponseStatus:  201,
			ResponseExample: `{ "raw_key": "tsl_tel_live_xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx", "api_key": { "id": "key_1" }, "notice": "Store raw_key now — never displayed again." }`,
		},
		{
			ID: "apikeys_revoke", Category: "Developer API Keys & Signed Webhooks",
			Method: "POST", Path: "/api/v1/api-keys/{id}/revoke", Title: "Revoke API Key",
			Auth: "Admin JWT (admin+)",
			Summary:         "Immediately deactivates an API key without deleting historical usage attribution.",
			Params:          []DocParam{{Name: "id", In: "path", Type: "string", Required: true, Description: "API Key ID."}},
			ResponseStatus:  200,
			ResponseExample: `{ "ok": true }`,
		},
		{
			ID: "apikeys_delete", Category: "Developer API Keys & Signed Webhooks",
			Method: "DELETE", Path: "/api/v1/api-keys/{id}", Title: "Delete API Key",
			Auth: "Admin JWT (super_admin)",
			Summary:         "Permanently deletes an API key record.",
			Params:          []DocParam{{Name: "id", In: "path", Type: "string", Required: true, Description: "API Key ID."}},
			ResponseStatus:  200,
			ResponseExample: `{ "ok": true }`,
		},
		{
			ID: "webhooks_list", Category: "Developer API Keys & Signed Webhooks",
			Method: "GET", Path: "/api/v1/webhooks", Title: "List Webhooks",
			Auth: "Admin JWT (admin+)",
			Summary:         "Lists all configured outbound webhook endpoints, subscribed events, and last HTTP delivery status.",
			ResponseStatus:  200,
			ResponseExample: `{ "webhooks": [{ "id": "wh_1", "name": "CRM Sync", "url": "https://app.example.com/tsl-hook", "events": ["*"], "last_status": "HTTP 200 @ 12:04:11Z" }] }`,
		},
		{
			ID: "webhooks_create", Category: "Developer API Keys & Signed Webhooks",
			Method: "POST", Path: "/api/v1/webhooks", Title: "Register Signed Webhook",
			Auth: "Admin JWT (admin+)",
			Summary: "Registers a webhook URL and returns a one-time HMAC-SHA256 signing secret (whsec_...) used to verify X-TSL-Telephony-Signature headers.",
			Params: []DocParam{
				{Name: "name", In: "body", Type: "string", Description: "Label."},
				{Name: "url", In: "body", Type: "string", Required: true, Description: "HTTPS destination endpoint."},
				{Name: "events", In: "body", Type: "array", DefaultVal: `["*"]`, Description: "Events: sms.sent, sms.delivered, sms.failed, sms.received, opt_out.detected, or *."},
			},
			RequestExample:  `{ "name": "App Backend", "url": "https://yourapp.com/webhooks/tsl", "events": ["sms.delivered", "sms.received", "opt_out.detected"] }`,
			ResponseStatus:  201,
			ResponseExample: `{ "webhook": { "id": "wh_1" }, "signing_secret": "whsec_xxxxxxxxxxxxxxxx" }`,
		},
		{
			ID: "webhooks_delete", Category: "Developer API Keys & Signed Webhooks",
			Method: "DELETE", Path: "/api/v1/webhooks/{id}", Title: "Delete Webhook",
			Auth: "Admin JWT (admin+)",
			Summary:         "Deletes a registered webhook endpoint.",
			Params:          []DocParam{{Name: "id", In: "path", Type: "string", Required: true, Description: "Webhook UUID."}},
			ResponseStatus:  200,
			ResponseExample: `{ "ok": true }`,
		},

		// 7. System, Analytics, Auth, RBAC, SMTP & Audit
		{
			ID: "health", Category: "System, Analytics, Auth & Audit",
			Method: "GET", Path: "/api/v1/health", Title: "Server Health & Fleet Pulse",
			Auth: "Public",
			Summary:         "Returns server version, uptime, initialization status, and live count of connected Android gateway phones.",
			ResponseStatus:  200,
			ResponseExample: `{ "status": "ok", "product": "TSL Telephony", "version": "1.0.1", "gateways_online": 2, "gateways_total": 2 }`,
		},
		{
			ID: "analytics_summary", Category: "System, Analytics, Auth & Audit",
			Method: "GET", Path: "/api/v1/analytics/summary", Title: "24h Traffic & Fleet Analytics",
			Auth: "Admin JWT (viewer+)",
			Summary:         "Returns 24-hour KPI counters: sent, delivered, failed, inbound, OTPs, OTPs auto-deleted from device, open/unread conversations, suppressions, online phones, and active SIMs.",
			ResponseStatus:  200,
			ResponseExample: `{ "sent_24h": 412, "delivered_24h": 408, "otp_24h": 195, "deleted_from_device_24h": 195, "gateways_online": 3, "active_sims_online": 6 }`,
		},
		{
			ID: "auth_login", Category: "System, Analytics, Auth & Audit",
			Method: "POST", Path: "/api/v1/auth/login", Title: "Administrator Login (JWT + Optional 2FA)",
			Auth: "Public",
			Summary: "Authenticates an administrator with Argon2id password verification, returning access & refresh JWTs (or triggering an SMTP 6-digit OTP challenge when MFA is enabled).",
			Params: []DocParam{
				{Name: "email", In: "body", Type: "string", Required: true, Description: "Admin email."},
				{Name: "password", In: "body", Type: "string", Required: true, Description: "Password."},
			},
			RequestExample:  `{ "email": "admin@tslweb.site", "password": "YourPassword" }`,
			ResponseStatus:  200,
			ResponseExample: `{ "access_token": "eyJhbG...", "refresh_token": "9c21...", "user": { "role": "super_admin" } }`,
		},
		{
			ID: "auth_refresh", Category: "System, Analytics, Auth & Audit",
			Method: "POST", Path: "/api/v1/auth/refresh", Title: "Rotate Access & Refresh Token",
			Auth: "Public",
			Summary:         "Exchanges a single-use refresh token for a fresh access token and rotated refresh token.",
			RequestExample:  `{ "refresh_token": "9c21..." }`,
			ResponseStatus:  200,
			ResponseExample: `{ "access_token": "eyJhbG...", "refresh_token": "3a7f..." }`,
		},
		{
			ID: "auth_password_reset", Category: "System, Analytics, Auth & Audit",
			Method: "POST", Path: "/api/v1/auth/password-reset/request", Title: "Request SMTP Password Recovery OTP",
			Auth: "Public",
			Summary:         "Sends a 6-digit password recovery code via the configured SMTP server (confirm with POST /api/v1/auth/password-reset/confirm).",
			RequestExample:  `{ "email": "admin@tslweb.site" }`,
			ResponseStatus:  200,
			ResponseExample: `{ "message": "If an account exists for that email, a 6-digit recovery code was sent via SMTP." }`,
		},
		{
			ID: "audit_verify", Category: "System, Analytics, Auth & Audit",
			Method: "GET", Path: "/api/v1/audit/verify", Title: "Verify Tamper-Evident Audit Chain",
			Auth: "Admin JWT (admin+)",
			Summary:         "Recomputes the entire SHA-256 hash chain across all administrative & gateway security audit logs (view entries via GET /api/v1/audit).",
			ResponseStatus:  200,
			ResponseExample: `{ "valid": true, "entries": 148 }`,
		},
		{
			ID: "docs_openapi", Category: "System, Analytics, Auth & Audit",
			Method: "GET", Path: "/api/v1/docs/openapi.json", Title: "Download OpenAPI 3.1.0 Specification",
			Auth: "Public",
			Summary:         "Returns the complete machine-readable OpenAPI 3.1.0 JSON schema ready for Postman, Insomnia, Swagger UI, or SDK code generators.",
			ResponseStatus:  200,
			ResponseExample: `{ "openapi": "3.1.0", "info": { "title": "TSL Telephony API", "version": "1.0.1" }, "paths": { ... } }`,
		},
		{
			ID: "docs_pdf", Category: "System, Analytics, Auth & Audit",
			Method: "GET", Path: "/api/v1/docs/pdf", Title: "Download Official Complete PDF Documentation",
			Auth: "Public",
			Summary:         "Generates and streams a complete, formatted multi-page official PDF developer manual covering all endpoints, authentication, routing strategies, OTP deletion, webhooks, error codes, and SDK examples.",
			ResponseStatus:  200,
			ResponseExample: `application/pdf (TSL-Telephony-Official-API-Documentation-v1.0.1.pdf)`,
		},
		{
			ID: "docs_md", Category: "System, Analytics, Auth & Audit",
			Method: "GET", Path: "/api/v1/docs/markdown", Title: "Download Complete Markdown API Reference",
			Auth: "Public",
			Summary:         "Downloads the entire official API documentation as a single clean Markdown (.md) document.",
			ResponseStatus:  200,
			ResponseExample: `text/markdown (TSL-Telephony-Official-API-Documentation-v1.0.1.md)`,
		},

		// 8. Real-Time WebSockets
		{
			ID: "ws_gateway", Category: "Real-Time WebSockets",
			Method: "GET", Path: "/ws/gateway", Title: "Android Gateway Phone WebSocket",
			Auth: "Gateway HMAC query params (?gateway_id=&ts=&nonce=&sig=)",
			Summary: "Persistent full-duplex WebSocket used by Android gateway phones to receive sms.send frames and emit heartbeat, sms.report (including deleted_from_device), and sms.inbound frames.",
			Params: []DocParam{
				{Name: "gateway_id", In: "query", Type: "string", Required: true, Description: "Enrolled gateway UUID."},
				{Name: "ts", In: "query", Type: "integer", Required: true, Description: "Unix timestamp in seconds (within +/-5 minutes)."},
				{Name: "nonce", In: "query", Type: "string", Required: true, Description: "Single-use random hex nonce (replay-protected)."},
				{Name: "sig", In: "query", Type: "string", Required: true, Description: "HMAC-SHA256 hex signature over GET\\n/ws/gateway\\n<ts>\\n<nonce>\\n<sha256('')>."},
			},
			ResponseStatus:  101,
			ResponseExample: `{ "type": "sms.send", "payload": { "message_id": "msg_1", "to": "+234...", "body": "...", "sim_slot": 1, "delete_after_send": true } }`,
		},
		{
			ID: "ws_admin", Category: "Real-Time WebSockets",
			Method: "GET", Path: "/ws/admin", Title: "Admin Live Telemetry WebSocket",
			Auth: "Admin JWT (?token=<jwt> or Authorization Bearer)",
			Summary:         "Streams real-time gateway.enrolled, gateway.updated, sms.dispatched, sms.status, sms.received, and campaign.updated events to Admin portals.",
			ResponseStatus:  101,
			ResponseExample: `{ "type": "sms.received", "gateway_id": "gw_1", "payload": { "message": { "from_number": "+234...", "body": "STOP" } } }`,
		},
	}
}
