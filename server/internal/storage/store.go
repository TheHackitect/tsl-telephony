package storage

import (
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
)

// ---------------- Users, Tokens, OTPs & Settings ----------------

func (s *Store) UserCount() (int, error) {
	var n int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&n)
	return n, err
}

func (s *Store) CreateUser(email, name, passwordHash, role string) (*User, error) {
	u := &User{
		ID:           uuid.NewString(),
		Email:        strings.ToLower(strings.TrimSpace(email)),
		Name:         strings.TrimSpace(name),
		PasswordHash: passwordHash,
		Role:         role,
		Active:       true,
		CreatedAt:    time.Now().UTC(),
	}
	_, err := s.db.Exec(
		`INSERT INTO users (id, email, name, password_hash, role, mfa_enabled, active, created_at) VALUES (?, ?, ?, ?, ?, 0, 1, ?)`,
		u.ID, u.Email, u.Name, u.PasswordHash, u.Role, u.CreatedAt.Format(time.RFC3339Nano),
	)
	return u, err
}

func (s *Store) GetUserByEmail(email string) (*User, error) {
	return s.scanUser(s.db.QueryRow(
		`SELECT id, email, name, password_hash, role, mfa_enabled, active, created_at, last_login_at FROM users WHERE email = ?`,
		strings.ToLower(strings.TrimSpace(email)),
	))
}

func (s *Store) GetUserByID(id string) (*User, error) {
	return s.scanUser(s.db.QueryRow(
		`SELECT id, email, name, password_hash, role, mfa_enabled, active, created_at, last_login_at FROM users WHERE id = ?`, id,
	))
}

func (s *Store) scanUser(row *sql.Row) (*User, error) {
	var u User
	var mfa, act int
	var cr string
	var ll sql.NullString
	if err := row.Scan(&u.ID, &u.Email, &u.Name, &u.PasswordHash, &u.Role, &mfa, &act, &cr, &ll); err != nil {
		return nil, err
	}
	u.MFAEnabled = mfa == 1
	u.Active = act == 1
	u.CreatedAt, _ = time.Parse(time.RFC3339Nano, cr)
	if ll.Valid && ll.String != "" {
		t, _ := time.Parse(time.RFC3339Nano, ll.String)
		u.LastLoginAt = &t
	}
	return &u, nil
}

func (s *Store) ListUsers() ([]User, error) {
	rows, err := s.db.Query(`SELECT id, email, name, password_hash, role, mfa_enabled, active, created_at, last_login_at FROM users ORDER BY created_at ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]User, 0)
	for rows.Next() {
		var u User
		var mfa, act int
		var cr string
		var ll sql.NullString
		if err := rows.Scan(&u.ID, &u.Email, &u.Name, &u.PasswordHash, &u.Role, &mfa, &act, &cr, &ll); err != nil {
			return nil, err
		}
		u.MFAEnabled, u.Active = mfa == 1, act == 1
		u.CreatedAt, _ = time.Parse(time.RFC3339Nano, cr)
		if ll.Valid && ll.String != "" {
			t, _ := time.Parse(time.RFC3339Nano, ll.String)
			u.LastLoginAt = &t
		}
		out = append(out, u)
	}
	return out, nil
}

func (s *Store) UpdateUserLogin(id string) error {
	_, err := s.db.Exec(`UPDATE users SET last_login_at = ? WHERE id = ?`, time.Now().UTC().Format(time.RFC3339Nano), id)
	return err
}

func (s *Store) UpdateUserPassword(id, hash string) error {
	_, err := s.db.Exec(`UPDATE users SET password_hash = ? WHERE id = ?`, hash, id)
	return err
}

func (s *Store) UpdateUserMFA(id string, enabled bool) error {
	_, err := s.db.Exec(`UPDATE users SET mfa_enabled = ? WHERE id = ?`, boolToInt(enabled), id)
	return err
}

func (s *Store) DeleteUser(id string) error {
	_, err := s.db.Exec(`DELETE FROM users WHERE id = ?`, id)
	return err
}

func (s *Store) SaveRefreshToken(userID, tokenHash, ua, ip string, exp time.Time) error {
	_, err := s.db.Exec(
		`INSERT INTO refresh_tokens (id, user_id, token_hash, user_agent, ip, expires_at, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		uuid.NewString(), userID, tokenHash, ua, ip, exp.UTC().Format(time.RFC3339Nano), time.Now().UTC().Format(time.RFC3339Nano),
	)
	return err
}

func (s *Store) ConsumeRefreshToken(tokenHash string) (string, error) {
	var id, userID, expStr string
	var rev sql.NullString
	err := s.db.QueryRow(`SELECT id, user_id, expires_at, revoked_at FROM refresh_tokens WHERE token_hash = ?`, tokenHash).Scan(&id, &userID, &expStr, &rev)
	if err != nil {
		return "", errors.New("invalid refresh token")
	}
	if rev.Valid {
		return "", errors.New("refresh token revoked")
	}
	exp, _ := time.Parse(time.RFC3339Nano, expStr)
	if time.Now().UTC().After(exp) {
		return "", errors.New("refresh token expired")
	}
	_, _ = s.db.Exec(`UPDATE refresh_tokens SET revoked_at = ? WHERE id = ?`, time.Now().UTC().Format(time.RFC3339Nano), id)
	return userID, nil
}

func (s *Store) RevokeUserTokens(userID string) error {
	_, err := s.db.Exec(`UPDATE refresh_tokens SET revoked_at = ? WHERE user_id = ? AND revoked_at IS NULL`, time.Now().UTC().Format(time.RFC3339Nano), userID)
	return err
}

func (s *Store) CreateOTP(userID, email, purpose, codeHash string, ttl time.Duration) error {
	now := time.Now().UTC()
	_, err := s.db.Exec(
		`INSERT INTO otp_codes (id, user_id, email, purpose, code_hash, attempts, expires_at, created_at) VALUES (?, ?, ?, ?, ?, 0, ?, ?)`,
		uuid.NewString(), userID, strings.ToLower(strings.TrimSpace(email)), purpose, codeHash, now.Add(ttl).Format(time.RFC3339Nano), now.Format(time.RFC3339Nano),
	)
	return err
}

func (s *Store) VerifyOTP(email, purpose, codeHash string) (string, error) {
	var id, userID, expHash, expStr string
	var attempts int
	err := s.db.QueryRow(
		`SELECT id, user_id, code_hash, attempts, expires_at FROM otp_codes WHERE email = ? AND purpose = ? AND used_at IS NULL ORDER BY created_at DESC LIMIT 1`,
		strings.ToLower(strings.TrimSpace(email)), purpose,
	).Scan(&id, &userID, &expHash, &attempts, &expStr)
	if err != nil {
		return "", errors.New("no active verification code found")
	}
	if attempts >= 5 {
		return "", errors.New("maximum OTP attempts exceeded")
	}
	exp, _ := time.Parse(time.RFC3339Nano, expStr)
	if time.Now().UTC().After(exp) {
		return "", errors.New("verification code expired")
	}
	if expHash != codeHash {
		_, _ = s.db.Exec(`UPDATE otp_codes SET attempts = attempts + 1 WHERE id = ?`, id)
		return "", errors.New("invalid verification code")
	}
	_, _ = s.db.Exec(`UPDATE otp_codes SET used_at = ? WHERE id = ?`, time.Now().UTC().Format(time.RFC3339Nano), id)
	return userID, nil
}

func (s *Store) SetSetting(key, val string) error {
	_, err := s.db.Exec(`INSERT INTO settings (key, value, updated_at) VALUES (?, ?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`,
		key, val, time.Now().UTC().Format(time.RFC3339Nano))
	return err
}

func (s *Store) GetSetting(key string) (string, bool) {
	var v string
	if err := s.db.QueryRow(`SELECT value FROM settings WHERE key = ?`, key).Scan(&v); err != nil {
		return "", false
	}
	return v, true
}

// ---------------- Pools & Gateway Tokens ----------------

func (s *Store) CreatePool(name, slug, desc, strategy string, jMin, jMax, hCap, dCap int) (*Pool, error) {
	if strategy == "" {
		strategy = "random"
	}
	if slug == "" {
		slug = strings.ToLower(strings.ReplaceAll(strings.TrimSpace(name), " ", "-"))
	}
	if jMin <= 0 {
		jMin = 2500
	}
	if jMax < jMin {
		jMax = jMin + 3000
	}
	if hCap <= 0 {
		hCap = 40
	}
	if dCap <= 0 {
		dCap = 250
	}
	p := &Pool{
		ID:                  uuid.NewString(),
		Name:                strings.TrimSpace(name),
		Slug:                slug,
		Description:         strings.TrimSpace(desc),
		DefaultStrategy:     strategy,
		DefaultJitterMinMs:  jMin,
		DefaultJitterMaxMs:  jMax,
		DefaultHourlySimCap: hCap,
		DefaultDailySimCap:  dCap,
		CreatedAt:           time.Now().UTC(),
	}
	_, err := s.db.Exec(
		`INSERT INTO pools (id, name, slug, description, default_strategy, default_jitter_min_ms, default_jitter_max_ms, default_hourly_sim_cap, default_daily_sim_cap, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		p.ID, p.Name, p.Slug, p.Description, p.DefaultStrategy, p.DefaultJitterMinMs, p.DefaultJitterMaxMs, p.DefaultHourlySimCap, p.DefaultDailySimCap, p.CreatedAt.Format(time.RFC3339Nano),
	)
	return p, err
}

func (s *Store) ResolvePool(idOrSlug string) (*Pool, error) {
	q := strings.TrimSpace(idOrSlug)
	if q == "" {
		q = "default"
	}
	var p Pool
	var cr string
	err := s.db.QueryRow(
		`SELECT id, name, slug, description, default_strategy, default_jitter_min_ms, default_jitter_max_ms, default_hourly_sim_cap, default_daily_sim_cap, created_at
		 FROM pools WHERE id = ? OR slug = ? LIMIT 1`, q, q,
	).Scan(&p.ID, &p.Name, &p.Slug, &p.Description, &p.DefaultStrategy, &p.DefaultJitterMinMs, &p.DefaultJitterMaxMs, &p.DefaultHourlySimCap, &p.DefaultDailySimCap, &cr)
	if err != nil {
		return nil, err
	}
	p.CreatedAt, _ = time.Parse(time.RFC3339Nano, cr)
	return &p, nil
}

func (s *Store) ListPools() ([]Pool, error) {
	rows, err := s.db.Query(`SELECT id, name, slug, description, default_strategy, default_jitter_min_ms, default_jitter_max_ms, default_hourly_sim_cap, default_daily_sim_cap, created_at FROM pools ORDER BY created_at ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Pool, 0)
	for rows.Next() {
		var p Pool
		var cr string
		if err := rows.Scan(&p.ID, &p.Name, &p.Slug, &p.Description, &p.DefaultStrategy, &p.DefaultJitterMinMs, &p.DefaultJitterMaxMs, &p.DefaultHourlySimCap, &p.DefaultDailySimCap, &cr); err != nil {
			return nil, err
		}
		p.CreatedAt, _ = time.Parse(time.RFC3339Nano, cr)
		out = append(out, p)
	}
	return out, nil
}

func (s *Store) DeletePool(id string) error {
	_, _ = s.db.Exec(`UPDATE gateways SET pool_id = '' WHERE pool_id = ?`, id)
	_, err := s.db.Exec(`DELETE FROM pools WHERE id = ? AND slug != 'default'`, id)
	return err
}

func (s *Store) CreateGatewayToken(token, label, poolID, createdBy string, maxUses int, ttl time.Duration) (*GatewayToken, error) {
	if maxUses <= 0 {
		maxUses = 1
	}
	now := time.Now().UTC()
	gt := &GatewayToken{
		Token:     token,
		Label:     strings.TrimSpace(label),
		PoolID:    poolID,
		MaxUses:   maxUses,
		CreatedBy: createdBy,
		ExpiresAt: now.Add(ttl),
		CreatedAt: now,
	}
	_, err := s.db.Exec(
		`INSERT INTO gateway_tokens (token, label, pool_id, max_uses, uses, created_by, expires_at, revoked, created_at) VALUES (?, ?, ?, ?, 0, ?, ?, 0, ?)`,
		gt.Token, gt.Label, gt.PoolID, gt.MaxUses, gt.CreatedBy, gt.ExpiresAt.Format(time.RFC3339Nano), gt.CreatedAt.Format(time.RFC3339Nano),
	)
	return gt, err
}

func (s *Store) ListGatewayTokens() ([]GatewayToken, error) {
	rows, err := s.db.Query(`SELECT token, label, pool_id, max_uses, uses, created_by, expires_at, revoked, created_at FROM gateway_tokens ORDER BY created_at DESC LIMIT 50`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]GatewayToken, 0)
	for rows.Next() {
		var gt GatewayToken
		var rev int
		var exp, cr string
		if err := rows.Scan(&gt.Token, &gt.Label, &gt.PoolID, &gt.MaxUses, &gt.Uses, &gt.CreatedBy, &exp, &rev, &cr); err != nil {
			return nil, err
		}
		gt.Revoked = rev == 1
		gt.ExpiresAt, _ = time.Parse(time.RFC3339Nano, exp)
		gt.CreatedAt, _ = time.Parse(time.RFC3339Nano, cr)
		out = append(out, gt)
	}
	return out, nil
}

func (s *Store) ConsumeGatewayToken(token string) (*GatewayToken, error) {
	var gt GatewayToken
	var rev int
	var exp, cr string
	err := s.db.QueryRow(`SELECT token, label, pool_id, max_uses, uses, created_by, expires_at, revoked, created_at FROM gateway_tokens WHERE token = ?`, strings.TrimSpace(token)).
		Scan(&gt.Token, &gt.Label, &gt.PoolID, &gt.MaxUses, &gt.Uses, &gt.CreatedBy, &exp, &rev, &cr)
	if err != nil {
		return nil, errors.New("invalid enrollment token")
	}
	gt.Revoked = rev == 1
	gt.ExpiresAt, _ = time.Parse(time.RFC3339Nano, exp)
	gt.CreatedAt, _ = time.Parse(time.RFC3339Nano, cr)
	if gt.Revoked {
		return nil, errors.New("enrollment token has been revoked")
	}
	if time.Now().UTC().After(gt.ExpiresAt) {
		return nil, errors.New("enrollment token expired")
	}
	if gt.Uses >= gt.MaxUses {
		return nil, errors.New("enrollment token usage limit reached")
	}
	_, _ = s.db.Exec(`UPDATE gateway_tokens SET uses = uses + 1 WHERE token = ?`, gt.Token)
	return &gt, nil
}

func (s *Store) RevokeGatewayToken(token string) error {
	_, err := s.db.Exec(`UPDATE gateway_tokens SET revoked = 1 WHERE token = ?`, token)
	return err
}

// ---------------- Gateways & Multi-SIM Registry ----------------

func (s *Store) CreateGateway(g *Gateway) error {
	now := time.Now().UTC()
	g.EnrolledAt = now
	g.LastSeenAt = &now
	g.Active = true
	_, err := s.db.Exec(
		`INSERT INTO gateways (id, name, pool_id, manufacturer, model, os_version, app_version, root_status, is_default_sms_app, battery_pct, charging, network_type, secret_enc, active, revoked, last_ip, last_seen_at, enrolled_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1, 0, ?, ?, ?)`,
		g.ID, g.Name, g.PoolID, g.Manufacturer, g.Model, g.OSVersion, g.AppVersion, g.RootStatus,
		boolToInt(g.IsDefaultSmsApp), g.BatteryPct, boolToInt(g.Charging), g.NetworkType, g.SecretEnc,
		g.LastIP, now.Format(time.RFC3339Nano), now.Format(time.RFC3339Nano),
	)
	return err
}

func (s *Store) UpsertGatewaySIMs(gwID string, sims []GatewaySIM, defaultHourlyCap, defaultDailyCap int) error {
	if defaultHourlyCap <= 0 {
		defaultHourlyCap = 40
	}
	if defaultDailyCap <= 0 {
		defaultDailyCap = 250
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	for _, sim := range sims {
		if sim.SlotIndex <= 0 {
			sim.SlotIndex = 1
		}
		hLim := sim.HourlyLimit
		if hLim <= 0 {
			hLim = defaultHourlyCap
		}
		dLim := sim.DailyLimit
		if dLim <= 0 {
			dLim = defaultDailyCap
		}
		id := sim.ID
		if id == "" {
			id = uuid.NewString()
		}
		_, err := s.db.Exec(
			`INSERT INTO gateway_sims (id, gateway_id, slot_index, subscription_id, carrier_name, phone_number, mcc, mnc, signal_dbm, enabled, hourly_limit, daily_limit, hourly_sent, daily_sent, updated_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 0, 0, ?)
			 ON CONFLICT(gateway_id, slot_index) DO UPDATE SET
			   subscription_id = excluded.subscription_id,
			   carrier_name = CASE WHEN excluded.carrier_name != '' THEN excluded.carrier_name ELSE gateway_sims.carrier_name END,
			   phone_number = CASE WHEN excluded.phone_number != '' THEN excluded.phone_number ELSE gateway_sims.phone_number END,
			   mcc = excluded.mcc,
			   mnc = excluded.mnc,
			   signal_dbm = excluded.signal_dbm,
			   updated_at = excluded.updated_at`,
			id, gwID, sim.SlotIndex, sim.SubscriptionID, sim.CarrierName, sim.PhoneNumber, sim.MCC, sim.MNC, sim.SignalDBM, boolToInt(sim.Enabled), hLim, dLim, now,
		)
		if err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) UpdateGatewaySIMSettings(simID string, enabled bool, hourlyLimit, dailyLimit int, phoneNumber string) error {
	if hourlyLimit <= 0 {
		hourlyLimit = 40
	}
	if dailyLimit <= 0 {
		dailyLimit = 250
	}
	_, err := s.db.Exec(
		`UPDATE gateway_sims SET enabled = ?, hourly_limit = ?, daily_limit = ?, phone_number = CASE WHEN ? != '' THEN ? ELSE phone_number END, updated_at = ? WHERE id = ?`,
		boolToInt(enabled), hourlyLimit, dailyLimit, phoneNumber, phoneNumber, time.Now().UTC().Format(time.RFC3339Nano), simID,
	)
	return err
}

func (s *Store) ListGatewaySIMs(gwID string) ([]GatewaySIM, error) {
	rows, err := s.db.Query(
		`SELECT id, gateway_id, slot_index, subscription_id, carrier_name, phone_number, mcc, mnc, signal_dbm, enabled, hourly_limit, daily_limit, hourly_sent, daily_sent, last_sent_at, cooldown_until, updated_at
		 FROM gateway_sims WHERE gateway_id = ? ORDER BY slot_index ASC`, gwID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]GatewaySIM, 0)
	for rows.Next() {
		var sim GatewaySIM
		var en int
		var ls, cd sql.NullString
		var up string
		if err := rows.Scan(&sim.ID, &sim.GatewayID, &sim.SlotIndex, &sim.SubscriptionID, &sim.CarrierName, &sim.PhoneNumber, &sim.MCC, &sim.MNC, &sim.SignalDBM, &en, &sim.HourlyLimit, &sim.DailyLimit, &sim.HourlySent, &sim.DailySent, &ls, &cd, &up); err != nil {
			return nil, err
		}
		sim.Enabled = en == 1
		if ls.Valid && ls.String != "" {
			t, _ := time.Parse(time.RFC3339Nano, ls.String)
			sim.LastSentAt = &t
		}
		if cd.Valid && cd.String != "" {
			t, _ := time.Parse(time.RFC3339Nano, cd.String)
			sim.CooldownUntil = &t
		}
		sim.UpdatedAt, _ = time.Parse(time.RFC3339Nano, up)
		out = append(out, sim)
	}
	return out, nil
}

func (s *Store) TouchGateway(gwID, ip string, batteryPct int, charging bool, netType, rootStatus string, isDefaultSms bool, appVer string) error {
	now := time.Now().UTC().Format(time.RFC3339Nano)
	_, err := s.db.Exec(
		`UPDATE gateways SET
		   last_ip = CASE WHEN ? != '' THEN ? ELSE last_ip END,
		   battery_pct = CASE WHEN ? >= 0 THEN ? ELSE battery_pct END,
		   charging = ?,
		   network_type = CASE WHEN ? != '' THEN ? ELSE network_type END,
		   root_status = CASE WHEN ? != '' THEN ? ELSE root_status END,
		   is_default_sms_app = ?,
		   app_version = CASE WHEN ? != '' THEN ? ELSE app_version END,
		   last_seen_at = ?
		 WHERE id = ?`,
		ip, ip, batteryPct, batteryPct, boolToInt(charging), netType, netType, rootStatus, rootStatus, boolToInt(isDefaultSms), appVer, appVer, now, gwID,
	)
	return err
}

func (s *Store) GetGateway(id string) (*Gateway, error) {
	var g Gateway
	var defSms, chg, act, rev int
	var ls sql.NullString
	var enr string
	err := s.db.QueryRow(
		`SELECT id, name, pool_id, manufacturer, model, os_version, app_version, root_status, is_default_sms_app, battery_pct, charging, network_type, secret_enc, active, revoked, last_ip, last_seen_at, enrolled_at
		 FROM gateways WHERE id = ?`, id,
	).Scan(&g.ID, &g.Name, &g.PoolID, &g.Manufacturer, &g.Model, &g.OSVersion, &g.AppVersion, &g.RootStatus, &defSms, &g.BatteryPct, &chg, &g.NetworkType, &g.SecretEnc, &act, &rev, &g.LastIP, &ls, &enr)
	if err != nil {
		return nil, err
	}
	g.IsDefaultSmsApp, g.Charging, g.Active, g.Revoked = defSms == 1, chg == 1, act == 1, rev == 1
	g.EnrolledAt, _ = time.Parse(time.RFC3339Nano, enr)
	if ls.Valid && ls.String != "" {
		t, _ := time.Parse(time.RFC3339Nano, ls.String)
		g.LastSeenAt = &t
	}
	g.SIMs, _ = s.ListGatewaySIMs(g.ID)
	return &g, nil
}

func (s *Store) ListGateways(poolID string) ([]Gateway, error) {
	var rows *sql.Rows
	var err error
	if poolID != "" {
		rows, err = s.db.Query(
			`SELECT id, name, pool_id, manufacturer, model, os_version, app_version, root_status, is_default_sms_app, battery_pct, charging, network_type, secret_enc, active, revoked, last_ip, last_seen_at, enrolled_at
			 FROM gateways WHERE revoked = 0 AND pool_id = ? ORDER BY enrolled_at DESC`, poolID)
	} else {
		rows, err = s.db.Query(
			`SELECT id, name, pool_id, manufacturer, model, os_version, app_version, root_status, is_default_sms_app, battery_pct, charging, network_type, secret_enc, active, revoked, last_ip, last_seen_at, enrolled_at
			 FROM gateways WHERE revoked = 0 ORDER BY enrolled_at DESC`)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Gateway, 0)
	for rows.Next() {
		var g Gateway
		var defSms, chg, act, rev int
		var ls sql.NullString
		var enr string
		if err := rows.Scan(&g.ID, &g.Name, &g.PoolID, &g.Manufacturer, &g.Model, &g.OSVersion, &g.AppVersion, &g.RootStatus, &defSms, &g.BatteryPct, &chg, &g.NetworkType, &g.SecretEnc, &act, &rev, &g.LastIP, &ls, &enr); err != nil {
			return nil, err
		}
		g.IsDefaultSmsApp, g.Charging, g.Active, g.Revoked = defSms == 1, chg == 1, act == 1, rev == 1
		g.EnrolledAt, _ = time.Parse(time.RFC3339Nano, enr)
		if ls.Valid && ls.String != "" {
			t, _ := time.Parse(time.RFC3339Nano, ls.String)
			g.LastSeenAt = &t
		}
		out = append(out, g)
	}
	for i := range out {
		out[i].SIMs, _ = s.ListGatewaySIMs(out[i].ID)
	}
	return out, nil
}

func (s *Store) UpdateGateway(id, name, poolID string, active bool) error {
	_, err := s.db.Exec(`UPDATE gateways SET name = ?, pool_id = ?, active = ? WHERE id = ?`, name, poolID, boolToInt(active), id)
	return err
}

func (s *Store) DeleteGateway(id string) error {
	_, err := s.db.Exec(`DELETE FROM gateways WHERE id = ?`, id)
	return err
}

func (s *Store) IncrementSIMUsage(simID string) {
	now := time.Now().UTC().Format(time.RFC3339Nano)
	_, _ = s.db.Exec(`UPDATE gateway_sims SET hourly_sent = hourly_sent + 1, daily_sent = daily_sent + 1, last_sent_at = ? WHERE id = ?`, now, simID)
}

func (s *Store) SetSIMCooldown(simID string, d time.Duration) {
	until := time.Now().UTC().Add(d).Format(time.RFC3339Nano)
	_, _ = s.db.Exec(`UPDATE gateway_sims SET cooldown_until = ? WHERE id = ?`, until, simID)
}

func (s *Store) CountSIMRecentSends(simID string, since time.Time) int {
	var n int
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM messages WHERE sim_id = ? AND direction = 'outbound' AND status IN ('dispatched','sent','delivered') AND created_at >= ?`,
		simID, since.UTC().Format(time.RFC3339Nano)).Scan(&n)
	return n
}

// ---------------- Developer API Keys ----------------

func (s *Store) CreateAPIKey(k *APIKey, keyHash string) error {
	k.ID = uuid.NewString()
	k.CreatedAt = time.Now().UTC()
	k.Active = true
	if len(k.Scopes) == 0 {
		k.Scopes = []string{"sms:send", "otp:manage", "bulk:send", "conversations:read", "conversations:reply", "devices:read"}
	}
	if k.RateLimitRPM <= 0 {
		k.RateLimitRPM = 60
	}
	if k.HourlyLimit <= 0 {
		k.HourlyLimit = 300
	}
	if k.DailyLimit <= 0 {
		k.DailyLimit = 3000
	}
	if k.MonthlyQuota <= 0 {
		k.MonthlyQuota = 50000
	}
	scBytes, _ := json.Marshal(k.Scopes)
	var expStr any
	if k.ExpiresAt != nil {
		expStr = k.ExpiresAt.UTC().Format(time.RFC3339Nano)
	}
	_, err := s.db.Exec(
		`INSERT INTO api_keys (id, name, key_prefix, key_hash, scopes_json, pool_id, rate_limit_rpm, hourly_limit, daily_limit, monthly_quota, ip_allowlist, active, created_by, expires_at, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1, ?, ?, ?)`,
		k.ID, k.Name, k.KeyPrefix, keyHash, string(scBytes), k.PoolID, k.RateLimitRPM, k.HourlyLimit, k.DailyLimit, k.MonthlyQuota, k.IPAllowlist, k.CreatedBy, expStr, k.CreatedAt.Format(time.RFC3339Nano),
	)
	return err
}

func (s *Store) GetAPIKeyByHash(hash string) (*APIKey, error) {
	var k APIKey
	var scJSON string
	var act int
	var exp, lu sql.NullString
	var cr string
	err := s.db.QueryRow(
		`SELECT id, name, key_prefix, key_hash, scopes_json, pool_id, rate_limit_rpm, hourly_limit, daily_limit, monthly_quota, used_today, used_month, ip_allowlist, active, created_by, expires_at, last_used_at, created_at
		 FROM api_keys WHERE key_hash = ?`, hash,
	).Scan(&k.ID, &k.Name, &k.KeyPrefix, &k.KeyHash, &scJSON, &k.PoolID, &k.RateLimitRPM, &k.HourlyLimit, &k.DailyLimit, &k.MonthlyQuota, &k.UsedToday, &k.UsedMonth, &k.IPAllowlist, &act, &k.CreatedBy, &exp, &lu, &cr)
	if err != nil {
		return nil, err
	}
	k.Active = act == 1
	_ = json.Unmarshal([]byte(scJSON), &k.Scopes)
	k.CreatedAt, _ = time.Parse(time.RFC3339Nano, cr)
	if exp.Valid && exp.String != "" {
		t, _ := time.Parse(time.RFC3339Nano, exp.String)
		k.ExpiresAt = &t
	}
	if lu.Valid && lu.String != "" {
		t, _ := time.Parse(time.RFC3339Nano, lu.String)
		k.LastUsedAt = &t
	}
	return &k, nil
}

func (s *Store) ListAPIKeys() ([]APIKey, error) {
	rows, err := s.db.Query(
		`SELECT id, name, key_prefix, scopes_json, pool_id, rate_limit_rpm, hourly_limit, daily_limit, monthly_quota, used_today, used_month, ip_allowlist, active, created_by, expires_at, last_used_at, created_at
		 FROM api_keys ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]APIKey, 0)
	for rows.Next() {
		var k APIKey
		var scJSON string
		var act int
		var exp, lu sql.NullString
		var cr string
		if err := rows.Scan(&k.ID, &k.Name, &k.KeyPrefix, &scJSON, &k.PoolID, &k.RateLimitRPM, &k.HourlyLimit, &k.DailyLimit, &k.MonthlyQuota, &k.UsedToday, &k.UsedMonth, &k.IPAllowlist, &act, &k.CreatedBy, &exp, &lu, &cr); err != nil {
			return nil, err
		}
		k.Active = act == 1
		_ = json.Unmarshal([]byte(scJSON), &k.Scopes)
		k.CreatedAt, _ = time.Parse(time.RFC3339Nano, cr)
		if exp.Valid && exp.String != "" {
			t, _ := time.Parse(time.RFC3339Nano, exp.String)
			k.ExpiresAt = &t
		}
		if lu.Valid && lu.String != "" {
			t, _ := time.Parse(time.RFC3339Nano, lu.String)
			k.LastUsedAt = &t
		}
		out = append(out, k)
	}
	return out, nil
}

func (s *Store) RecordAPIKeyUsage(keyID string, count int) {
	if keyID == "" {
		return
	}
	_, _ = s.db.Exec(`UPDATE api_keys SET used_today = used_today + ?, used_month = used_month + ?, last_used_at = ? WHERE id = ?`,
		count, count, time.Now().UTC().Format(time.RFC3339Nano), keyID)
}

func (s *Store) CountAPIKeyRecent(keyID string, since time.Time) int {
	var n int
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM usage_events WHERE api_key_id = ? AND created_at >= ?`,
		keyID, since.UTC().Format(time.RFC3339Nano)).Scan(&n)
	return n
}

func (s *Store) RevokeAPIKey(id string) error {
	_, err := s.db.Exec(`UPDATE api_keys SET active = 0 WHERE id = ?`, id)
	return err
}

func (s *Store) DeleteAPIKey(id string) error {
	_, err := s.db.Exec(`DELETE FROM api_keys WHERE id = ?`, id)
	return err
}

// ---------------- Suppression List (Opt-Out / STOP) ----------------

func (s *Store) IsSuppressed(phone string) bool {
	var n int
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM suppression_list WHERE phone_number = ?`, NormalizePhone(phone)).Scan(&n)
	return n > 0
}

func (s *Store) AddSuppression(phone, reason, source string) error {
	_, err := s.db.Exec(
		`INSERT INTO suppression_list (phone_number, reason, source, created_at) VALUES (?, ?, ?, ?)
		 ON CONFLICT(phone_number) DO UPDATE SET reason = excluded.reason, source = excluded.source`,
		NormalizePhone(phone), reason, source, time.Now().UTC().Format(time.RFC3339Nano),
	)
	return err
}

func (s *Store) RemoveSuppression(phone string) error {
	_, err := s.db.Exec(`DELETE FROM suppression_list WHERE phone_number = ?`, NormalizePhone(phone))
	return err
}

func (s *Store) ListSuppressions() ([]SuppressionEntry, error) {
	rows, err := s.db.Query(`SELECT phone_number, reason, source, created_at FROM suppression_list ORDER BY created_at DESC LIMIT 500`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]SuppressionEntry, 0)
	for rows.Next() {
		var e SuppressionEntry
		var cr string
		if err := rows.Scan(&e.PhoneNumber, &e.Reason, &e.Source, &cr); err != nil {
			return nil, err
		}
		e.CreatedAt, _ = time.Parse(time.RFC3339Nano, cr)
		out = append(out, e)
	}
	return out, nil
}

func NormalizePhone(raw string) string {
	s := strings.TrimSpace(raw)
	var b strings.Builder
	for i, r := range s {
		if r == '+' && i == 0 {
			b.WriteRune(r)
		} else if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// ---------------- Conversations, Messages, Campaigns, OTPs & Webhooks ----------------

func (s *Store) GetOrCreateConversation(phone, contactName, poolID, gwID, simID string, simSlot int, campaignID, preview, direction string) (*Conversation, error) {
	norm := NormalizePhone(phone)
	now := time.Now().UTC()
	var existing Conversation
	var lm, cr string
	err := s.db.QueryRow(
		`SELECT id, phone_number, contact_name, pool_id, sticky_gateway_id, sticky_sim_id, sticky_sim_slot, campaign_id, status, unread_count, last_message_preview, last_direction, last_message_at, created_at
		 FROM conversations WHERE phone_number = ?`, norm,
	).Scan(&existing.ID, &existing.PhoneNumber, &existing.ContactName, &existing.PoolID, &existing.StickyGatewayID, &existing.StickySIMID, &existing.StickySIMSlot, &existing.CampaignID, &existing.Status, &existing.UnreadCount, &existing.LastMessagePreview, &existing.LastDirection, &lm, &cr)

	trunc := preview
	if len(trunc) > 120 {
		trunc = trunc[:120]
	}

	if err == nil {
		unreadDelta := 0
		nextStatus := existing.Status
		if direction == "inbound" {
			unreadDelta = 1
			nextStatus = "open"
		} else if nextStatus == "resolved" {
			nextStatus = "awaiting_reply"
		}
		_, _ = s.db.Exec(
			`UPDATE conversations SET
			   contact_name = CASE WHEN ? != '' THEN ? ELSE contact_name END,
			   pool_id = CASE WHEN ? != '' THEN ? ELSE pool_id END,
			   sticky_gateway_id = CASE WHEN ? != '' THEN ? ELSE sticky_gateway_id END,
			   sticky_sim_id = CASE WHEN ? != '' THEN ? ELSE sticky_sim_id END,
			   sticky_sim_slot = CASE WHEN ? > 0 THEN ? ELSE sticky_sim_slot END,
			   campaign_id = CASE WHEN ? != '' THEN ? ELSE campaign_id END,
			   status = ?,
			   unread_count = unread_count + ?,
			   last_message_preview = ?,
			   last_direction = ?,
			   last_message_at = ?
			 WHERE id = ?`,
			contactName, contactName, poolID, poolID, gwID, gwID, simID, simID, simSlot, simSlot, campaignID, campaignID,
			nextStatus, unreadDelta, trunc, direction, now.Format(time.RFC3339Nano), existing.ID,
		)
		existing.Status = nextStatus
		existing.UnreadCount += unreadDelta
		existing.LastMessagePreview = trunc
		existing.LastDirection = direction
		existing.LastMessageAt = now
		return &existing, nil
	}

	st := "awaiting_reply"
	unread := 0
	if direction == "inbound" {
		st = "open"
		unread = 1
	}
	c := &Conversation{
		ID:                 uuid.NewString(),
		PhoneNumber:        norm,
		ContactName:        strings.TrimSpace(contactName),
		PoolID:             poolID,
		StickyGatewayID:    gwID,
		StickySIMID:        simID,
		StickySIMSlot:      simSlot,
		CampaignID:         campaignID,
		Status:             st,
		UnreadCount:        unread,
		LastMessagePreview: trunc,
		LastDirection:      direction,
		LastMessageAt:      now,
		CreatedAt:          now,
	}
	_, err = s.db.Exec(
		`INSERT INTO conversations (id, phone_number, contact_name, pool_id, sticky_gateway_id, sticky_sim_id, sticky_sim_slot, campaign_id, status, unread_count, last_message_preview, last_direction, last_message_at, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		c.ID, c.PhoneNumber, c.ContactName, c.PoolID, c.StickyGatewayID, c.StickySIMID, c.StickySIMSlot, c.CampaignID, c.Status, c.UnreadCount, c.LastMessagePreview, c.LastDirection, now.Format(time.RFC3339Nano), now.Format(time.RFC3339Nano),
	)
	return c, err
}

func (s *Store) GetConversation(id string) (*Conversation, error) {
	var c Conversation
	var lm, cr string
	err := s.db.QueryRow(
		`SELECT id, phone_number, contact_name, pool_id, sticky_gateway_id, sticky_sim_id, sticky_sim_slot, campaign_id, status, unread_count, last_message_preview, last_direction, last_message_at, created_at
		 FROM conversations WHERE id = ?`, id,
	).Scan(&c.ID, &c.PhoneNumber, &c.ContactName, &c.PoolID, &c.StickyGatewayID, &c.StickySIMID, &c.StickySIMSlot, &c.CampaignID, &c.Status, &c.UnreadCount, &c.LastMessagePreview, &c.LastDirection, &lm, &cr)
	if err != nil {
		return nil, err
	}
	c.LastMessageAt, _ = time.Parse(time.RFC3339Nano, lm)
	c.CreatedAt, _ = time.Parse(time.RFC3339Nano, cr)
	return &c, nil
}

func (s *Store) ListConversations(statusFilter string, limit int) ([]Conversation, error) {
	if limit <= 0 || limit > 200 {
		limit = 60
	}
	var rows *sql.Rows
	var err error
	if statusFilter != "" && statusFilter != "all" {
		rows, err = s.db.Query(
			`SELECT id, phone_number, contact_name, pool_id, sticky_gateway_id, sticky_sim_id, sticky_sim_slot, campaign_id, status, unread_count, last_message_preview, last_direction, last_message_at, created_at
			 FROM conversations WHERE status = ? ORDER BY last_message_at DESC LIMIT ?`, statusFilter, limit)
	} else {
		rows, err = s.db.Query(
			`SELECT id, phone_number, contact_name, pool_id, sticky_gateway_id, sticky_sim_id, sticky_sim_slot, campaign_id, status, unread_count, last_message_preview, last_direction, last_message_at, created_at
			 FROM conversations ORDER BY last_message_at DESC LIMIT ?`, limit)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Conversation, 0)
	for rows.Next() {
		var c Conversation
		var lm, cr string
		if err := rows.Scan(&c.ID, &c.PhoneNumber, &c.ContactName, &c.PoolID, &c.StickyGatewayID, &c.StickySIMID, &c.StickySIMSlot, &c.CampaignID, &c.Status, &c.UnreadCount, &c.LastMessagePreview, &c.LastDirection, &lm, &cr); err != nil {
			return nil, err
		}
		c.LastMessageAt, _ = time.Parse(time.RFC3339Nano, lm)
		c.CreatedAt, _ = time.Parse(time.RFC3339Nano, cr)
		out = append(out, c)
	}
	return out, nil
}

func (s *Store) UpdateConversationStatus(id, status string, markRead bool) error {
	if markRead {
		_, err := s.db.Exec(`UPDATE conversations SET status = CASE WHEN ? != '' THEN ? ELSE status END, unread_count = 0 WHERE id = ?`, status, status, id)
		return err
	}
	_, err := s.db.Exec(`UPDATE conversations SET status = ? WHERE id = ?`, status, id)
	return err
}

func (s *Store) InsertMessage(m *SMSMessage) error {
	if m.ID == "" {
		m.ID = uuid.NewString()
	}
	if m.CreatedAt.IsZero() {
		m.CreatedAt = time.Now().UTC()
	}
	if m.MetadataJSON == "" {
		m.MetadataJSON = "{}"
	}
	_, err := s.db.Exec(
		`INSERT INTO messages (id, conversation_id, campaign_id, api_key_id, pool_id, gateway_id, gateway_name, sim_id, sim_slot, subscription_id, carrier_name, direction, mode, to_number, from_number, body, status, delete_after_send, deleted_from_device, delete_note, error_message, retries, webhook_url, metadata_json, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		m.ID, m.ConversationID, m.CampaignID, m.APIKeyID, m.PoolID, m.GatewayID, m.GatewayName, m.SIMID, m.SIMSlot, m.SubscriptionID, m.CarrierName,
		m.Direction, m.Mode, m.ToNumber, m.FromNumber, m.Body, m.Status, boolToInt(m.DeleteAfterSend), boolToInt(m.DeletedFromDevice), m.DeleteNote, m.ErrorMessage, m.Retries, m.WebhookURL, m.MetadataJSON, m.CreatedAt.Format(time.RFC3339Nano),
	)
	if err == nil {
		_, _ = s.db.Exec(`INSERT INTO usage_events (api_key_id, gateway_id, sim_id, mode, direction, status, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			m.APIKeyID, m.GatewayID, m.SIMID, m.Mode, m.Direction, m.Status, m.CreatedAt.Format(time.RFC3339Nano))
	}
	return err
}

func (s *Store) UpdateMessageRouting(id, gwID, gwName, simID string, simSlot, subID int, carrier, status string, retries int) error {
	_, err := s.db.Exec(
		`UPDATE messages SET gateway_id = ?, gateway_name = ?, sim_id = ?, sim_slot = ?, subscription_id = ?, carrier_name = ?, status = ?, retries = ? WHERE id = ?`,
		gwID, gwName, simID, simSlot, subID, carrier, status, retries, id,
	)
	return err
}

func (s *Store) UpdateMessageStatus(id, status, errMsg string, deletedFromDevice bool, deleteNote string) (*SMSMessage, error) {
	now := time.Now().UTC().Format(time.RFC3339Nano)
	switch status {
	case "sent":
		_, _ = s.db.Exec(`UPDATE messages SET status = ?, sent_at = ?, deleted_from_device = CASE WHEN ? = 1 THEN 1 ELSE deleted_from_device END, delete_note = CASE WHEN ? != '' THEN ? ELSE delete_note END WHERE id = ?`,
			status, now, boolToInt(deletedFromDevice), deleteNote, deleteNote, id)
	case "delivered":
		_, _ = s.db.Exec(`UPDATE messages SET status = ?, delivered_at = ?, deleted_from_device = CASE WHEN ? = 1 THEN 1 ELSE deleted_from_device END, delete_note = CASE WHEN ? != '' THEN ? ELSE delete_note END WHERE id = ?`,
			status, now, boolToInt(deletedFromDevice), deleteNote, deleteNote, id)
	default:
		_, _ = s.db.Exec(`UPDATE messages SET status = ?, error_message = ?, deleted_from_device = CASE WHEN ? = 1 THEN 1 ELSE deleted_from_device END, delete_note = CASE WHEN ? != '' THEN ? ELSE delete_note END WHERE id = ?`,
			status, errMsg, boolToInt(deletedFromDevice), deleteNote, deleteNote, id)
	}
	return s.GetMessage(id)
}

func (s *Store) GetMessage(id string) (*SMSMessage, error) {
	var m SMSMessage
	var delAfter, delDev int
	var cr string
	var sa, da sql.NullString
	err := s.db.QueryRow(
		`SELECT id, conversation_id, campaign_id, api_key_id, pool_id, gateway_id, gateway_name, sim_id, sim_slot, subscription_id, carrier_name, direction, mode, to_number, from_number, body, status, delete_after_send, deleted_from_device, delete_note, error_message, retries, webhook_url, metadata_json, created_at, sent_at, delivered_at
		 FROM messages WHERE id = ?`, id,
	).Scan(&m.ID, &m.ConversationID, &m.CampaignID, &m.APIKeyID, &m.PoolID, &m.GatewayID, &m.GatewayName, &m.SIMID, &m.SIMSlot, &m.SubscriptionID, &m.CarrierName, &m.Direction, &m.Mode, &m.ToNumber, &m.FromNumber, &m.Body, &m.Status, &delAfter, &delDev, &m.DeleteNote, &m.ErrorMessage, &m.Retries, &m.WebhookURL, &m.MetadataJSON, &cr, &sa, &da)
	if err != nil {
		return nil, err
	}
	m.DeleteAfterSend, m.DeletedFromDevice = delAfter == 1, delDev == 1
	m.CreatedAt, _ = time.Parse(time.RFC3339Nano, cr)
	if sa.Valid && sa.String != "" {
		t, _ := time.Parse(time.RFC3339Nano, sa.String)
		m.SentAt = &t
	}
	if da.Valid && da.String != "" {
		t, _ := time.Parse(time.RFC3339Nano, da.String)
		m.DeliveredAt = &t
	}
	return &m, nil
}

func (s *Store) ListMessages(convID, modeFilter string, limit int) ([]SMSMessage, error) {
	if limit <= 0 || limit > 300 {
		limit = 100
	}
	var rows *sql.Rows
	var err error
	if convID != "" {
		rows, err = s.db.Query(
			`SELECT id, conversation_id, campaign_id, api_key_id, pool_id, gateway_id, gateway_name, sim_id, sim_slot, subscription_id, carrier_name, direction, mode, to_number, from_number, body, status, delete_after_send, deleted_from_device, delete_note, error_message, retries, webhook_url, metadata_json, created_at, sent_at, delivered_at
			 FROM messages WHERE conversation_id = ? ORDER BY created_at ASC LIMIT ?`, convID, limit)
	} else if modeFilter != "" && modeFilter != "all" {
		rows, err = s.db.Query(
			`SELECT id, conversation_id, campaign_id, api_key_id, pool_id, gateway_id, gateway_name, sim_id, sim_slot, subscription_id, carrier_name, direction, mode, to_number, from_number, body, status, delete_after_send, deleted_from_device, delete_note, error_message, retries, webhook_url, metadata_json, created_at, sent_at, delivered_at
			 FROM messages WHERE mode = ? ORDER BY created_at DESC LIMIT ?`, modeFilter, limit)
	} else {
		rows, err = s.db.Query(
			`SELECT id, conversation_id, campaign_id, api_key_id, pool_id, gateway_id, gateway_name, sim_id, sim_slot, subscription_id, carrier_name, direction, mode, to_number, from_number, body, status, delete_after_send, deleted_from_device, delete_note, error_message, retries, webhook_url, metadata_json, created_at, sent_at, delivered_at
			 FROM messages ORDER BY created_at DESC LIMIT ?`, limit)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]SMSMessage, 0)
	for rows.Next() {
		var m SMSMessage
		var delAfter, delDev int
		var cr string
		var sa, da sql.NullString
		if err := rows.Scan(&m.ID, &m.ConversationID, &m.CampaignID, &m.APIKeyID, &m.PoolID, &m.GatewayID, &m.GatewayName, &m.SIMID, &m.SIMSlot, &m.SubscriptionID, &m.CarrierName, &m.Direction, &m.Mode, &m.ToNumber, &m.FromNumber, &m.Body, &m.Status, &delAfter, &delDev, &m.DeleteNote, &m.ErrorMessage, &m.Retries, &m.WebhookURL, &m.MetadataJSON, &cr, &sa, &da); err != nil {
			return nil, err
		}
		m.DeleteAfterSend, m.DeletedFromDevice = delAfter == 1, delDev == 1
		m.CreatedAt, _ = time.Parse(time.RFC3339Nano, cr)
		if sa.Valid && sa.String != "" {
			t, _ := time.Parse(time.RFC3339Nano, sa.String)
			m.SentAt = &t
		}
		if da.Valid && da.String != "" {
			t, _ := time.Parse(time.RFC3339Nano, da.String)
			m.DeliveredAt = &t
		}
		out = append(out, m)
	}
	return out, nil
}

func (s *Store) CreateCampaign(c *Campaign) error {
	c.ID = uuid.NewString()
	now := time.Now().UTC()
	c.CreatedAt = now
	c.UpdatedAt = now
	if c.Status == "" {
		c.Status = "running"
	}
	_, err := s.db.Exec(
		`INSERT INTO campaigns (id, name, api_key_id, pool_id, mode, strategy, template, delete_after_send, track_conversation, jitter_min_ms, jitter_max_ms, webhook_url, status, total_count, opted_out_skipped, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		c.ID, c.Name, c.APIKeyID, c.PoolID, c.Mode, c.Strategy, c.Template, boolToInt(c.DeleteAfterSend), boolToInt(c.TrackConversation),
		c.JitterMinMs, c.JitterMaxMs, c.WebhookURL, c.Status, c.TotalCount, c.OptedOutSkipped, now.Format(time.RFC3339Nano), now.Format(time.RFC3339Nano),
	)
	return err
}

func (s *Store) UpdateCampaignStats(id string) {
	var sent, deliv, fail int
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM messages WHERE campaign_id = ? AND status IN ('sent','delivered')`, id).Scan(&sent)
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM messages WHERE campaign_id = ? AND status = 'delivered'`, id).Scan(&deliv)
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM messages WHERE campaign_id = ? AND status = 'failed'`, id).Scan(&fail)
	_, _ = s.db.Exec(`UPDATE campaigns SET sent_count = ?, delivered_count = ?, failed_count = ?, updated_at = ? WHERE id = ?`,
		sent, deliv, fail, time.Now().UTC().Format(time.RFC3339Nano), id)
}

func (s *Store) IncrementCampaignReplies(id string) {
	if id == "" {
		return
	}
	_, _ = s.db.Exec(`UPDATE campaigns SET replied_count = replied_count + 1, updated_at = ? WHERE id = ?`, time.Now().UTC().Format(time.RFC3339Nano), id)
}

func (s *Store) SetCampaignStatus(id, status string) error {
	_, err := s.db.Exec(`UPDATE campaigns SET status = ?, updated_at = ? WHERE id = ?`, status, time.Now().UTC().Format(time.RFC3339Nano), id)
	return err
}

func (s *Store) GetCampaign(id string) (*Campaign, error) {
	var c Campaign
	var delA, trk int
	var cr, up string
	err := s.db.QueryRow(
		`SELECT id, name, api_key_id, pool_id, mode, strategy, template, delete_after_send, track_conversation, jitter_min_ms, jitter_max_ms, webhook_url, status, total_count, sent_count, delivered_count, failed_count, opted_out_skipped, replied_count, created_at, updated_at
		 FROM campaigns WHERE id = ?`, id,
	).Scan(&c.ID, &c.Name, &c.APIKeyID, &c.PoolID, &c.Mode, &c.Strategy, &c.Template, &delA, &trk, &c.JitterMinMs, &c.JitterMaxMs, &c.WebhookURL, &c.Status, &c.TotalCount, &c.SentCount, &c.DeliveredCount, &c.FailedCount, &c.OptedOutSkipped, &c.RepliedCount, &cr, &up)
	if err != nil {
		return nil, err
	}
	c.DeleteAfterSend, c.TrackConversation = delA == 1, trk == 1
	c.CreatedAt, _ = time.Parse(time.RFC3339Nano, cr)
	c.UpdatedAt, _ = time.Parse(time.RFC3339Nano, up)
	return &c, nil
}

func (s *Store) ListCampaigns() ([]Campaign, error) {
	rows, err := s.db.Query(
		`SELECT id, name, api_key_id, pool_id, mode, strategy, template, delete_after_send, track_conversation, jitter_min_ms, jitter_max_ms, webhook_url, status, total_count, sent_count, delivered_count, failed_count, opted_out_skipped, replied_count, created_at, updated_at
		 FROM campaigns ORDER BY created_at DESC LIMIT 60`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Campaign, 0)
	for rows.Next() {
		var c Campaign
		var delA, trk int
		var cr, up string
		if err := rows.Scan(&c.ID, &c.Name, &c.APIKeyID, &c.PoolID, &c.Mode, &c.Strategy, &c.Template, &delA, &trk, &c.JitterMinMs, &c.JitterMaxMs, &c.WebhookURL, &c.Status, &c.TotalCount, &c.SentCount, &c.DeliveredCount, &c.FailedCount, &c.OptedOutSkipped, &c.RepliedCount, &cr, &up); err != nil {
			return nil, err
		}
		c.DeleteAfterSend, c.TrackConversation = delA == 1, trk == 1
		c.CreatedAt, _ = time.Parse(time.RFC3339Nano, cr)
		c.UpdatedAt, _ = time.Parse(time.RFC3339Nano, up)
		out = append(out, c)
	}
	return out, nil
}

func (s *Store) CreateOTPChallenge(ch *OTPChallenge) error {
	ch.ID = uuid.NewString()
	ch.CreatedAt = time.Now().UTC()
	if ch.MaxAttempts <= 0 {
		ch.MaxAttempts = 5
	}
	_, err := s.db.Exec(
		`INSERT INTO otp_verifications (id, api_key_id, phone_number, message_id, code_hash, attempts, max_attempts, expires_at, created_at) VALUES (?, ?, ?, ?, ?, 0, ?, ?, ?)`,
		ch.ID, ch.APIKeyID, NormalizePhone(ch.PhoneNumber), ch.MessageID, ch.CodeHash, ch.MaxAttempts, ch.ExpiresAt.UTC().Format(time.RFC3339Nano), ch.CreatedAt.Format(time.RFC3339Nano),
	)
	return err
}

func (s *Store) VerifyOTPChallenge(phone, challengeID, codeHash string) (*OTPChallenge, error) {
	var ch OTPChallenge
	var exp, cr string
	var ver sql.NullString
	var err error
	if challengeID != "" {
		err = s.db.QueryRow(
			`SELECT id, api_key_id, phone_number, message_id, code_hash, attempts, max_attempts, expires_at, verified_at, created_at
			 FROM otp_verifications WHERE id = ?`, challengeID,
		).Scan(&ch.ID, &ch.APIKeyID, &ch.PhoneNumber, &ch.MessageID, &ch.CodeHash, &ch.Attempts, &ch.MaxAttempts, &exp, &ver, &cr)
	} else {
		err = s.db.QueryRow(
			`SELECT id, api_key_id, phone_number, message_id, code_hash, attempts, max_attempts, expires_at, verified_at, created_at
			 FROM otp_verifications WHERE phone_number = ? AND verified_at IS NULL ORDER BY created_at DESC LIMIT 1`, NormalizePhone(phone),
		).Scan(&ch.ID, &ch.APIKeyID, &ch.PhoneNumber, &ch.MessageID, &ch.CodeHash, &ch.Attempts, &ch.MaxAttempts, &exp, &ver, &cr)
	}
	if err != nil {
		return nil, errors.New("OTP challenge not found or already verified")
	}
	ch.ExpiresAt, _ = time.Parse(time.RFC3339Nano, exp)
	ch.CreatedAt, _ = time.Parse(time.RFC3339Nano, cr)
	if ver.Valid && ver.String != "" {
		return nil, errors.New("OTP challenge already verified")
	}
	if ch.Attempts >= ch.MaxAttempts {
		return nil, errors.New("maximum OTP verification attempts exceeded")
	}
	if time.Now().UTC().After(ch.ExpiresAt) {
		return nil, errors.New("OTP code expired")
	}
	if ch.CodeHash != codeHash {
		_, _ = s.db.Exec(`UPDATE otp_verifications SET attempts = attempts + 1 WHERE id = ?`, ch.ID)
		return nil, errors.New("invalid OTP code")
	}
	now := time.Now().UTC()
	_, _ = s.db.Exec(`UPDATE otp_verifications SET verified_at = ? WHERE id = ?`, now.Format(time.RFC3339Nano), ch.ID)
	ch.VerifiedAt = &now
	return &ch, nil
}

func (s *Store) CreateWebhook(w *Webhook) error {
	w.ID = uuid.NewString()
	w.CreatedAt = time.Now().UTC()
	w.Active = true
	if len(w.Events) == 0 {
		w.Events = []string{"sms.sent", "sms.delivered", "sms.failed", "sms.received", "opt_out.detected"}
	}
	evB, _ := json.Marshal(w.Events)
	_, err := s.db.Exec(
		`INSERT INTO webhooks (id, name, url, secret_enc, events_json, active, created_at) VALUES (?, ?, ?, ?, ?, 1, ?)`,
		w.ID, w.Name, w.URL, w.SecretEnc, string(evB), w.CreatedAt.Format(time.RFC3339Nano),
	)
	return err
}

func (s *Store) ListWebhooks() ([]Webhook, error) {
	rows, err := s.db.Query(`SELECT id, name, url, secret_enc, events_json, active, last_status, created_at FROM webhooks ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Webhook, 0)
	for rows.Next() {
		var w Webhook
		var evJSON string
		var act int
		var cr string
		if err := rows.Scan(&w.ID, &w.Name, &w.URL, &w.SecretEnc, &evJSON, &act, &w.LastStatus, &cr); err != nil {
			return nil, err
		}
		w.Active = act == 1
		_ = json.Unmarshal([]byte(evJSON), &w.Events)
		w.CreatedAt, _ = time.Parse(time.RFC3339Nano, cr)
		out = append(out, w)
	}
	return out, nil
}

func (s *Store) UpdateWebhookStatus(id, status string) {
	_, _ = s.db.Exec(`UPDATE webhooks SET last_status = ? WHERE id = ?`, status, id)
}

func (s *Store) DeleteWebhook(id string) error {
	_, err := s.db.Exec(`DELETE FROM webhooks WHERE id = ?`, id)
	return err
}

func (s *Store) GetAnalyticsSummary() map[string]any {
	now := time.Now().UTC()
	dayAgo := now.Add(-24 * time.Hour).Format(time.RFC3339Nano)
	hourAgo := now.Add(-1 * time.Hour).Format(time.RFC3339Nano)
	var totalOut, totalIn, sent24h, deliv24h, fail24h, otp24h, mkt24h, lastHr, unreadConv, supCount int
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM messages WHERE direction = 'outbound'`).Scan(&totalOut)
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM messages WHERE direction = 'inbound'`).Scan(&totalIn)
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM messages WHERE direction = 'outbound' AND status IN ('sent','delivered') AND created_at >= ?`, dayAgo).Scan(&sent24h)
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM messages WHERE direction = 'outbound' AND status = 'delivered' AND created_at >= ?`, dayAgo).Scan(&deliv24h)
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM messages WHERE direction = 'outbound' AND status = 'failed' AND created_at >= ?`, dayAgo).Scan(&fail24h)
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM messages WHERE direction = 'outbound' AND mode = 'otp' AND created_at >= ?`, dayAgo).Scan(&otp24h)
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM messages WHERE direction = 'outbound' AND mode = 'marketing' AND created_at >= ?`, dayAgo).Scan(&mkt24h)
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM messages WHERE direction = 'outbound' AND created_at >= ?`, hourAgo).Scan(&lastHr)
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM conversations WHERE unread_count > 0`).Scan(&unreadConv)
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM suppression_list`).Scan(&supCount)
	return map[string]any{
		"total_outbound":       totalOut,
		"total_inbound":        totalIn,
		"sent_24h":             sent24h,
		"delivered_24h":        deliv24h,
		"failed_24h":           fail24h,
		"otp_24h":              otp24h,
		"marketing_24h":        mkt24h,
		"sent_last_hour":       lastHr,
		"unread_conversations": unreadConv,
		"suppressed_numbers":   supCount,
	}
}
