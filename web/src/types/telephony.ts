export interface User {
  id: string;
  email: string;
  name: string;
  role: 'super_admin' | 'admin' | 'developer' | 'viewer';
  mfa_enabled: boolean;
  active: boolean;
  created_at: string;
  last_login_at?: string;
}

export interface Pool {
  id: string;
  name: string;
  slug: string;
  description: string;
  default_strategy: string;
  default_jitter_min_ms: number;
  default_jitter_max_ms: number;
  default_hourly_sim_cap: number;
  default_daily_sim_cap: number;
  active_gateways: number;
  total_gateways: number;
  created_at: string;
}

export interface GatewayToken {
  token: string;
  label: string;
  pool_id: string;
  max_uses: number;
  uses: number;
  created_by: string;
  expires_at: string;
  revoked: boolean;
  created_at: string;
}

export interface GatewaySIM {
  id: string;
  gateway_id: string;
  slot_index: number;
  subscription_id: number;
  carrier_name: string;
  phone_number: string;
  mcc: string;
  mnc: string;
  signal_dbm: number;
  enabled: boolean;
  hourly_limit: number;
  daily_limit: number;
  hourly_sent: number;
  daily_sent: number;
  last_sent_at?: string;
  cooldown_until?: string;
  updated_at: string;
}

export interface Gateway {
  id: string;
  name: string;
  pool_id: string;
  manufacturer: string;
  model: string;
  os_version: string;
  app_version: string;
  root_status: string;
  is_default_sms_app: boolean;
  battery_pct: number;
  charging: boolean;
  network_type: string;
  active: boolean;
  revoked: boolean;
  online: boolean;
  last_ip: string;
  last_seen_at?: string;
  enrolled_at: string;
  sims: GatewaySIM[];
}

export interface APIKey {
  id: string;
  name: string;
  key_prefix: string;
  scopes: string[];
  pool_id: string;
  rate_limit_rpm: number;
  hourly_limit: number;
  daily_limit: number;
  monthly_quota: number;
  used_today: number;
  used_month: number;
  ip_allowlist: string;
  active: boolean;
  created_by: string;
  expires_at?: string;
  last_used_at?: string;
  created_at: string;
}

export interface Campaign {
  id: string;
  name: string;
  api_key_id: string;
  pool_id: string;
  mode: string;
  strategy: string;
  template: string;
  delete_after_send: boolean;
  track_conversation: boolean;
  jitter_min_ms: number;
  jitter_max_ms: number;
  webhook_url: string;
  status: 'running' | 'paused' | 'completed' | 'cancelled';
  total_count: number;
  sent_count: number;
  delivered_count: number;
  failed_count: number;
  opted_out_skipped: number;
  replied_count: number;
  created_at: string;
  updated_at: string;
}

export interface Conversation {
  id: string;
  phone_number: string;
  contact_name: string;
  pool_id: string;
  sticky_gateway_id: string;
  sticky_sim_id: string;
  sticky_sim_slot: number;
  campaign_id: string;
  status: 'open' | 'awaiting_reply' | 'resolved' | 'opted_out';
  unread_count: number;
  last_message_preview: string;
  last_direction: 'outbound' | 'inbound';
  last_message_at: string;
  created_at: string;
}

export interface SMSMessage {
  id: string;
  conversation_id?: string;
  campaign_id?: string;
  api_key_id?: string;
  pool_id?: string;
  gateway_id?: string;
  gateway_name?: string;
  sim_id?: string;
  sim_slot: number;
  subscription_id: number;
  carrier_name?: string;
  direction: 'outbound' | 'inbound';
  mode: string;
  to_number: string;
  from_number?: string;
  body: string;
  status: 'queued' | 'dispatched' | 'sent' | 'delivered' | 'failed' | 'received';
  delete_after_send: boolean;
  deleted_from_device: boolean;
  delete_note?: string;
  error_message?: string;
  retries: number;
  webhook_url?: string;
  created_at: string;
  sent_at?: string;
  delivered_at?: string;
}

export interface SuppressionEntry {
  phone_number: string;
  reason: string;
  source: string;
  created_at: string;
}

export interface Webhook {
  id: string;
  name: string;
  url: string;
  events: string[];
  active: boolean;
  last_status: string;
  created_at: string;
}

export interface AuditLog {
  id: number;
  prev_hash: string;
  entry_hash: string;
  actor_id: string;
  actor_email: string;
  actor_role: string;
  action: string;
  target_type: string;
  target_id: string;
  ip: string;
  metadata_json: string;
  created_at: string;
}

export interface AnalyticsSummary {
  sent_24h: number;
  delivered_24h: number;
  failed_24h: number;
  inbound_24h: number;
  otp_24h: number;
  deleted_from_device_24h: number;
  total_messages: number;
  open_conversations: number;
  unread_conversations: number;
  suppressed_numbers: number;
  gateways_total: number;
  gateways_online: number;
  active_sims_online: number;
  pools_count: number;
  api_keys_count: number;
}

// Electron Desktop SSH VPS Deployer Bridge
export interface SSHConnectionConfig {
  host: string;
  port: number;
  username: string;
  password?: string;
  privateKey?: string;
  passphrase?: string;
}

export interface PreflightReport {
  ok: boolean;
  os: string;
  arch: string;
  ramTotalMB: number;
  diskAvailGB: number;
  publicIP: string;
  hasSystemd: boolean;
  hasNginx: boolean;
  hasCertbot: boolean;
  portAvailable: boolean;
  domainCheck?: {
    domain: string;
    resolvedIPs: string[];
    dnsMatchesIP: boolean;
    nginxConflict: boolean;
  };
  warnings: string[];
  errors: string[];
}

export interface DeployReport {
  success: boolean;
  serverUrl: string;
  resourcesCreated: string[];
  logs: string[];
  error?: string;
}

export interface UninstallPreview {
  installed: boolean;
  resourcesToRemove: string[];
  unrelatedPreservedNote: string;
}

export interface TelephonyDesktopBridge {
  isDesktop: true;
  platform: string;
  version: string;
  preflightCheck: (ssh: SSHConnectionConfig, port: number, domain?: string) => Promise<PreflightReport>;
  deployServer: (opts: {
    ssh: SSHConnectionConfig;
    port: number;
    domain?: string;
    certEmail?: string;
    adminEmail: string;
    adminPassword: string;
    adminName: string;
  }) => Promise<DeployReport>;
  updateDomain: (ssh: SSHConnectionConfig, domain: string, certEmail: string, port: number) => Promise<DeployReport>;
  serverAction: (
    ssh: SSHConnectionConfig,
    action: 'status' | 'start' | 'stop' | 'restart' | 'logs' | 'diagnose' | 'backup',
  ) => Promise<{ ok: boolean; output: string }>;
  previewUninstall: (ssh: SSHConnectionConfig) => Promise<UninstallPreview>;
  uninstallServer: (ssh: SSHConnectionConfig, deleteData: boolean) => Promise<{ ok: boolean; logs: string[]; error?: string }>;
  onDeployLog: (cb: (line: string) => void) => () => void;
}

declare global {
  interface Window {
    telephonyDesktop?: TelephonyDesktopBridge;
  }
}
