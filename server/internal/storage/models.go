package storage

import "time"

type User struct {
	ID           string     `json:"id"`
	Email        string     `json:"email"`
	Name         string     `json:"name"`
	PasswordHash string     `json:"-"`
	Role         string     `json:"role"` // super_admin | admin | developer | viewer
	MFAEnabled   bool       `json:"mfa_enabled"`
	Active       bool       `json:"active"`
	CreatedAt    time.Time  `json:"created_at"`
	LastLoginAt  *time.Time `json:"last_login_at,omitempty"`
}

type Pool struct {
	ID                  string    `json:"id"`
	Name                string    `json:"name"`
	Slug                string    `json:"slug"`
	Description         string    `json:"description"`
	DefaultStrategy     string    `json:"default_strategy"` // random | round_robin | least_used | carrier_match
	DefaultJitterMinMs  int       `json:"default_jitter_min_ms"`
	DefaultJitterMaxMs  int       `json:"default_jitter_max_ms"`
	DefaultHourlySimCap int       `json:"default_hourly_sim_cap"`
	DefaultDailySimCap  int       `json:"default_daily_sim_cap"`
	ActiveGateways      int       `json:"active_gateways"`
	TotalGateways       int       `json:"total_gateways"`
	CreatedAt           time.Time `json:"created_at"`
}

type GatewayToken struct {
	Token     string    `json:"token"`
	Label     string    `json:"label"`
	PoolID    string    `json:"pool_id"`
	MaxUses   int       `json:"max_uses"`
	Uses      int       `json:"uses"`
	CreatedBy string    `json:"created_by"`
	ExpiresAt time.Time `json:"expires_at"`
	Revoked   bool      `json:"revoked"`
	CreatedAt time.Time `json:"created_at"`
}

type GatewaySIM struct {
	ID             string     `json:"id"`
	GatewayID      string     `json:"gateway_id"`
	SlotIndex      int        `json:"slot_index"` // 1 or 2
	SubscriptionID int        `json:"subscription_id"`
	CarrierName    string     `json:"carrier_name"`
	PhoneNumber    string     `json:"phone_number"`
	MCC            string     `json:"mcc"`
	MNC            string     `json:"mnc"`
	SignalDBM      int        `json:"signal_dbm"`
	Enabled        bool       `json:"enabled"`
	HourlyLimit    int        `json:"hourly_limit"`
	DailyLimit     int        `json:"daily_limit"`
	HourlySent     int        `json:"hourly_sent"`
	DailySent      int        `json:"daily_sent"`
	LastSentAt     *time.Time `json:"last_sent_at,omitempty"`
	CooldownUntil  *time.Time `json:"cooldown_until,omitempty"`
	UpdatedAt      time.Time  `json:"updated_at"`
}

type Gateway struct {
	ID              string       `json:"id"`
	Name            string       `json:"name"`
	PoolID          string       `json:"pool_id"`
	Manufacturer    string       `json:"manufacturer"`
	Model           string       `json:"model"`
	OSVersion       string       `json:"os_version"`
	AppVersion      string       `json:"app_version"`
	RootStatus      string       `json:"root_status"` // rooted | unrooted
	IsDefaultSmsApp bool         `json:"is_default_sms_app"`
	BatteryPct      int          `json:"battery_pct"`
	Charging        bool         `json:"charging"`
	NetworkType     string       `json:"network_type"`
	SecretEnc       string       `json:"-"`
	Active          bool         `json:"active"`
	Revoked         bool         `json:"revoked"`
	Online          bool         `json:"online"`
	LastIP          string       `json:"last_ip"`
	LastSeenAt      *time.Time   `json:"last_seen_at,omitempty"`
	EnrolledAt      time.Time    `json:"enrolled_at"`
	SIMs            []GatewaySIM `json:"sims"`
}

type APIKey struct {
	ID           string     `json:"id"`
	Name         string     `json:"name"`
	KeyPrefix    string     `json:"key_prefix"`
	KeyHash      string     `json:"-"`
	Scopes       []string   `json:"scopes"`
	PoolID       string     `json:"pool_id"`
	RateLimitRPM int        `json:"rate_limit_rpm"`
	HourlyLimit  int        `json:"hourly_limit"`
	DailyLimit   int        `json:"daily_limit"`
	MonthlyQuota int        `json:"monthly_quota"`
	UsedToday    int        `json:"used_today"`
	UsedMonth    int        `json:"used_month"`
	IPAllowlist  string     `json:"ip_allowlist"`
	Active       bool       `json:"active"`
	CreatedBy    string     `json:"created_by"`
	ExpiresAt    *time.Time `json:"expires_at,omitempty"`
	LastUsedAt   *time.Time `json:"last_used_at,omitempty"`
	CreatedAt    time.Time  `json:"created_at"`
}

type Campaign struct {
	ID                string    `json:"id"`
	Name              string    `json:"name"`
	APIKeyID          string    `json:"api_key_id"`
	PoolID            string    `json:"pool_id"`
	Mode              string    `json:"mode"` // marketing | transactional | conversation
	Strategy          string    `json:"strategy"`
	Template          string    `json:"template"`
	DeleteAfterSend   bool      `json:"delete_after_send"`
	TrackConversation bool      `json:"track_conversation"`
	JitterMinMs       int       `json:"jitter_min_ms"`
	JitterMaxMs       int       `json:"jitter_max_ms"`
	WebhookURL        string    `json:"webhook_url"`
	Status            string    `json:"status"` // running | paused | completed | cancelled
	TotalCount        int       `json:"total_count"`
	SentCount         int       `json:"sent_count"`
	DeliveredCount    int       `json:"delivered_count"`
	FailedCount       int       `json:"failed_count"`
	OptedOutSkipped   int       `json:"opted_out_skipped"`
	RepliedCount      int       `json:"replied_count"`
	CreatedAt         time.Time `json:"created_at"`
	UpdatedAt         time.Time `json:"updated_at"`
}

type Conversation struct {
	ID                 string    `json:"id"`
	PhoneNumber        string    `json:"phone_number"`
	ContactName        string    `json:"contact_name"`
	PoolID             string    `json:"pool_id"`
	StickyGatewayID    string    `json:"sticky_gateway_id"`
	StickySIMID        string    `json:"sticky_sim_id"`
	StickySIMSlot      int       `json:"sticky_sim_slot"`
	CampaignID         string    `json:"campaign_id"`
	Status             string    `json:"status"` // open | awaiting_reply | resolved | opted_out
	UnreadCount        int       `json:"unread_count"`
	LastMessagePreview string    `json:"last_message_preview"`
	LastDirection      string    `json:"last_direction"` // outbound | inbound
	LastMessageAt      time.Time `json:"last_message_at"`
	CreatedAt          time.Time `json:"created_at"`
}

type SMSMessage struct {
	ID                string     `json:"id"`
	ConversationID    string     `json:"conversation_id,omitempty"`
	CampaignID        string     `json:"campaign_id,omitempty"`
	APIKeyID          string     `json:"api_key_id,omitempty"`
	PoolID            string     `json:"pool_id,omitempty"`
	GatewayID         string     `json:"gateway_id,omitempty"`
	GatewayName       string     `json:"gateway_name,omitempty"`
	SIMID             string     `json:"sim_id,omitempty"`
	SIMSlot           int        `json:"sim_slot"`
	SubscriptionID    int        `json:"subscription_id"`
	CarrierName       string     `json:"carrier_name,omitempty"`
	Direction         string     `json:"direction"` // outbound | inbound
	Mode              string     `json:"mode"`      // otp | transactional | marketing | conversation
	ToNumber          string     `json:"to_number"`
	FromNumber        string     `json:"from_number,omitempty"`
	Body              string     `json:"body"`
	Status            string     `json:"status"` // queued | dispatched | sent | delivered | failed | received
	DeleteAfterSend   bool       `json:"delete_after_send"`
	DeletedFromDevice bool       `json:"deleted_from_device"`
	DeleteNote        string     `json:"delete_note,omitempty"`
	ErrorMessage      string     `json:"error_message,omitempty"`
	Retries           int        `json:"retries"`
	WebhookURL        string     `json:"webhook_url,omitempty"`
	MetadataJSON      string     `json:"metadata_json,omitempty"`
	CreatedAt         time.Time  `json:"created_at"`
	SentAt            *time.Time `json:"sent_at,omitempty"`
	DeliveredAt       *time.Time `json:"delivered_at,omitempty"`
}

type OTPChallenge struct {
	ID          string     `json:"id"`
	APIKeyID    string     `json:"api_key_id"`
	PhoneNumber string     `json:"phone_number"`
	MessageID   string     `json:"message_id"`
	CodeHash    string     `json:"-"`
	Attempts    int        `json:"attempts"`
	MaxAttempts int        `json:"max_attempts"`
	ExpiresAt   time.Time  `json:"expires_at"`
	VerifiedAt  *time.Time `json:"verified_at,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
}

type SuppressionEntry struct {
	PhoneNumber string    `json:"phone_number"`
	Reason      string    `json:"reason"`
	Source      string    `json:"source"`
	CreatedAt   time.Time `json:"created_at"`
}

type Webhook struct {
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	URL        string    `json:"url"`
	SecretEnc  string    `json:"-"`
	Events     []string  `json:"events"`
	Active     bool      `json:"active"`
	LastStatus string    `json:"last_status"`
	CreatedAt  time.Time `json:"created_at"`
}

type AuditLog struct {
	ID           int64     `json:"id"`
	PrevHash     string    `json:"prev_hash"`
	EntryHash    string    `json:"entry_hash"`
	ActorID      string    `json:"actor_id"`
	ActorEmail   string    `json:"actor_email"`
	ActorRole    string    `json:"actor_role"`
	Action       string    `json:"action"`
	TargetType   string    `json:"target_type"`
	TargetID     string    `json:"target_id"`
	IP           string    `json:"ip"`
	MetadataJSON string    `json:"metadata_json"`
	CreatedAt    time.Time `json:"created_at"`
}
