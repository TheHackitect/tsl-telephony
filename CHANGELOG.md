# Changelog — TSL Telephony

## [1.1.0] — 2026-12-27
### Added & Changed
- **Full Native Android SMS App (`android-client`)**:
  - Launches directly into **TSL Messages** (no redundant local password lock) and prompts to become the device's **Default SMS App** (`RoleManager.ROLE_SMS`).
  - Full SMS inbox (`content://sms`) with instant search, unread badges, contact name resolution, New Message composer, real-time conversation chat threads, dual-SIM 1 / SIM 2 send switcher, **Save Contact / View Contact**, **Dial / Call**, copy & delete message/thread.
  - Native high-priority incoming SMS notifications with **Direct Quick Reply** (`RemoteInput`) and **Mark as Read** actions; persists incoming `SMS_DELIVER` into `content://sms/inbox` while simultaneously streaming replies to the TSL Telephony server.
  - Full **Contacts** directory tab with search & `+ Add Contact`.
  - All TSL Telephony server, gateway telemetry, dual-SIM cards, live dispatch logs, and GitHub self-update controls cleanly encapsulated under the **TSL SYSTEM** tab.
  - API-triggered OTPs with `delete_after_send: true` bypass SMS inbox persistence and purge immediately; normal user & marketing messages save natively in conversations.

## [1.0.1] — 2026-12-27
### Added
- **Official Full API Reference View**: View all 36 REST & WebSocket endpoints at once with instant search, category filter pills, quick directory index table, full parameter tables, request/response JSON examples, error codes, and 1-click jump to the Interactive Playground.
- **Official Downloadable PDF Documentation (`GET /api/v1/docs/pdf`)**: Server-generated, multi-page styled PDF developer manual featuring cover page, table of contents, auth/scopes/rate-limits, 6 routing strategies, OTP auto-deletion architecture, SDK quickstarts, full endpoint directory + per-endpoint parameter tables & JSON examples, webhook HMAC verification, and HTTP error reference.
- **OpenAPI 3.1.0 JSON (`GET /api/v1/docs/openapi.json`) & Markdown Export (`GET /api/v1/docs/markdown`)**: 1-click download directly from the Web Portal for Postman, Insomnia, Swagger, and developer workflows.

## [1.0.0] — 2026-12-27
Initial production release of **TSL Telephony** by **Thehackitect Solutions Limited** (`https://tslweb.site`).

### Added
- **Go Telephony Server (`server/`)**:
  - Multi-phone & dual-SIM pool routing (`random`, `round_robin`, `least_used`, `carrier_match`, `sticky_conversation`, `pinned`) with automatic failover & cooldowns.
  - Managed OTP issuance & verification (`POST /api/v1/otp/send`, `POST /api/v1/otp/verify`) with default `delete_after_send=true`.
  - Anti-spam paced Bulk SMS campaigns (`POST /api/v1/sms/bulk`) with `{{name}}` variables, randomized jitter, Pause/Resume/Cancel, and automatic `STOP`/`UNSUBSCRIBE` suppression.
  - Real-time Two-Way Conversation threads & sticky-SIM replies.
  - Scoped Developer API Keys (`tsl_tel_live_*`) with RPM/hourly/daily/monthly quotas, IP allowlists, HMAC-SHA256 webhooks, Argon2id + SMTP OTP MFA + password recovery, and SHA-256 hash-chained audit logs.
- **Web Admin Portal & Dynamic Interactive API Docs (`web/`)**:
  - Real-time Operations Hub, Phone/SIM Fleet & Pool Manager, Bulk Campaign Studio, Two-Way Inbox & DND List, Scoped API Keys & Security Admin.
  - Interactive Dynamic API Docs regenerating live code snippets across cURL, Python, TypeScript, Node.js, Go, PHP, and Kotlin with built-in Live Request Runner.
- **Android Telephony Gateway Client (`android-client/`, `site.tslweb.telephony.client`)**:
  - Dual-SIM detection (`SubscriptionManager`) & per-SIM `SmsManager` dispatch with real carrier `SENT`/`DELIVERED` receipts.
  - Immediate OTP SMS auto-deletion via Default SMS App Role (`RoleManager.ROLE_SMS`) OR persistent root `su` shell (zero toast spam).
  - Real-time inbound SMS sync, internal password lock gate with eye toggle, and GitHub self-updater.
- **Desktop Controller & Automated SSH VPS Deployer (`desktop/`)**:
  - Isolated Linux VPS deployment (port `8450`, `/opt/tsl-telephony`, `tsl-telephony.service`, isolated Nginx + Let's Encrypt HTTPS, safe manifest-tracked uninstaller).
