# Changelog — TSL Telephony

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
