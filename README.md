# TSL Telephony — Self-Hosted Multi-Phone Multi-SIM SMS Gateway, OTP & Conversation API

**By [Thehackitect Solutions Limited](https://tslweb.site)**

TSL Telephony is a complete, standalone, self-hosted Android telephony gateway and developer REST API ecosystem. Connect one or more single/dual-SIM Android phones into managed pools so your applications can intelligently send **auto-deleting OTPs**, **anti-spam paced bulk SMS campaigns**, and **two-way tracked follow-up conversations** via a modern REST API and real-time Admin Dashboard.

---

## Key Capabilities

### 1. Multi-Phone & Dual-SIM Pool Routing Engine
- Group Android gateway phones into logical pools (`default`, `otp`, `marketing`, or custom pools).
- **6 Intelligent Routing Strategies**:
  - `random` — Cryptographically uniform random selection across eligible online phones & SIMs.
  - `round_robin` — Deterministic rotation across every active SIM.
  - `least_used` — Balances traffic by selecting the SIM with the lowest rolling hourly/daily usage.
  - `carrier_match` — Matches recipient carrier prefix (e.g., MTN, Airtel, Glo, 9mobile) to an on-net SIM.
  - `sticky_conversation` — Automatically sends follow-up replies through the exact same phone & SIM the recipient texted.
  - `pinned` — Pin an explicit `gateway_id` and/or `sim_slot` (`1` or `2`).
- **Automatic Failover & Cooldowns**: If a SIM fails delivery (e.g., out of credit or no signal), the server puts that SIM on cooldown and automatically retries on another eligible phone/SIM in the pool.

### 2. Managed OTP & Immediate Auto-Deletion (`delete_after_send`)
- Dedicated `POST /api/v1/otp/send` and `POST /api/v1/otp/verify` endpoints (plus `delete_after_send: true` on `POST /api/v1/sms/send`).
- The Android Gateway Client immediately purges sent OTP messages from `content://sms` right after dispatch confirmation via:
  1. **Default SMS App Role** (`RoleManager.ROLE_SMS`) — works on **unrooted** Android phones.
  2. **Persistent Root Shell (`su`)** — works on **rooted** phones without Magisk/KernelSU toast spam.
- Reports honest `deleted_from_device` boolean and `delete_note` status back to the server & dashboard.

### 3. Anti-Spam Bulk SMS & Two-Way Conversation Follow-Up
- Launch bulk campaigns (`POST /api/v1/sms/bulk`) with `{{name}}` and custom template variables, randomized human-like pacing jitter (`jitter_min_ms` – `jitter_max_ms`), per-SIM hourly/daily safety caps, and live **Pause / Resume / Cancel** controls.
- Android phones stream all incoming SMS (`SMS_RECEIVED` / `SMS_DELIVER`) in real time into **Two-Way Conversation Threads** with unread badges and sticky-SIM reply routing.
- **Automatic Opt-Out Guard**: Incoming replies of `STOP`, `UNSUBSCRIBE`, `CANCEL`, `QUIT`, or `OPTOUT` automatically add the recipient to the DND suppression list and trigger an `opt_out.detected` HMAC webhook.

### 4. Dynamic Interactive Developer API Docs & Multi-Language SDK Generator
- Built directly into the Web Admin Portal (`/apidocs`).
- Selecting any endpoint, pool, strategy, SIM slot, `delete_after_send`, `track_conversation`, or jitter value dynamically regenerates copy-ready code across **cURL, Python, TypeScript, Node.js (Axios), Go, PHP, and Kotlin** AND lets you run **Live Test Requests** directly against your server.

### 5. Enterprise Security, Auth & Self-Hosted VPS Auto-Deployer
- **Scoped API Keys (`tsl_tel_live_...`)** with fine-grained scopes (`sms:send`, `otp:manage`, `bulk:send`, `conversations:read`, `conversations:reply`, `devices:read`), per-key RPM/hourly/daily/monthly quotas, and IP allowlists.
- **HMAC-SHA256 Signed Webhooks** (`X-TSL-Telephony-Signature`) and **SHA-256 Hash-Chained Audit Trail**.
- **Wholesome Auth**: Argon2id passwords, password visibility eye icons, SMTP Email OTP 2FA, and self-service Forgot/Reset Password.
- **Desktop Controller & Automated SSH VPS Deployer** (Linux, Windows, macOS): deploys strictly isolated on port **`8450`** under `/opt/tsl-telephony`, `/etc/tsl-telephony`, `/var/lib/tsl-telephony`, systemd `tsl-telephony.service`, and isolated Nginx + Let's Encrypt HTTPS — guaranteed zero conflict with TSL Aegis (`8440`) or existing websites, with manifest-tracked safe uninstallation.

---

## Architecture

```
tsl-telephony/
├── server/          # Go 1.22 REST + WebSocket Server + SQLite WAL + Embedded Web Portal
├── web/             # React 18 + TypeScript + Tailwind Admin Portal & Dynamic API Docs
├── android-client/  # Kotlin Android Multi-SIM Gateway Client (site.tslweb.telephony.client)
└── desktop/         # Electron + TypeScript Desktop Controller & SSH VPS Auto-Deployer
```

---

## Quick Start (Self-Hosted)

### Option A: Automated 1-Click Deployment from Desktop App
1. Download **TSL Telephony Desktop** from [GitHub Releases](https://github.com/TheHackitect/tsl-telephony/releases).
2. Open **VPS Auto-Deploy**, enter your Linux VPS SSH details, run **Preflight Check**, and click **Deploy Server**.
3. Open your new server URL, create your Super Admin account, generate a `TEL-XXXX-XXXX-XXXX` enrollment code, and connect your Android gateway phone(s).

### Option B: Build from Source
```bash
# 1. Build Web Admin Portal & Dynamic API Docs
cd web && pnpm install && pnpm build
cp -r dist/* ../server/webdist/dist/

# 2. Test & Run Go Server (default port 8450)
cd ../server
go test -v -race ./...
go run ./cmd/telephony-server
```

---

## License
Apache License 2.0 — Copyright © 2026 **Thehackitect Solutions Limited** (`https://tslweb.site`).
