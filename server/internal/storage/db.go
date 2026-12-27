package storage

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/TheHackitect/tsl-telephony/server/internal/security"
	_ "modernc.org/sqlite"
)

type Store struct {
	db      *sql.DB
	dbPath  string
	dataDir string
	auditMu sync.Mutex
}

func Open(dataDir string) (*Store, error) {
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Join(dataDir, "backups"), 0o700); err != nil {
		return nil, err
	}
	dbPath := filepath.Join(dataDir, "telephony.db")
	dsn := fmt.Sprintf("file:%s?_pragma=journal_mode(WAL)&_pragma=foreign_keys(ON)&_pragma=busy_timeout(5000)&_pragma=synchronous(NORMAL)", dbPath)
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if err := db.Ping(); err != nil {
		_ = db.Close()
		return nil, err
	}
	s := &Store{db: db, dbPath: dbPath, dataDir: dataDir}
	if err := s.migrate(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error {
	if s.db != nil {
		return s.db.Close()
	}
	return nil
}

func (s *Store) migrate() error {
	schema := `
CREATE TABLE IF NOT EXISTS users (
	id TEXT PRIMARY KEY,
	email TEXT NOT NULL UNIQUE,
	name TEXT NOT NULL,
	password_hash TEXT NOT NULL,
	role TEXT NOT NULL DEFAULT 'viewer',
	mfa_enabled INTEGER NOT NULL DEFAULT 0,
	active INTEGER NOT NULL DEFAULT 1,
	created_at DATETIME NOT NULL,
	last_login_at DATETIME
);

CREATE TABLE IF NOT EXISTS refresh_tokens (
	id TEXT PRIMARY KEY,
	user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	token_hash TEXT NOT NULL UNIQUE,
	user_agent TEXT NOT NULL DEFAULT '',
	ip TEXT NOT NULL DEFAULT '',
	expires_at DATETIME NOT NULL,
	revoked_at DATETIME,
	created_at DATETIME NOT NULL
);

CREATE TABLE IF NOT EXISTS otp_codes (
	id TEXT PRIMARY KEY,
	user_id TEXT NOT NULL,
	email TEXT NOT NULL,
	purpose TEXT NOT NULL,
	code_hash TEXT NOT NULL,
	attempts INTEGER NOT NULL DEFAULT 0,
	expires_at DATETIME NOT NULL,
	used_at DATETIME,
	created_at DATETIME NOT NULL
);

CREATE TABLE IF NOT EXISTS pools (
	id TEXT PRIMARY KEY,
	name TEXT NOT NULL UNIQUE,
	slug TEXT NOT NULL UNIQUE,
	description TEXT NOT NULL DEFAULT '',
	default_strategy TEXT NOT NULL DEFAULT 'random',
	default_jitter_min_ms INTEGER NOT NULL DEFAULT 2500,
	default_jitter_max_ms INTEGER NOT NULL DEFAULT 6500,
	default_hourly_sim_cap INTEGER NOT NULL DEFAULT 40,
	default_daily_sim_cap INTEGER NOT NULL DEFAULT 250,
	created_at DATETIME NOT NULL
);

CREATE TABLE IF NOT EXISTS gateway_tokens (
	token TEXT PRIMARY KEY,
	label TEXT NOT NULL DEFAULT '',
	pool_id TEXT NOT NULL DEFAULT '',
	max_uses INTEGER NOT NULL DEFAULT 1,
	uses INTEGER NOT NULL DEFAULT 0,
	created_by TEXT NOT NULL,
	expires_at DATETIME NOT NULL,
	revoked INTEGER NOT NULL DEFAULT 0,
	created_at DATETIME NOT NULL
);

CREATE TABLE IF NOT EXISTS gateways (
	id TEXT PRIMARY KEY,
	name TEXT NOT NULL,
	pool_id TEXT NOT NULL DEFAULT '',
	manufacturer TEXT NOT NULL DEFAULT '',
	model TEXT NOT NULL DEFAULT '',
	os_version TEXT NOT NULL DEFAULT '',
	app_version TEXT NOT NULL DEFAULT '',
	root_status TEXT NOT NULL DEFAULT 'unrooted',
	is_default_sms_app INTEGER NOT NULL DEFAULT 0,
	battery_pct INTEGER NOT NULL DEFAULT -1,
	charging INTEGER NOT NULL DEFAULT 0,
	network_type TEXT NOT NULL DEFAULT '',
	secret_enc TEXT NOT NULL,
	active INTEGER NOT NULL DEFAULT 1,
	revoked INTEGER NOT NULL DEFAULT 0,
	last_ip TEXT NOT NULL DEFAULT '',
	last_seen_at DATETIME,
	enrolled_at DATETIME NOT NULL
);

CREATE TABLE IF NOT EXISTS gateway_sims (
	id TEXT PRIMARY KEY,
	gateway_id TEXT NOT NULL REFERENCES gateways(id) ON DELETE CASCADE,
	slot_index INTEGER NOT NULL,
	subscription_id INTEGER NOT NULL DEFAULT -1,
	carrier_name TEXT NOT NULL DEFAULT '',
	phone_number TEXT NOT NULL DEFAULT '',
	mcc TEXT NOT NULL DEFAULT '',
	mnc TEXT NOT NULL DEFAULT '',
	signal_dbm INTEGER NOT NULL DEFAULT 0,
	enabled INTEGER NOT NULL DEFAULT 1,
	hourly_limit INTEGER NOT NULL DEFAULT 40,
	daily_limit INTEGER NOT NULL DEFAULT 250,
	hourly_sent INTEGER NOT NULL DEFAULT 0,
	daily_sent INTEGER NOT NULL DEFAULT 0,
	last_sent_at DATETIME,
	cooldown_until DATETIME,
	updated_at DATETIME NOT NULL,
	UNIQUE(gateway_id, slot_index)
);

CREATE TABLE IF NOT EXISTS api_keys (
	id TEXT PRIMARY KEY,
	name TEXT NOT NULL,
	key_prefix TEXT NOT NULL,
	key_hash TEXT NOT NULL UNIQUE,
	scopes_json TEXT NOT NULL DEFAULT '["sms:send","otp:manage","bulk:send","conversations:read","conversations:reply","devices:read"]',
	pool_id TEXT NOT NULL DEFAULT '',
	rate_limit_rpm INTEGER NOT NULL DEFAULT 60,
	hourly_limit INTEGER NOT NULL DEFAULT 300,
	daily_limit INTEGER NOT NULL DEFAULT 3000,
	monthly_quota INTEGER NOT NULL DEFAULT 50000,
	used_today INTEGER NOT NULL DEFAULT 0,
	used_month INTEGER NOT NULL DEFAULT 0,
	ip_allowlist TEXT NOT NULL DEFAULT '',
	active INTEGER NOT NULL DEFAULT 1,
	created_by TEXT NOT NULL,
	expires_at DATETIME,
	last_used_at DATETIME,
	created_at DATETIME NOT NULL
);

CREATE TABLE IF NOT EXISTS campaigns (
	id TEXT PRIMARY KEY,
	name TEXT NOT NULL,
	api_key_id TEXT NOT NULL DEFAULT '',
	pool_id TEXT NOT NULL DEFAULT '',
	mode TEXT NOT NULL DEFAULT 'marketing',
	strategy TEXT NOT NULL DEFAULT 'random',
	template TEXT NOT NULL DEFAULT '',
	delete_after_send INTEGER NOT NULL DEFAULT 0,
	track_conversation INTEGER NOT NULL DEFAULT 1,
	jitter_min_ms INTEGER NOT NULL DEFAULT 2500,
	jitter_max_ms INTEGER NOT NULL DEFAULT 6500,
	webhook_url TEXT NOT NULL DEFAULT '',
	status TEXT NOT NULL DEFAULT 'running',
	total_count INTEGER NOT NULL DEFAULT 0,
	sent_count INTEGER NOT NULL DEFAULT 0,
	delivered_count INTEGER NOT NULL DEFAULT 0,
	failed_count INTEGER NOT NULL DEFAULT 0,
	opted_out_skipped INTEGER NOT NULL DEFAULT 0,
	replied_count INTEGER NOT NULL DEFAULT 0,
	created_at DATETIME NOT NULL,
	updated_at DATETIME NOT NULL
);

CREATE TABLE IF NOT EXISTS conversations (
	id TEXT PRIMARY KEY,
	phone_number TEXT NOT NULL UNIQUE,
	contact_name TEXT NOT NULL DEFAULT '',
	pool_id TEXT NOT NULL DEFAULT '',
	sticky_gateway_id TEXT NOT NULL DEFAULT '',
	sticky_sim_id TEXT NOT NULL DEFAULT '',
	sticky_sim_slot INTEGER NOT NULL DEFAULT 1,
	campaign_id TEXT NOT NULL DEFAULT '',
	status TEXT NOT NULL DEFAULT 'open',
	unread_count INTEGER NOT NULL DEFAULT 0,
	last_message_preview TEXT NOT NULL DEFAULT '',
	last_direction TEXT NOT NULL DEFAULT 'outbound',
	last_message_at DATETIME NOT NULL,
	created_at DATETIME NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_conv_last_msg ON conversations(last_message_at DESC);

CREATE TABLE IF NOT EXISTS messages (
	id TEXT PRIMARY KEY,
	conversation_id TEXT NOT NULL DEFAULT '',
	campaign_id TEXT NOT NULL DEFAULT '',
	api_key_id TEXT NOT NULL DEFAULT '',
	pool_id TEXT NOT NULL DEFAULT '',
	gateway_id TEXT NOT NULL DEFAULT '',
	gateway_name TEXT NOT NULL DEFAULT '',
	sim_id TEXT NOT NULL DEFAULT '',
	sim_slot INTEGER NOT NULL DEFAULT 0,
	subscription_id INTEGER NOT NULL DEFAULT -1,
	carrier_name TEXT NOT NULL DEFAULT '',
	direction TEXT NOT NULL DEFAULT 'outbound',
	mode TEXT NOT NULL DEFAULT 'transactional',
	to_number TEXT NOT NULL,
	from_number TEXT NOT NULL DEFAULT '',
	body TEXT NOT NULL,
	status TEXT NOT NULL DEFAULT 'queued',
	delete_after_send INTEGER NOT NULL DEFAULT 0,
	deleted_from_device INTEGER NOT NULL DEFAULT 0,
	delete_note TEXT NOT NULL DEFAULT '',
	error_message TEXT NOT NULL DEFAULT '',
	retries INTEGER NOT NULL DEFAULT 0,
	webhook_url TEXT NOT NULL DEFAULT '',
	metadata_json TEXT NOT NULL DEFAULT '{}',
	created_at DATETIME NOT NULL,
	sent_at DATETIME,
	delivered_at DATETIME
);
CREATE INDEX IF NOT EXISTS idx_messages_created ON messages(created_at DESC);
CREATE INDEX IF NOT EXISTS idx_messages_conv ON messages(conversation_id, created_at ASC);
CREATE INDEX IF NOT EXISTS idx_messages_camp ON messages(campaign_id, status);

CREATE TABLE IF NOT EXISTS otp_verifications (
	id TEXT PRIMARY KEY,
	api_key_id TEXT NOT NULL DEFAULT '',
	phone_number TEXT NOT NULL,
	message_id TEXT NOT NULL DEFAULT '',
	code_hash TEXT NOT NULL,
	attempts INTEGER NOT NULL DEFAULT 0,
	max_attempts INTEGER NOT NULL DEFAULT 5,
	expires_at DATETIME NOT NULL,
	verified_at DATETIME,
	created_at DATETIME NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_otp_ver_phone ON otp_verifications(phone_number, created_at DESC);

CREATE TABLE IF NOT EXISTS suppression_list (
	phone_number TEXT PRIMARY KEY,
	reason TEXT NOT NULL DEFAULT 'opt_out',
	source TEXT NOT NULL DEFAULT 'inbound_stop',
	created_at DATETIME NOT NULL
);

CREATE TABLE IF NOT EXISTS webhooks (
	id TEXT PRIMARY KEY,
	name TEXT NOT NULL,
	url TEXT NOT NULL,
	secret_enc TEXT NOT NULL DEFAULT '',
	events_json TEXT NOT NULL DEFAULT '["sms.sent","sms.delivered","sms.failed","sms.received","opt_out.detected"]',
	active INTEGER NOT NULL DEFAULT 1,
	last_status TEXT NOT NULL DEFAULT '',
	created_at DATETIME NOT NULL
);

CREATE TABLE IF NOT EXISTS usage_events (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	api_key_id TEXT NOT NULL DEFAULT '',
	gateway_id TEXT NOT NULL DEFAULT '',
	sim_id TEXT NOT NULL DEFAULT '',
	mode TEXT NOT NULL DEFAULT '',
	direction TEXT NOT NULL DEFAULT 'outbound',
	status TEXT NOT NULL DEFAULT 'sent',
	created_at DATETIME NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_usage_time ON usage_events(created_at DESC);

CREATE TABLE IF NOT EXISTS audit_logs (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	prev_hash TEXT NOT NULL,
	entry_hash TEXT NOT NULL,
	actor_id TEXT NOT NULL,
	actor_email TEXT NOT NULL,
	actor_role TEXT NOT NULL,
	action TEXT NOT NULL,
	target_type TEXT NOT NULL,
	target_id TEXT NOT NULL,
	ip TEXT NOT NULL,
	metadata_json TEXT NOT NULL DEFAULT '{}',
	created_at DATETIME NOT NULL
);

CREATE TABLE IF NOT EXISTS settings (
	key TEXT PRIMARY KEY,
	value TEXT NOT NULL,
	updated_at DATETIME NOT NULL
);
`
	if _, err := s.db.Exec(schema); err != nil {
		return err
	}
	// Ensure default pools exist
	_, _ = s.CreatePool("Primary Pool", "default", "Default multi-phone SMS gateway pool", "random", 2500, 6500, 40, 250)
	return nil
}

func (s *Store) AppendAudit(actorID, actorEmail, actorRole, action, targetType, targetID, ip string, metadata any) error {
	s.auditMu.Lock()
	defer s.auditMu.Unlock()
	metaBytes := []byte("{}")
	if metadata != nil {
		if b, err := json.Marshal(metadata); err == nil {
			metaBytes = b
		}
	}
	var prevHash string
	err := s.db.QueryRow(`SELECT entry_hash FROM audit_logs ORDER BY id DESC LIMIT 1`).Scan(&prevHash)
	if err != nil {
		prevHash = "GENESIS"
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	raw := fmt.Sprintf("%s|%s|%s|%s|%s|%s|%s|%s", prevHash, actorID, actorEmail, action, targetType, targetID, string(metaBytes), now)
	entryHash := security.SHA256Hex([]byte(raw))
	_, err = s.db.Exec(
		`INSERT INTO audit_logs (prev_hash, entry_hash, actor_id, actor_email, actor_role, action, target_type, target_id, ip, metadata_json, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		prevHash, entryHash, actorID, actorEmail, actorRole, action, targetType, targetID, ip, string(metaBytes), now,
	)
	return err
}

func (s *Store) ListAuditLogs(limit int) ([]AuditLog, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := s.db.Query(`SELECT id, prev_hash, entry_hash, actor_id, actor_email, actor_role, action, target_type, target_id, ip, metadata_json, created_at FROM audit_logs ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]AuditLog, 0)
	for rows.Next() {
		var a AuditLog
		var ts string
		if err := rows.Scan(&a.ID, &a.PrevHash, &a.EntryHash, &a.ActorID, &a.ActorEmail, &a.ActorRole, &a.Action, &a.TargetType, &a.TargetID, &a.IP, &a.MetadataJSON, &ts); err != nil {
			return nil, err
		}
		a.CreatedAt, _ = time.Parse(time.RFC3339Nano, ts)
		out = append(out, a)
	}
	return out, nil
}

func (s *Store) VerifyAuditChain() (bool, int, error) {
	rows, err := s.db.Query(`SELECT prev_hash, entry_hash, actor_id, actor_email, action, target_type, target_id, metadata_json, created_at FROM audit_logs ORDER BY id ASC`)
	if err != nil {
		return false, 0, err
	}
	defer rows.Close()
	expectedPrev := "GENESIS"
	count := 0
	for rows.Next() {
		var prev, hash, aid, email, action, tt, tid, meta, ts string
		if err := rows.Scan(&prev, &hash, &aid, &email, &action, &tt, &tid, &meta, &ts); err != nil {
			return false, count, err
		}
		if prev != expectedPrev {
			return false, count, nil
		}
		raw := fmt.Sprintf("%s|%s|%s|%s|%s|%s|%s|%s", prev, aid, email, action, tt, tid, meta, ts)
		if security.SHA256Hex([]byte(raw)) != hash {
			return false, count, nil
		}
		expectedPrev = hash
		count++
	}
	return true, count, nil
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
