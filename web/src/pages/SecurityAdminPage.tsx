import React, { useEffect, useState } from 'react';
import {
  Key, Webhook as WebhookIcon, Users, Mail, ShieldCheck, Copy, Check, Plus, Trash2, Ban, Lock,
} from 'lucide-react';
import { apiFetch } from '../api/client';
import { PasswordInput } from '../components/PasswordInput';
import type { APIKey, AuditLog, Pool, User, Webhook } from '../types/telephony';
import { formatLastSeen, useNowTick } from '../utils/time';

interface SecurityAdminPageProps {
  currentUser: User;
  pools: Pool[];
  apiKeys: APIKey[];
  webhooks: Webhook[];
  onRefresh: () => void;
  onNotify: (msg: string) => void;
}

const ALL_SCOPES = [
  'sms:send',
  'otp:manage',
  'bulk:send',
  'conversations:read',
  'conversations:reply',
  'devices:read',
];

export const SecurityAdminPage: React.FC<SecurityAdminPageProps> = ({
  currentUser, pools, apiKeys, webhooks, onRefresh, onNotify,
}) => {
  const nowMs = useNowTick(5000);
  const [subTab, setSubTab] = useState<'keys' | 'webhooks' | 'users' | 'smtp' | 'audit'>('keys');

  // API Key creation
  const [keyName, setKeyName] = useState('');
  const [keyPool, setKeyPool] = useState('');
  const [keyScopes, setKeyScopes] = useState<string[]>([...ALL_SCOPES]);
  const [keyRpm, setKeyRpm] = useState(60);
  const [keyHourly, setKeyHourly] = useState(500);
  const [keyDaily, setKeyDaily] = useState(5000);
  const [keyMonthly, setKeyMonthly] = useState(50000);
  const [keyIPs, setKeyIPs] = useState('');
  const [revealedKey, setRevealedKey] = useState('');
  const [copiedSecret, setCopiedSecret] = useState(false);

  // Webhooks
  const [whName, setWhName] = useState('');
  const [whUrl, setWhUrl] = useState('');
  const [revealedWhSecret, setRevealedWhSecret] = useState('');

  // Users & Password
  const [users, setUsers] = useState<User[]>([]);
  const [newUEmail, setNewUEmail] = useState('');
  const [newUName, setNewUName] = useState('');
  const [newUPass, setNewUPass] = useState('');
  const [newURole, setNewURole] = useState('developer');
  const [curPw, setCurPw] = useState('');
  const [newPw, setNewPw] = useState('');
  const [mfaEnabled, setMfaEnabled] = useState(currentUser.mfa_enabled);

  // SMTP
  const [smtp, setSmtp] = useState({ host: '', port: 587, username: '', password: '', from_email: '', from_name: 'TSL Telephony', use_tls: true });
  const [testEmailTo, setTestEmailTo] = useState(currentUser.email);

  // Audit
  const [auditLogs, setAuditLogs] = useState<AuditLog[]>([]);
  const [auditVerify, setAuditVerify] = useState<{ valid: boolean; entries: number } | null>(null);

  const loadSecondary = async () => {
    try {
      const [uRes, sRes, aRes] = await Promise.all([
        apiFetch<{ users: User[] }>('/api/v1/users').catch(() => ({ users: [] })),
        apiFetch<{ smtp: any }>('/api/v1/settings/smtp').catch(() => ({ smtp: null })),
        apiFetch<{ logs: AuditLog[] }>('/api/v1/audit?limit=120').catch(() => ({ logs: [] })),
      ]);
      setUsers(uRes.users || []);
      if (sRes.smtp && sRes.smtp.host) setSmtp((prev) => ({ ...prev, ...sRes.smtp, password: '' }));
      setAuditLogs(aRes.logs || []);
    } catch {
      // ignore
    }
  };

  useEffect(() => {
    loadSecondary();
  }, [subTab]);

  const toggleScope = (sc: string) => {
    setKeyScopes((prev) => prev.includes(sc) ? prev.filter((x) => x !== sc) : [...prev, sc]);
  };

  const createAPIKey = async (e: React.FormEvent) => {
    e.preventDefault();
    try {
      const res = await apiFetch('/api/v1/api-keys', {
        method: 'POST',
        body: JSON.stringify({
          name: keyName,
          pool_id: keyPool,
          scopes: keyScopes,
          rate_limit_rpm: keyRpm,
          hourly_limit: keyHourly,
          daily_limit: keyDaily,
          monthly_quota: keyMonthly,
          ip_allowlist: keyIPs,
        }),
      });
      setRevealedKey(res.raw_key);
      setKeyName('');
      onNotify('Developer API key issued. Copy it now!');
      onRefresh();
    } catch (err: any) {
      onNotify(`Error: ${err.message}`);
    }
  };

  const revokeKey = async (id: string) => {
    await apiFetch(`/api/v1/api-keys/${id}/revoke`, { method: 'POST' });
    onNotify('API key revoked.');
    onRefresh();
  };

  const deleteKey = async (id: string) => {
    await apiFetch(`/api/v1/api-keys/${id}`, { method: 'DELETE' });
    onRefresh();
  };

  const createWebhook = async (e: React.FormEvent) => {
    e.preventDefault();
    try {
      const res = await apiFetch('/api/v1/webhooks', {
        method: 'POST',
        body: JSON.stringify({ name: whName || 'Production Webhook', url: whUrl, events: ['*'] }),
      });
      setRevealedWhSecret(res.signing_secret);
      setWhName('');
      setWhUrl('');
      onNotify('Webhook registered with HMAC signing secret.');
      onRefresh();
    } catch (err: any) {
      onNotify(`Error: ${err.message}`);
    }
  };

  const createUser = async (e: React.FormEvent) => {
    e.preventDefault();
    try {
      await apiFetch('/api/v1/users', {
        method: 'POST',
        body: JSON.stringify({ email: newUEmail, name: newUName, password: newUPass, role: newURole }),
      });
      setNewUEmail(''); setNewUName(''); setNewUPass('');
      onNotify('User created.');
      loadSecondary();
    } catch (err: any) {
      onNotify(`Error: ${err.message}`);
    }
  };

  const changePassword = async (e: React.FormEvent) => {
    e.preventDefault();
    try {
      await apiFetch('/api/v1/auth/me/password', {
        method: 'PUT',
        body: JSON.stringify({ current_password: curPw, new_password: newPw }),
      });
      setCurPw(''); setNewPw('');
      onNotify('Password updated.');
    } catch (err: any) {
      onNotify(`Error: ${err.message}`);
    }
  };

  const toggleMfa = async () => {
    try {
      const res = await apiFetch('/api/v1/auth/me/mfa', {
        method: 'PUT',
        body: JSON.stringify({ enabled: !mfaEnabled }),
      });
      setMfaEnabled(res.mfa_enabled);
      onNotify(`Email OTP 2FA ${res.mfa_enabled ? 'ENABLED' : 'DISABLED'}.`);
    } catch (err: any) {
      onNotify(`Error: ${err.message}`);
    }
  };

  const saveSmtp = async (e: React.FormEvent) => {
    e.preventDefault();
    try {
      await apiFetch('/api/v1/settings/smtp', { method: 'PUT', body: JSON.stringify(smtp) });
      onNotify('SMTP settings saved securely (AES-256-GCM encrypted).');
    } catch (err: any) {
      onNotify(`Error: ${err.message}`);
    }
  };

  const testSmtp = async () => {
    try {
      await apiFetch('/api/v1/settings/smtp/test', { method: 'POST', body: JSON.stringify({ to: testEmailTo }) });
      onNotify(`Test email sent to ${testEmailTo}.`);
    } catch (err: any) {
      onNotify(`SMTP test failed: ${err.message}`);
    }
  };

  const verifyAudit = async () => {
    const res = await apiFetch<{ valid: boolean; entries: number }>('/api/v1/audit/verify');
    setAuditVerify(res);
  };

  const inputCls = 'w-full bg-slate-100 dark:bg-slate-950 border border-slate-300 dark:border-slate-700 rounded-lg px-3 py-2 text-xs';

  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h2 className="text-xl font-bold flex items-center gap-2">
            <ShieldCheck className="w-5 h-5 text-cyan-400" /> API Keys, Webhooks, RBAC & Security Audit
          </h2>
          <p className="text-xs text-slate-400">
            Issue scoped developer tokens with strict RPM/hourly/daily/monthly quotas, IP allowlists, HMAC webhooks, SMTP MFA, and tamper-evident audit logs.
          </p>
        </div>
        <div className="flex flex-wrap gap-1.5">
          {([
            ['keys', 'Developer API Keys'],
            ['webhooks', 'Webhooks'],
            ['users', 'Users & Password'],
            ['smtp', 'SMTP & MFA'],
            ['audit', 'Audit Trail'],
          ] as const).map(([k, lbl]) => (
            <button key={k} onClick={() => setSubTab(k)} className={`px-3 py-1.5 rounded-lg text-xs font-semibold ${subTab === k ? 'bg-cyan-500 text-slate-950' : 'bg-slate-800 text-slate-300'}`}>
              {lbl}
            </button>
          ))}
        </div>
      </div>

      {subTab === 'keys' && (
        <div className="space-y-4">
          {revealedKey && (
            <div className="p-4 rounded-2xl bg-emerald-500/15 border border-emerald-500/40 space-y-2">
              <div className="text-xs font-bold text-emerald-300">New Developer API Key — Copy & Store Now (Shown Once Only!)</div>
              <div className="flex items-center gap-2">
                <code className="flex-1 p-2.5 rounded-lg bg-slate-950 font-mono text-xs text-emerald-200 break-all">{revealedKey}</code>
                <button
                  onClick={async () => { await navigator.clipboard.writeText(revealedKey); setCopiedSecret(true); setTimeout(() => setCopiedSecret(false), 1800); }}
                  className="px-3 py-2 rounded-lg bg-emerald-600 text-white text-xs font-semibold flex items-center gap-1"
                >
                  {copiedSecret ? <Check className="w-3.5 h-3.5" /> : <Copy className="w-3.5 h-3.5" />} Copy
                </button>
              </div>
            </div>
          )}

          <div className="grid grid-cols-1 lg:grid-cols-12 gap-5">
            <form onSubmit={createAPIKey} className="lg:col-span-5 p-5 rounded-2xl bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 space-y-3">
              <div className="text-sm font-bold flex items-center gap-2"><Key className="w-4 h-4 text-cyan-400" /> Issue Scoped API Key</div>
              <input value={keyName} onChange={(e) => setKeyName(e.target.value)} placeholder="Application Name (e.g. Fintech OTP Service)" required className={inputCls} />
              <select value={keyPool} onChange={(e) => setKeyPool(e.target.value)} className={inputCls}>
                <option value="">Allowed Pool: Any Pool</option>
                {pools.map((p) => <option key={p.id} value={p.id}>Restrict to Pool: {p.name}</option>)}
              </select>
              <div>
                <div className="text-[11px] text-slate-400 mb-1.5">Granted Permission Scopes</div>
                <div className="grid grid-cols-2 gap-1.5">
                  {ALL_SCOPES.map((sc) => (
                    <label key={sc} className="flex items-center gap-1.5 text-[11px] font-mono bg-slate-950/60 border border-slate-800 rounded-lg px-2.5 py-1.5 cursor-pointer">
                      <input type="checkbox" checked={keyScopes.includes(sc)} onChange={() => toggleScope(sc)} /> {sc}
                    </label>
                  ))}
                </div>
              </div>
              <div className="grid grid-cols-2 gap-2">
                <div><label className="text-[10px] text-slate-400">Rate Limit (RPM)</label><input type="number" value={keyRpm} onChange={(e) => setKeyRpm(Number(e.target.value))} className={inputCls} /></div>
                <div><label className="text-[10px] text-slate-400">Hourly Cap</label><input type="number" value={keyHourly} onChange={(e) => setKeyHourly(Number(e.target.value))} className={inputCls} /></div>
                <div><label className="text-[10px] text-slate-400">Daily Cap</label><input type="number" value={keyDaily} onChange={(e) => setKeyDaily(Number(e.target.value))} className={inputCls} /></div>
                <div><label className="text-[10px] text-slate-400">Monthly Quota</label><input type="number" value={keyMonthly} onChange={(e) => setKeyMonthly(Number(e.target.value))} className={inputCls} /></div>
              </div>
              <input value={keyIPs} onChange={(e) => setKeyIPs(e.target.value)} placeholder="IP Allowlist (optional, comma-separated)" className={`${inputCls} font-mono`} />
              <button className="w-full py-2.5 rounded-xl bg-cyan-500 text-slate-950 font-bold text-xs flex items-center justify-center gap-1.5">
                <Plus className="w-4 h-4" /> Generate Developer API Key
              </button>
            </form>

            <div className="lg:col-span-7 p-5 rounded-2xl bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 space-y-3">
              <div className="text-sm font-bold">Issued API Keys & Usage Quotas ({apiKeys.length})</div>
              <div className="space-y-2.5 max-h-[480px] overflow-y-auto terminal-scroll">
                {apiKeys.map((k) => (
                  <div key={k.id} className="p-3.5 rounded-xl bg-slate-50 dark:bg-slate-950/70 border border-slate-200 dark:border-slate-800 space-y-1.5">
                    <div className="flex items-center justify-between gap-2">
                      <div>
                        <span className="font-bold text-xs">{k.name}</span>
                        <span className="ml-2 font-mono text-[11px] text-cyan-400">{k.key_prefix}••••••••</span>
                        {!k.active && <span className="ml-2 px-1.5 py-0.5 rounded bg-red-500/20 text-red-300 text-[10px] font-bold">REVOKED</span>}
                      </div>
                      <div className="flex items-center gap-1.5">
                        {k.active && <button onClick={() => revokeKey(k.id)} className="p-1.5 rounded bg-amber-500/15 text-amber-300" title="Revoke"><Ban className="w-3.5 h-3.5" /></button>}
                        <button onClick={() => deleteKey(k.id)} className="p-1.5 rounded bg-red-500/15 text-red-400" title="Delete"><Trash2 className="w-3.5 h-3.5" /></button>
                      </div>
                    </div>
                    <div className="flex flex-wrap gap-1">
                      {(k.scopes || []).map((sc) => <span key={sc} className="px-1.5 py-0.5 rounded bg-slate-800 font-mono text-[10px] text-slate-300">{sc}</span>)}
                    </div>
                    <div className="text-[11px] text-slate-400 flex flex-wrap gap-3">
                      <span>RPM: {k.rate_limit_rpm}</span>
                      <span>Today: {k.used_today}/{k.daily_limit}</span>
                      <span>Month: {k.used_month}/{k.monthly_quota}</span>
                      <span>Last used: {formatLastSeen(k.last_used_at, nowMs).relative}</span>
                    </div>
                  </div>
                ))}
                {apiKeys.length === 0 && <div className="py-8 text-center text-xs text-slate-500">No API keys created yet.</div>}
              </div>
            </div>
          </div>
        </div>
      )}

      {subTab === 'webhooks' && (
        <div className="space-y-4">
          {revealedWhSecret && (
            <div className="p-4 rounded-xl bg-emerald-500/15 border border-emerald-500/40 text-xs">
              <div className="font-bold text-emerald-300 mb-1">HMAC Webhook Signing Secret (Save Now):</div>
              <code className="font-mono text-emerald-200">{revealedWhSecret}</code>
            </div>
          )}
          <div className="grid grid-cols-1 lg:grid-cols-2 gap-5">
            <form onSubmit={createWebhook} className="p-5 rounded-2xl bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 space-y-3">
              <div className="text-sm font-bold flex items-center gap-2"><WebhookIcon className="w-4 h-4 text-cyan-400" /> Register Delivery & Inbound Webhook</div>
              <input value={whName} onChange={(e) => setWhName(e.target.value)} placeholder="Webhook Name" className={inputCls} />
              <input value={whUrl} onChange={(e) => setWhUrl(e.target.value)} placeholder="https://yourapp.com/webhooks/tsl-telephony" required className={`${inputCls} font-mono`} />
              <button className="px-4 py-2 rounded-lg bg-cyan-500 text-slate-950 font-bold text-xs">Create Signed Webhook</button>
            </form>
            <div className="p-5 rounded-2xl bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 space-y-2.5">
              <div className="text-sm font-bold">Registered Webhooks ({webhooks.length})</div>
              {webhooks.map((w) => (
                <div key={w.id} className="p-3 rounded-xl bg-slate-950/70 border border-slate-800 flex items-center justify-between text-xs">
                  <div className="min-w-0">
                    <div className="font-semibold">{w.name}</div>
                    <div className="font-mono text-[11px] text-cyan-400 truncate">{w.url}</div>
                    <div className="text-[10px] text-slate-400">Last status: {w.last_status || 'Never fired'}</div>
                  </div>
                  <button onClick={async () => { await apiFetch(`/api/v1/webhooks/${w.id}`, { method: 'DELETE' }); onRefresh(); }} className="p-1.5 text-red-400"><Trash2 className="w-3.5 h-3.5" /></button>
                </div>
              ))}
            </div>
          </div>
        </div>
      )}

      {subTab === 'users' && (
        <div className="grid grid-cols-1 lg:grid-cols-2 gap-5">
          <form onSubmit={changePassword} className="p-5 rounded-2xl bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 space-y-3">
            <div className="text-sm font-bold flex items-center gap-2"><Lock className="w-4 h-4 text-cyan-400" /> My Account Security ({currentUser.email})</div>
            <PasswordInput value={curPw} onChange={(e) => setCurPw(e.target.value)} placeholder="Current Password" required className={inputCls} />
            <PasswordInput value={newPw} onChange={(e) => setNewPw(e.target.value)} placeholder="New Password (8+ chars)" required showStrength className={inputCls} />
            <div className="flex flex-wrap gap-2">
              <button className="px-4 py-2 rounded-lg bg-cyan-500 text-slate-950 font-bold text-xs">Update Password</button>
              <button type="button" onClick={toggleMfa} className={`px-4 py-2 rounded-lg text-xs font-semibold ${mfaEnabled ? 'bg-emerald-500/20 text-emerald-300' : 'bg-slate-800 text-slate-300'}`}>
                Email OTP 2FA: {mfaEnabled ? 'ON' : 'OFF'}
              </button>
            </div>
          </form>

          <div className="p-5 rounded-2xl bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 space-y-3">
            <div className="text-sm font-bold flex items-center gap-2"><Users className="w-4 h-4 text-emerald-400" /> Team Administrators & Developers</div>
            <form onSubmit={createUser} className="grid grid-cols-2 gap-2">
              <input value={newUName} onChange={(e) => setNewUName(e.target.value)} placeholder="Name" required className={inputCls} />
              <input type="email" value={newUEmail} onChange={(e) => setNewUEmail(e.target.value)} placeholder="Email" required className={inputCls} />
              <PasswordInput value={newUPass} onChange={(e) => setNewUPass(e.target.value)} placeholder="Password (8+)" required className={inputCls} />
              <select value={newURole} onChange={(e) => setNewURole(e.target.value)} className={inputCls}>
                <option value="developer">Developer</option>
                <option value="admin">Admin</option>
                <option value="viewer">Viewer</option>
                <option value="super_admin">Super Admin</option>
              </select>
              <button className="col-span-2 py-2 rounded-lg bg-emerald-600 text-white text-xs font-semibold">Add Team Member</button>
            </form>
            <div className="divide-y divide-slate-800">
              {users.map((u) => (
                <div key={u.id} className="py-2 flex items-center justify-between text-xs">
                  <div><span className="font-semibold">{u.name}</span> <span className="text-slate-400">({u.email})</span> <span className="ml-1 px-1.5 py-0.5 rounded bg-slate-800 text-[10px]">{u.role}</span></div>
                  {u.id !== currentUser.id && (
                    <button onClick={async () => { await apiFetch(`/api/v1/users/${u.id}`, { method: 'DELETE' }); loadSecondary(); }} className="text-red-400 p-1"><Trash2 className="w-3.5 h-3.5" /></button>
                  )}
                </div>
              ))}
            </div>
          </div>
        </div>
      )}

      {subTab === 'smtp' && (
        <form onSubmit={saveSmtp} className="max-w-xl p-5 rounded-2xl bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 space-y-3">
          <div className="text-sm font-bold flex items-center gap-2"><Mail className="w-4 h-4 text-cyan-400" /> SMTP Mailer (For MFA OTPs & Password Recovery)</div>
          <div className="grid grid-cols-2 gap-2.5">
            <input value={smtp.host} onChange={(e) => setSmtp({ ...smtp, host: e.target.value })} placeholder="SMTP Host (smtp.gmail.com)" className={inputCls} />
            <input type="number" value={smtp.port} onChange={(e) => setSmtp({ ...smtp, port: Number(e.target.value) })} placeholder="Port (587 / 465)" className={inputCls} />
            <input value={smtp.username} onChange={(e) => setSmtp({ ...smtp, username: e.target.value })} placeholder="SMTP Username" className={inputCls} />
            <PasswordInput value={smtp.password} onChange={(e) => setSmtp({ ...smtp, password: e.target.value })} placeholder="SMTP Password (leave blank to keep)" className={inputCls} />
            <input value={smtp.from_email} onChange={(e) => setSmtp({ ...smtp, from_email: e.target.value })} placeholder="From Email" className={inputCls} />
            <input value={smtp.from_name} onChange={(e) => setSmtp({ ...smtp, from_name: e.target.value })} placeholder="From Name" className={inputCls} />
          </div>
          <label className="flex items-center gap-2 text-xs"><input type="checkbox" checked={smtp.use_tls} onChange={(e) => setSmtp({ ...smtp, use_tls: e.target.checked })} /> Require TLS / STARTTLS</label>
          <div className="flex flex-wrap gap-2 items-center pt-2">
            <button className="px-4 py-2 rounded-lg bg-cyan-500 text-slate-950 font-bold text-xs">Save SMTP Config</button>
            <input value={testEmailTo} onChange={(e) => setTestEmailTo(e.target.value)} placeholder="Test recipient" className="bg-slate-950 border border-slate-700 rounded-lg px-3 py-2 text-xs" />
            <button type="button" onClick={testSmtp} className="px-3.5 py-2 rounded-lg bg-slate-800 hover:bg-slate-700 text-xs">Send Test Email</button>
          </div>
        </form>
      )}

      {subTab === 'audit' && (
        <div className="p-5 rounded-2xl bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 space-y-3">
          <div className="flex items-center justify-between">
            <div className="text-sm font-bold">Tamper-Evident Hash-Chained Audit Log</div>
            <button onClick={verifyAudit} className="px-3.5 py-1.5 rounded-lg bg-emerald-600 hover:bg-emerald-500 text-white text-xs font-semibold">
              Verify Cryptographic Chain
            </button>
          </div>
          {auditVerify && (
            <div className={`p-3 rounded-xl text-xs font-semibold ${auditVerify.valid ? 'bg-emerald-500/15 text-emerald-300' : 'bg-red-500/15 text-red-300'}`}>
              {auditVerify.valid ? `Audit Chain INTACT across ${auditVerify.entries} entries (SHA-256 verified).` : 'WARNING: Audit chain tamper mismatch detected!'}
            </div>
          )}
          <div className="overflow-x-auto max-h-96 terminal-scroll">
            <table className="w-full text-left text-xs">
              <thead className="text-[11px] text-slate-400 border-b border-slate-800">
                <tr><th className="py-2 pr-3">#</th><th className="py-2 pr-3">Action</th><th className="py-2 pr-3">Actor</th><th className="py-2 pr-3">Target</th><th className="py-2 pr-3">IP</th><th className="py-2">Time</th></tr>
              </thead>
              <tbody className="divide-y divide-slate-800/70">
                {auditLogs.map((l) => (
                  <tr key={l.id}>
                    <td className="py-2 pr-3 font-mono text-slate-500">{l.id}</td>
                    <td className="py-2 pr-3 font-mono text-cyan-300">{l.action}</td>
                    <td className="py-2 pr-3">{l.actor_email || l.actor_id}</td>
                    <td className="py-2 pr-3 font-mono text-[11px] text-slate-400">{l.target_type}:{l.target_id.slice(0, 14)}</td>
                    <td className="py-2 pr-3 font-mono text-[11px]">{l.ip}</td>
                    <td className="py-2 text-[11px] text-slate-400">{formatLastSeen(l.created_at, nowMs).combined}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
      )}
    </div>
  );
};
