import React, { useState } from 'react';
import {
  Smartphone, Layers, Plus, Trash2, Copy, Check, Shield, Battery, Wifi,
  KeyRound, Sliders, Save, CheckCircle2, XCircle,
} from 'lucide-react';
import { apiFetch } from '../api/client';
import type { Gateway, GatewaySIM, GatewayToken, Pool } from '../types/telephony';
import { formatLastSeen, useNowTick } from '../utils/time';

interface GatewaysPageProps {
  pools: Pool[];
  gateways: Gateway[];
  tokens: GatewayToken[];
  onRefresh: () => void;
  onNotify: (msg: string) => void;
}

export const GatewaysPage: React.FC<GatewaysPageProps> = ({
  pools, gateways, tokens, onRefresh, onNotify,
}) => {
  const nowMs = useNowTick(5000);
  const [poolName, setPoolName] = useState('');
  const [poolSlug, setPoolSlug] = useState('');
  const [poolStrategy, setPoolStrategy] = useState('random');
  const [poolHourly, setPoolHourly] = useState(40);
  const [poolDaily, setPoolDaily] = useState(250);

  const [tokLabel, setTokLabel] = useState('Gateway Phone');
  const [tokPoolId, setTokPoolId] = useState('');
  const [tokMaxUses, setTokMaxUses] = useState(5);
  const [copiedTok, setCopiedTok] = useState('');

  const [editingSim, setEditingSim] = useState<string | null>(null);
  const [simForm, setSimForm] = useState<{ enabled: boolean; hourly_limit: number; daily_limit: number; phone_number: string }>({
    enabled: true, hourly_limit: 40, daily_limit: 250, phone_number: '',
  });

  const createPool = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!poolName.trim()) return;
    try {
      await apiFetch('/api/v1/pools', {
        method: 'POST',
        body: JSON.stringify({
          name: poolName,
          slug: poolSlug || poolName.toLowerCase().replace(/[^a-z0-9]+/g, '-'),
          default_strategy: poolStrategy,
          default_hourly_sim_cap: poolHourly,
          default_daily_sim_cap: poolDaily,
        }),
      });
      setPoolName('');
      setPoolSlug('');
      onNotify('Phone gateway pool created.');
      onRefresh();
    } catch (err: any) {
      onNotify(`Error: ${err.message}`);
    }
  };

  const deletePool = async (id: string) => {
    if (!confirm('Delete this pool? Existing phones remain enrolled.')) return;
    await apiFetch(`/api/v1/pools/${id}`, { method: 'DELETE' });
    onRefresh();
  };

  const createToken = async (e: React.FormEvent) => {
    e.preventDefault();
    try {
      const res = await apiFetch('/api/v1/gateway-tokens', {
        method: 'POST',
        body: JSON.stringify({ label: tokLabel, pool_id: tokPoolId || pools[0]?.id, max_uses: tokMaxUses, ttl_hours: 72 }),
      });
      onNotify(`Enrollment code created: ${res.token.token}`);
      onRefresh();
    } catch (err: any) {
      onNotify(`Error: ${err.message}`);
    }
  };

  const revokeToken = async (tok: string) => {
    await apiFetch(`/api/v1/gateway-tokens/${encodeURIComponent(tok)}`, { method: 'DELETE' });
    onRefresh();
  };

  const copyToken = async (tok: string) => {
    await navigator.clipboard.writeText(tok);
    setCopiedTok(tok);
    setTimeout(() => setCopiedTok(''), 1800);
  };

  const toggleGatewayActive = async (gw: Gateway) => {
    await apiFetch(`/api/v1/gateways/${gw.id}`, {
      method: 'PATCH',
      body: JSON.stringify({ active: !gw.active }),
    });
    onNotify(`${gw.name} ${!gw.active ? 'enabled' : 'paused'} in routing pool.`);
    onRefresh();
  };

  const moveGatewayPool = async (gw: Gateway, poolId: string) => {
    await apiFetch(`/api/v1/gateways/${gw.id}`, {
      method: 'PATCH',
      body: JSON.stringify({ pool_id: poolId }),
    });
    onNotify(`${gw.name} moved to new pool.`);
    onRefresh();
  };

  const deleteGateway = async (gw: Gateway) => {
    if (!confirm(`Disconnect and remove "${gw.name}" from fleet?`)) return;
    await apiFetch(`/api/v1/gateways/${gw.id}`, { method: 'DELETE' });
    onNotify(`Removed gateway ${gw.name}.`);
    onRefresh();
  };

  const openSimEdit = (sim: GatewaySIM) => {
    setEditingSim(sim.id);
    setSimForm({
      enabled: sim.enabled,
      hourly_limit: sim.hourly_limit,
      daily_limit: sim.daily_limit,
      phone_number: sim.phone_number || '',
    });
  };

  const saveSimEdit = async (simId: string) => {
    try {
      await apiFetch(`/api/v1/sims/${encodeURIComponent(simId)}`, {
        method: 'PATCH',
        body: JSON.stringify(simForm),
      });
      setEditingSim(null);
      onNotify('SIM routing limits updated.');
      onRefresh();
    } catch (err: any) {
      onNotify(`Error: ${err.message}`);
    }
  };

  const inputCls = 'bg-slate-100 dark:bg-slate-950 border border-slate-300 dark:border-slate-700 rounded-lg px-3 py-1.5 text-xs';

  return (
    <div className="space-y-6">
      <div>
        <h2 className="text-xl font-bold flex items-center gap-2">
          <Smartphone className="w-5 h-5 text-cyan-400" /> Phone Gateway Fleet, Dual-SIMs & Pools
        </h2>
        <p className="text-xs text-slate-400">
          Connect unlimited Android phones into logical pools (e.g. OTP Express, Marketing) and control per-SIM hourly/daily anti-spam caps.
        </p>
      </div>

      {/* Top Row: Create Pool & Generate Enrollment Token */}
      <div className="grid grid-cols-1 lg:grid-cols-2 gap-5">
        {/* Pools Card */}
        <div className="p-5 rounded-2xl bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 space-y-4">
          <div className="text-sm font-bold flex items-center gap-2"><Layers className="w-4 h-4 text-cyan-400" /> Gateway Pools ({pools.length})</div>
          <form onSubmit={createPool} className="grid grid-cols-2 gap-2">
            <input value={poolName} onChange={(e) => setPoolName(e.target.value)} placeholder="Pool Name (e.g. Lagos OTP)" className={inputCls} required />
            <input value={poolSlug} onChange={(e) => setPoolSlug(e.target.value)} placeholder="Slug (e.g. lagos-otp)" className={`${inputCls} font-mono`} />
            <select value={poolStrategy} onChange={(e) => setPoolStrategy(e.target.value)} className={inputCls}>
              <option value="random">Strategy: Random</option>
              <option value="round_robin">Strategy: Round-Robin</option>
              <option value="least_used">Strategy: Least Used</option>
              <option value="carrier_match">Strategy: Carrier Match</option>
            </select>
            <div className="flex gap-1.5">
              <input type="number" value={poolHourly} onChange={(e) => setPoolHourly(Number(e.target.value))} title="Hourly SIM cap" placeholder="Hr cap" className={`${inputCls} w-1/2`} />
              <input type="number" value={poolDaily} onChange={(e) => setPoolDaily(Number(e.target.value))} title="Daily SIM cap" placeholder="Day cap" className={`${inputCls} w-1/2`} />
            </div>
            <button className="col-span-2 flex items-center justify-center gap-1.5 py-2 rounded-lg bg-cyan-600 hover:bg-cyan-500 text-white text-xs font-semibold">
              <Plus className="w-3.5 h-3.5" /> Create Pool
            </button>
          </form>

          <div className="space-y-2 max-h-48 overflow-y-auto terminal-scroll">
            {pools.map((p) => (
              <div key={p.id} className="p-2.5 rounded-xl bg-slate-50 dark:bg-slate-950/70 border border-slate-200 dark:border-slate-800 flex items-center justify-between text-xs">
                <div>
                  <div className="font-semibold">{p.name} <span className="font-mono text-[10px] text-cyan-400">({p.slug})</span></div>
                  <div className="text-[10px] text-slate-400">
                    {p.active_gateways}/{p.total_gateways} online • {p.default_strategy} • caps {p.default_hourly_sim_cap}/hr, {p.default_daily_sim_cap}/day
                  </div>
                </div>
                {p.slug !== 'default' && (
                  <button onClick={() => deletePool(p.id)} className="p-1.5 text-slate-400 hover:text-red-400"><Trash2 className="w-3.5 h-3.5" /></button>
                )}
              </div>
            ))}
          </div>
        </div>

        {/* Enrollment Codes Card */}
        <div className="p-5 rounded-2xl bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 space-y-4">
          <div className="text-sm font-bold flex items-center gap-2"><KeyRound className="w-4 h-4 text-emerald-400" /> Android Gateway Enrollment Codes</div>
          <form onSubmit={createToken} className="grid grid-cols-2 gap-2">
            <input value={tokLabel} onChange={(e) => setTokLabel(e.target.value)} placeholder="Label (e.g. Office Samsung)" className={inputCls} />
            <select value={tokPoolId} onChange={(e) => setTokPoolId(e.target.value)} className={inputCls}>
              {pools.map((p) => <option key={p.id} value={p.id}>Pool: {p.name}</option>)}
            </select>
            <input type="number" min={1} max={100} value={tokMaxUses} onChange={(e) => setTokMaxUses(Number(e.target.value))} placeholder="Max Uses" className={inputCls} />
            <button className="flex items-center justify-center gap-1.5 py-2 rounded-lg bg-emerald-600 hover:bg-emerald-500 text-white text-xs font-semibold">
              <Plus className="w-3.5 h-3.5" /> Generate TEL Code
            </button>
          </form>

          <div className="space-y-2 max-h-48 overflow-y-auto terminal-scroll">
            {tokens.map((t) => (
              <div key={t.token} className="p-2.5 rounded-xl bg-slate-50 dark:bg-slate-950/70 border border-slate-200 dark:border-slate-800 flex items-center justify-between gap-2 text-xs">
                <div className="min-w-0">
                  <div className="font-mono font-bold text-emerald-300">{t.token}</div>
                  <div className="text-[10px] text-slate-400 truncate">
                    {t.label} • Used {t.uses}/{t.max_uses} • {t.revoked ? 'REVOKED' : 'Active'}
                  </div>
                </div>
                <div className="flex items-center gap-1.5 shrink-0">
                  <button onClick={() => copyToken(t.token)} className="px-2 py-1 rounded bg-slate-800 hover:bg-slate-700 text-[11px] flex items-center gap-1">
                    {copiedTok === t.token ? <Check className="w-3 h-3 text-emerald-400" /> : <Copy className="w-3 h-3" />}
                    Copy
                  </button>
                  {!t.revoked && (
                    <button onClick={() => revokeToken(t.token)} className="p-1.5 text-slate-400 hover:text-red-400" title="Revoke code"><Trash2 className="w-3.5 h-3.5" /></button>
                  )}
                </div>
              </div>
            ))}
            {tokens.length === 0 && <div className="text-xs text-slate-500 text-center py-4">Generate a `TEL-XXXX-XXXX-XXXX` code and enter it in the TSL Telephony Android Gateway app.</div>}
          </div>
        </div>
      </div>

      {/* Enrolled Android Phones Grid */}
      <div className="space-y-3">
        <h3 className="text-sm font-bold">Enrolled Android Gateway Phones ({gateways.length})</h3>
        {gateways.length === 0 ? (
          <div className="p-8 rounded-2xl bg-white dark:bg-slate-900 border border-dashed border-slate-700 text-center text-xs text-slate-400">
            No phones connected yet. Install <b>TSL Telephony Client</b> APK on one or more Android phones and enroll them using a <code>TEL-...</code> code above.
          </div>
        ) : (
          <div className="grid grid-cols-1 lg:grid-cols-2 gap-4">
            {gateways.map((gw) => {
              const seen = formatLastSeen(gw.last_seen_at, nowMs);
              const canAutoDelete = gw.is_default_sms_app || gw.root_status === 'rooted';
              return (
                <div key={gw.id} className="p-5 rounded-2xl bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 space-y-4">
                  <div className="flex items-start justify-between gap-2">
                    <div>
                      <div className="flex items-center gap-2">
                        <span className={`w-2.5 h-2.5 rounded-full ${gw.online ? 'bg-emerald-400 animate-pulse' : 'bg-slate-500'}`} />
                        <span className="font-bold text-sm">{gw.name}</span>
                        <span className={`text-[10px] px-2 py-0.5 rounded-full font-semibold ${gw.online ? 'bg-emerald-500/15 text-emerald-300' : 'bg-slate-800 text-slate-400'}`}>
                          {gw.online ? 'ONLINE' : 'OFFLINE'}
                        </span>
                      </div>
                      <div className="text-[11px] text-slate-400 mt-1">
                        {gw.manufacturer} {gw.model} • Android {gw.os_version || '?'} • v{gw.app_version || '1.0.0'} • IP {gw.last_ip || '—'}
                      </div>
                      <div className="text-[11px] text-slate-500 mt-0.5">Last seen: {seen.combined}</div>
                    </div>
                    <div className="flex items-center gap-1.5">
                      <button
                        onClick={() => toggleGatewayActive(gw)}
                        className={`px-2.5 py-1 rounded-lg text-[11px] font-semibold ${gw.active ? 'bg-emerald-500/20 text-emerald-300' : 'bg-amber-500/20 text-amber-300'}`}
                      >
                        {gw.active ? 'Routing ON' : 'Paused'}
                      </button>
                      <button onClick={() => deleteGateway(gw)} className="p-1.5 rounded-lg bg-red-500/10 text-red-400 hover:bg-red-500/20">
                        <Trash2 className="w-3.5 h-3.5" />
                      </button>
                    </div>
                  </div>

                  {/* Hardware & OTP Delete Capabilities */}
                  <div className="flex flex-wrap items-center gap-2 text-[11px]">
                    <span className="px-2 py-1 rounded-lg bg-slate-950 border border-slate-800 flex items-center gap-1">
                      <Battery className="w-3.5 h-3.5 text-emerald-400" /> {gw.battery_pct}% {gw.charging ? '⚡' : ''}
                    </span>
                    <span className="px-2 py-1 rounded-lg bg-slate-950 border border-slate-800 flex items-center gap-1">
                      <Wifi className="w-3.5 h-3.5 text-cyan-400" /> {gw.network_type || 'Unknown'}
                    </span>
                    <span className={`px-2 py-1 rounded-lg border flex items-center gap-1 ${canAutoDelete ? 'bg-emerald-500/10 border-emerald-500/30 text-emerald-300' : 'bg-amber-500/10 border-amber-500/30 text-amber-300'}`}>
                      <Shield className="w-3.5 h-3.5" />
                      OTP Auto-Delete: {gw.is_default_sms_app ? 'Default SMS App ✓' : gw.root_status === 'rooted' ? 'Root Shell ✓' : 'Unavailable (Set Default SMS or Root)'}
                    </span>
                    <select
                      value={gw.pool_id}
                      onChange={(e) => moveGatewayPool(gw, e.target.value)}
                      className="ml-auto bg-slate-950 border border-slate-700 rounded-lg px-2 py-1 text-[11px]"
                    >
                      {pools.map((p) => <option key={p.id} value={p.id}>Pool: {p.name}</option>)}
                    </select>
                  </div>

                  {/* Per-SIM Cards */}
                  <div className="space-y-2">
                    {(gw.sims || []).map((sim) => {
                      const isEditing = editingSim === sim.id;
                      const hrPct = sim.hourly_limit > 0 ? Math.min(100, Math.round((sim.hourly_sent / sim.hourly_limit) * 100)) : 0;
                      return (
                        <div key={sim.id} className="p-3 rounded-xl bg-slate-50 dark:bg-slate-950/80 border border-slate-200 dark:border-slate-800 space-y-2">
                          <div className="flex items-center justify-between gap-2">
                            <div className="flex items-center gap-2">
                              <span className="px-2 py-0.5 rounded bg-cyan-500/20 text-cyan-300 font-mono text-[11px] font-bold">SIM {sim.slot_index}</span>
                              <span className="text-xs font-semibold">{sim.carrier_name || 'Carrier'}</span>
                              <span className="text-[11px] font-mono text-slate-400">{sim.phone_number || 'No number set'}</span>
                            </div>
                            <div className="flex items-center gap-2">
                              {sim.enabled ? (
                                <span className="text-[10px] text-emerald-400 flex items-center gap-0.5"><CheckCircle2 className="w-3 h-3" /> Active</span>
                              ) : (
                                <span className="text-[10px] text-slate-500 flex items-center gap-0.5"><XCircle className="w-3 h-3" /> Disabled</span>
                              )}
                              <button onClick={() => isEditing ? setEditingSim(null) : openSimEdit(sim)} className="p-1 text-slate-400 hover:text-cyan-400" title="Edit SIM limits">
                                <Sliders className="w-3.5 h-3.5" />
                              </button>
                            </div>
                          </div>

                          <div className="flex items-center gap-3 text-[10px] text-slate-400">
                            <span>SubID: {sim.subscription_id}</span>
                            <span>Signal: {sim.signal_dbm ? `${sim.signal_dbm} dBm` : 'N/A'}</span>
                            <span>Hourly: {sim.hourly_sent}/{sim.hourly_limit}</span>
                            <span>Daily: {sim.daily_sent}/{sim.daily_limit}</span>
                          </div>
                          <div className="h-1.5 rounded-full bg-slate-800 overflow-hidden">
                            <div className={`h-full transition-all ${hrPct > 85 ? 'bg-red-500' : 'bg-cyan-500'}`} style={{ width: `${hrPct}%` }} />
                          </div>

                          {isEditing && (
                            <div className="pt-2 border-t border-slate-800 grid grid-cols-2 sm:grid-cols-4 gap-2 items-end">
                              <label className="flex items-center gap-1.5 text-xs">
                                <input type="checkbox" checked={simForm.enabled} onChange={(e) => setSimForm({ ...simForm, enabled: e.target.checked })} />
                                Enabled
                              </label>
                              <div>
                                <label className="text-[10px] text-slate-400">Phone #</label>
                                <input value={simForm.phone_number} onChange={(e) => setSimForm({ ...simForm, phone_number: e.target.value })} className={`${inputCls} w-full font-mono`} />
                              </div>
                              <div>
                                <label className="text-[10px] text-slate-400">Hourly Cap</label>
                                <input type="number" value={simForm.hourly_limit} onChange={(e) => setSimForm({ ...simForm, hourly_limit: Number(e.target.value) })} className={`${inputCls} w-full`} />
                              </div>
                              <div className="flex gap-1">
                                <div className="flex-1">
                                  <label className="text-[10px] text-slate-400">Daily Cap</label>
                                  <input type="number" value={simForm.daily_limit} onChange={(e) => setSimForm({ ...simForm, daily_limit: Number(e.target.value) })} className={`${inputCls} w-full`} />
                                </div>
                                <button onClick={() => saveSimEdit(sim.id)} className="self-end p-2 rounded-lg bg-emerald-600 hover:bg-emerald-500 text-white">
                                  <Save className="w-3.5 h-3.5" />
                                </button>
                              </div>
                            </div>
                          )}
                        </div>
                      );
                    })}
                  </div>
                </div>
              );
            })}
          </div>
        )}
      </div>
    </div>
  );
};
