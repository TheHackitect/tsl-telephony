import React, { useState } from 'react';
import {
  Send, Users, Pause, Play, XCircle, Trash2, MessageSquare, Sparkles, ShieldCheck,
} from 'lucide-react';
import { apiFetch } from '../api/client';
import type { Campaign, Pool } from '../types/telephony';
import { formatLastSeen, useNowTick } from '../utils/time';

interface CampaignsPageProps {
  pools: Pool[];
  campaigns: Campaign[];
  onRefresh: () => void;
  onNotify: (msg: string) => void;
}

export const CampaignsPage: React.FC<CampaignsPageProps> = ({
  pools, campaigns, onRefresh, onNotify,
}) => {
  const nowMs = useNowTick(5000);
  const [tab, setTab] = useState<'bulk' | 'single' | 'otp'>('bulk');
  const [busy, setBusy] = useState(false);

  // Single SMS
  const [singleTo, setSingleTo] = useState('+234');
  const [singleMsg, setSingleMsg] = useState('');
  const [singleMode, setSingleMode] = useState<'transactional' | 'otp' | 'marketing' | 'conversation'>('transactional');
  const [singlePool, setSinglePool] = useState('default');
  const [singleStrategy, setSingleStrategy] = useState('random');
  const [singleSimSlot, setSingleSimSlot] = useState(0);
  const [singleDelete, setSingleDelete] = useState(false);
  const [singleTrack, setSingleTrack] = useState(true);

  // Managed OTP
  const [otpTo, setOtpTo] = useState('+234');
  const [otpApp, setOtpApp] = useState('TSL Security');
  const [otpPool, setOtpPool] = useState('default');
  const [otpChallenge, setOtpChallenge] = useState('');
  const [otpVerifyCode, setOtpVerifyCode] = useState('');

  // Bulk Campaign
  const [campName, setCampName] = useState('');
  const [campPool, setCampPool] = useState('default');
  const [campStrategy, setCampStrategy] = useState('least_used');
  const [campTemplate, setCampTemplate] = useState('Hi {{name}}, thank you for choosing Thehackitect! Reply STOP anytime to opt out.');
  const [campRecipientsRaw, setCampRecipientsRaw] = useState('+2348030001111,Adaeze\n+2348090002222,Chinedu');
  const [campJitterMin, setCampJitterMin] = useState(2500);
  const [campJitterMax, setCampJitterMax] = useState(7000);
  const [campTrack, setCampTrack] = useState(true);
  const [campDelete, setCampDelete] = useState(false);

  const sendSingle = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    try {
      const res = await apiFetch('/api/v1/sms/send', {
        method: 'POST',
        body: JSON.stringify({
          to: singleTo,
          message: singleMsg,
          mode: singleMode,
          pool: singlePool,
          strategy: singleStrategy,
          sim_slot: singleSimSlot,
          delete_after_send: singleDelete,
          track_conversation: singleTrack,
        }),
      });
      onNotify(`Dispatched via ${res.routed_gateway} (SIM ${res.routed_sim_slot}${res.routed_carrier ? ' ' + res.routed_carrier : ''})`);
      setSingleMsg('');
      onRefresh();
    } catch (err: any) {
      onNotify(`Send failed: ${err.message}`);
    } finally {
      setBusy(false);
    }
  };

  const sendOtp = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    try {
      const res = await apiFetch('/api/v1/otp/send', {
        method: 'POST',
        body: JSON.stringify({
          to: otpTo,
          app_name: otpApp,
          pool: otpPool,
          strategy: 'random',
          delete_after_send: true,
        }),
      });
      setOtpChallenge(res.challenge_id || '');
      onNotify(`OTP sent via ${res.routed_gateway} SIM ${res.routed_sim_slot} (auto-delete ON). Challenge: ${res.challenge_id}`);
      onRefresh();
    } catch (err: any) {
      onNotify(`OTP send failed: ${err.message}`);
    } finally {
      setBusy(false);
    }
  };

  const verifyOtp = async () => {
    setBusy(true);
    try {
      await apiFetch('/api/v1/otp/verify', {
        method: 'POST',
        body: JSON.stringify({ to: otpTo, challenge_id: otpChallenge, code: otpVerifyCode }),
      });
      onNotify('OTP VERIFIED successfully!');
    } catch (err: any) {
      onNotify(`Verification failed: ${err.message}`);
    } finally {
      setBusy(false);
    }
  };

  const launchBulk = async (e: React.FormEvent) => {
    e.preventDefault();
    const recipients = campRecipientsRaw
      .split(/\r?\n/)
      .map((line) => line.trim())
      .filter(Boolean)
      .map((line) => {
        const [to, name] = line.split(',').map((x) => x.trim());
        return { to, name: name || '' };
      })
      .filter((r) => r.to.length >= 6);
    if (recipients.length === 0) {
      onNotify('Add at least one valid phone number (one per line, optionally "phone,name").');
      return;
    }
    setBusy(true);
    try {
      const res = await apiFetch('/api/v1/sms/bulk', {
        method: 'POST',
        body: JSON.stringify({
          name: campName || `Campaign ${new Date().toLocaleDateString()}`,
          pool: campPool,
          mode: 'marketing',
          strategy: campStrategy,
          template: campTemplate,
          recipients,
          jitter_min_ms: campJitterMin,
          jitter_max_ms: campJitterMax,
          track_conversation: campTrack,
          delete_after_send: campDelete,
        }),
      });
      onNotify(`Launched "${res.campaign.name}" for ${res.campaign.total_count} recipients (${res.campaign.opted_out_skipped} opted-out skipped).`);
      setCampName('');
      onRefresh();
    } catch (err: any) {
      onNotify(`Campaign failed: ${err.message}`);
    } finally {
      setBusy(false);
    }
  };

  const setCampaignState = async (id: string, status: 'running' | 'paused' | 'cancelled') => {
    await apiFetch(`/api/v1/campaigns/${id}/status`, { method: 'POST', body: JSON.stringify({ status }) });
    onNotify(`Campaign marked ${status}.`);
    onRefresh();
  };

  const inputCls = 'w-full bg-slate-100 dark:bg-slate-950 border border-slate-300 dark:border-slate-700 rounded-lg px-3 py-2 text-xs';

  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h2 className="text-xl font-bold flex items-center gap-2">
            <Send className="w-5 h-5 text-cyan-400" /> Smart Bulk Campaigns, Quick Send & Managed OTP
          </h2>
          <p className="text-xs text-slate-400">
            Anti-spam human-paced dispatch across multiple phones & SIMs with randomized jitter, automatic STOP opt-out filtering, and conversation follow-up.
          </p>
        </div>
        <div className="flex gap-1.5">
          {([
            ['bulk', 'Smart Bulk Campaigns'],
            ['single', 'Quick Single SMS'],
            ['otp', 'Managed OTP Studio'],
          ] as const).map(([k, lbl]) => (
            <button
              key={k}
              onClick={() => setTab(k)}
              className={`px-3 py-1.5 rounded-lg text-xs font-semibold ${tab === k ? 'bg-cyan-500 text-slate-950' : 'bg-slate-800 text-slate-300 hover:bg-slate-700'}`}
            >
              {lbl}
            </button>
          ))}
        </div>
      </div>

      {tab === 'bulk' && (
        <div className="grid grid-cols-1 lg:grid-cols-12 gap-5">
          <form onSubmit={launchBulk} className="lg:col-span-5 p-5 rounded-2xl bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 space-y-3.5">
            <div className="text-sm font-bold flex items-center gap-2"><Sparkles className="w-4 h-4 text-cyan-400" /> Launch Anti-Spam Bulk Campaign</div>
            <input value={campName} onChange={(e) => setCampName(e.target.value)} placeholder="Campaign Name (e.g. Q4 VIP Follow-up)" className={inputCls} />
            <div className="grid grid-cols-2 gap-2.5">
              <select value={campPool} onChange={(e) => setCampPool(e.target.value)} className={inputCls}>
                <option value="default">Pool: default</option>
                {pools.filter((p) => p.slug !== 'default').map((p) => (
                  <option key={p.id} value={p.slug}>Pool: {p.name}</option>
                ))}
              </select>
              <select value={campStrategy} onChange={(e) => setCampStrategy(e.target.value)} className={inputCls}>
                <option value="least_used">Least Used SIM (Anti-Spam)</option>
                <option value="random">Random Phone & SIM</option>
                <option value="round_robin">Strict Round-Robin</option>
                <option value="carrier_match">Carrier Match</option>
              </select>
            </div>
            <div>
              <label className="text-[11px] text-slate-400">Message Template (supports {'{{name}}'})</label>
              <textarea rows={3} value={campTemplate} onChange={(e) => setCampTemplate(e.target.value)} required className={`${inputCls} mt-1`} />
            </div>
            <div>
              <label className="text-[11px] text-slate-400">Recipients (one per line: <code>+23480...,Name</code>)</label>
              <textarea rows={4} value={campRecipientsRaw} onChange={(e) => setCampRecipientsRaw(e.target.value)} required className={`${inputCls} font-mono mt-1`} />
            </div>
            <div className="grid grid-cols-2 gap-2.5">
              <div>
                <label className="text-[11px] text-slate-400">Min Pacing Jitter (ms)</label>
                <input type="number" min={0} step={500} value={campJitterMin} onChange={(e) => setCampJitterMin(Number(e.target.value))} className={`${inputCls} mt-1`} />
              </div>
              <div>
                <label className="text-[11px] text-slate-400">Max Pacing Jitter (ms)</label>
                <input type="number" min={0} step={500} value={campJitterMax} onChange={(e) => setCampJitterMax(Number(e.target.value))} className={`${inputCls} mt-1`} />
              </div>
            </div>
            <div className="flex flex-wrap gap-4 text-xs">
              <label className="flex items-center gap-1.5 text-cyan-300">
                <input type="checkbox" checked={campTrack} onChange={(e) => setCampTrack(e.target.checked)} />
                <MessageSquare className="w-3.5 h-3.5" /> Track 2-Way Follow-Up Replies
              </label>
              <label className="flex items-center gap-1.5 text-amber-300">
                <input type="checkbox" checked={campDelete} onChange={(e) => setCampDelete(e.target.checked)} />
                <Trash2 className="w-3.5 h-3.5" /> Delete Sent From Phone
              </label>
            </div>
            <button disabled={busy} className="w-full py-2.5 rounded-xl bg-gradient-to-r from-cyan-500 to-emerald-500 text-slate-950 font-bold text-xs">
              {busy ? 'Starting...' : 'Start Paced Campaign'}
            </button>
          </form>

          <div className="lg:col-span-7 p-5 rounded-2xl bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 space-y-3">
            <div className="text-sm font-bold flex items-center gap-2"><Users className="w-4 h-4 text-emerald-400" /> Active & Historical Campaigns ({campaigns.length})</div>
            <div className="space-y-3 max-h-[540px] overflow-y-auto terminal-scroll">
              {campaigns.map((c) => {
                const pct = c.total_count > 0 ? Math.min(100, Math.round(((c.sent_count + c.failed_count) / c.total_count) * 100)) : 100;
                return (
                  <div key={c.id} className="p-4 rounded-xl bg-slate-50 dark:bg-slate-950/70 border border-slate-200 dark:border-slate-800 space-y-2.5">
                    <div className="flex items-center justify-between gap-2">
                      <div>
                        <div className="font-bold text-sm">{c.name}</div>
                        <div className="text-[11px] text-slate-400">
                          {c.strategy} • jitter {c.jitter_min_ms}-{c.jitter_max_ms}ms • {formatLastSeen(c.created_at, nowMs).relative}
                        </div>
                      </div>
                      <div className="flex items-center gap-1.5">
                        <span className={`px-2 py-0.5 rounded text-[10px] font-bold uppercase ${
                          c.status === 'running' ? 'bg-cyan-500/20 text-cyan-300' :
                          c.status === 'completed' ? 'bg-emerald-500/20 text-emerald-300' :
                          c.status === 'paused' ? 'bg-amber-500/20 text-amber-300' : 'bg-red-500/20 text-red-300'
                        }`}>
                          {c.status}
                        </span>
                        {c.status === 'running' && (
                          <button onClick={() => setCampaignState(c.id, 'paused')} className="p-1.5 rounded bg-amber-500/20 text-amber-300" title="Pause"><Pause className="w-3.5 h-3.5" /></button>
                        )}
                        {c.status === 'paused' && (
                          <button onClick={() => setCampaignState(c.id, 'running')} className="p-1.5 rounded bg-emerald-500/20 text-emerald-300" title="Resume"><Play className="w-3.5 h-3.5" /></button>
                        )}
                        {(c.status === 'running' || c.status === 'paused') && (
                          <button onClick={() => setCampaignState(c.id, 'cancelled')} className="p-1.5 rounded bg-red-500/20 text-red-300" title="Cancel"><XCircle className="w-3.5 h-3.5" /></button>
                        )}
                      </div>
                    </div>
                    <p className="text-xs text-slate-300 bg-slate-900/60 p-2 rounded-lg font-mono">{c.template}</p>
                    <div className="h-2 rounded-full bg-slate-800 overflow-hidden">
                      <div className="h-full bg-gradient-to-r from-cyan-500 to-emerald-400 transition-all" style={{ width: `${pct}%` }} />
                    </div>
                    <div className="flex flex-wrap gap-3 text-[11px] text-slate-400">
                      <span>Total: <b className="text-white">{c.total_count}</b></span>
                      <span>Sent: <b className="text-cyan-300">{c.sent_count}</b></span>
                      <span>Delivered: <b className="text-emerald-300">{c.delivered_count}</b></span>
                      <span>Replies: <b className="text-violet-300">{c.replied_count}</b></span>
                      <span>Failed: <b className="text-red-300">{c.failed_count}</b></span>
                      <span>Opt-Out Skipped: <b className="text-amber-300">{c.opted_out_skipped}</b></span>
                    </div>
                  </div>
                );
              })}
              {campaigns.length === 0 && <div className="text-center text-xs text-slate-500 py-8">No bulk campaigns launched yet.</div>}
            </div>
          </div>
        </div>
      )}

      {tab === 'single' && (
        <form onSubmit={sendSingle} className="max-w-xl p-5 rounded-2xl bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 space-y-3.5">
          <div className="text-sm font-bold">Quick Single SMS Dispatch</div>
          <div className="grid grid-cols-2 gap-3">
            <input value={singleTo} onChange={(e) => setSingleTo(e.target.value)} placeholder="Recipient (+234...)" required className={`${inputCls} font-mono`} />
            <select value={singleMode} onChange={(e) => {
              const v = e.target.value as any;
              setSingleMode(v);
              setSingleDelete(v === 'otp');
              setSingleTrack(v === 'marketing' || v === 'conversation');
            }} className={inputCls}>
              <option value="transactional">Mode: Transactional</option>
              <option value="otp">Mode: OTP (Auto-Delete)</option>
              <option value="marketing">Mode: Marketing</option>
              <option value="conversation">Mode: 2-Way Follow-Up</option>
            </select>
            <select value={singlePool} onChange={(e) => setSinglePool(e.target.value)} className={inputCls}>
              <option value="default">Pool: default</option>
              {pools.filter((p) => p.slug !== 'default').map((p) => <option key={p.id} value={p.slug}>Pool: {p.name}</option>)}
            </select>
            <select value={singleStrategy} onChange={(e) => setSingleStrategy(e.target.value)} className={inputCls}>
              <option value="random">Strategy: Random</option>
              <option value="round_robin">Strategy: Round-Robin</option>
              <option value="least_used">Strategy: Least Used</option>
              <option value="carrier_match">Strategy: Carrier Match</option>
            </select>
            <select value={singleSimSlot} onChange={(e) => setSingleSimSlot(Number(e.target.value))} className={`${inputCls} col-span-2`}>
              <option value={0}>SIM Slot: Auto</option>
              <option value={1}>SIM Slot 1</option>
              <option value={2}>SIM Slot 2</option>
            </select>
          </div>
          <textarea rows={3} value={singleMsg} onChange={(e) => setSingleMsg(e.target.value)} placeholder="Type SMS body..." required className={inputCls} />
          <div className="flex gap-4 text-xs">
            <label className="flex items-center gap-1.5 text-amber-300"><input type="checkbox" checked={singleDelete} onChange={(e) => setSingleDelete(e.target.checked)} /> Auto-delete from phone after send</label>
            <label className="flex items-center gap-1.5 text-cyan-300"><input type="checkbox" checked={singleTrack} onChange={(e) => setSingleTrack(e.target.checked)} /> Track follow-up thread</label>
          </div>
          <button disabled={busy} className="px-5 py-2.5 rounded-xl bg-cyan-500 text-slate-950 font-bold text-xs">
            {busy ? 'Dispatching...' : 'Dispatch SMS Now'}
          </button>
        </form>
      )}

      {tab === 'otp' && (
        <div className="grid grid-cols-1 md:grid-cols-2 gap-5">
          <form onSubmit={sendOtp} className="p-5 rounded-2xl bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 space-y-3.5">
            <div className="text-sm font-bold flex items-center gap-2"><ShieldCheck className="w-4 h-4 text-emerald-400" /> 1. Issue Auto-Deleting Managed OTP</div>
            <p className="text-xs text-slate-400">Generates a cryptographically random 6-digit code, dispatches via random pool phone/SIM, and immediately deletes the SMS from the sending phone.</p>
            <input value={otpTo} onChange={(e) => setOtpTo(e.target.value)} placeholder="Recipient (+234...)" required className={`${inputCls} font-mono`} />
            <input value={otpApp} onChange={(e) => setOtpApp(e.target.value)} placeholder="App Name" className={inputCls} />
            <select value={otpPool} onChange={(e) => setOtpPool(e.target.value)} className={inputCls}>
              <option value="default">Pool: default</option>
              {pools.filter((p) => p.slug !== 'default').map((p) => <option key={p.id} value={p.slug}>Pool: {p.name}</option>)}
            </select>
            <button disabled={busy} className="px-5 py-2.5 rounded-xl bg-emerald-500 text-slate-950 font-bold text-xs">
              Send Managed OTP (Auto-Delete ON)
            </button>
          </form>

          <div className="p-5 rounded-2xl bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 space-y-3.5">
            <div className="text-sm font-bold">2. Verify OTP Challenge</div>
            <input value={otpChallenge} onChange={(e) => setOtpChallenge(e.target.value)} placeholder="Challenge ID (auto-filled after send)" className={`${inputCls} font-mono`} />
            <input value={otpVerifyCode} onChange={(e) => setOtpVerifyCode(e.target.value)} placeholder="Enter 6-digit code received on phone" className={`${inputCls} font-mono tracking-widest`} />
            <button disabled={busy || !otpVerifyCode} onClick={verifyOtp} className="px-5 py-2.5 rounded-xl bg-cyan-500 text-slate-950 font-bold text-xs disabled:opacity-40">
              Verify Code
            </button>
          </div>
        </div>
      )}
    </div>
  );
};
