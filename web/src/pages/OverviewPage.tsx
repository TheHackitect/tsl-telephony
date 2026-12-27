import React, { useMemo } from 'react';
import {
  Radio, Smartphone, Send, CheckCircle2, Trash2, MessageSquare, ShieldAlert,
  Activity, Battery, Wifi, RefreshCw, ArrowDownLeft, ArrowUpRight,
} from 'lucide-react';
import { ResponsiveContainer, BarChart, Bar, XAxis, YAxis, Tooltip, CartesianGrid } from 'recharts';
import type { AnalyticsSummary, Gateway, Pool, SMSMessage } from '../types/telephony';
import { formatLastSeen, useNowTick } from '../utils/time';

interface OverviewPageProps {
  summary: AnalyticsSummary | null;
  gateways: Gateway[];
  pools: Pool[];
  messages: SMSMessage[];
  onRefresh: () => void;
  onNavigate: (tab: string) => void;
}

export const OverviewPage: React.FC<OverviewPageProps> = ({
  summary, gateways, pools, messages, onRefresh, onNavigate,
}) => {
  const nowMs = useNowTick(5000);

  const chartData = useMemo(() => {
    const byMode: Record<string, { name: string; outbound: number; inbound: number; deleted: number }> = {
      otp: { name: 'OTP', outbound: 0, inbound: 0, deleted: 0 },
      transactional: { name: 'Transactional', outbound: 0, inbound: 0, deleted: 0 },
      marketing: { name: 'Marketing', outbound: 0, inbound: 0, deleted: 0 },
      conversation: { name: '2-Way Chat', outbound: 0, inbound: 0, deleted: 0 },
    };
    for (const m of messages) {
      const k = byMode[m.mode] ? m.mode : 'transactional';
      if (m.direction === 'inbound') byMode[k].inbound++;
      else byMode[k].outbound++;
      if (m.deleted_from_device) byMode[k].deleted++;
    }
    return Object.values(byMode);
  }, [messages]);

  const deliveryRate = summary && summary.sent_24h > 0
    ? Math.round((summary.delivered_24h / summary.sent_24h) * 100)
    : 100;

  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h2 className="text-xl font-bold flex items-center gap-2">
            <Activity className="w-5 h-5 text-cyan-400" /> Live Telephony Operations Hub
          </h2>
          <p className="text-xs text-slate-400">
            Real-time Android multi-SIM fleet status, OTP auto-deletion verification, and two-way SMS analytics.
          </p>
        </div>
        <button
          onClick={onRefresh}
          className="flex items-center gap-1.5 px-3.5 py-2 rounded-xl bg-slate-800 hover:bg-slate-700 text-xs font-medium text-slate-100"
        >
          <RefreshCw className="w-3.5 h-3.5" /> Refresh Telemetry
        </button>
      </div>

      {/* KPI Grid */}
      <div className="grid grid-cols-2 lg:grid-cols-4 gap-3.5">
        <div onClick={() => onNavigate('gateways')} className="cursor-pointer p-4 rounded-2xl bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 hover:border-cyan-500/50 transition-colors">
          <div className="flex items-center justify-between text-xs text-slate-400">
            <span>Online Phone Fleet</span>
            <Smartphone className="w-4 h-4 text-cyan-400" />
          </div>
          <div className="mt-2 flex items-baseline gap-2">
            <span className="text-2xl font-bold text-cyan-400">{summary?.gateways_online ?? 0}</span>
            <span className="text-xs text-slate-500">/ {summary?.gateways_total ?? 0} enrolled</span>
          </div>
          <div className="text-[11px] text-emerald-400 mt-1">{summary?.active_sims_online ?? 0} active SIM(s) ready across {pools.length} pools</div>
        </div>

        <div onClick={() => onNavigate('campaigns')} className="cursor-pointer p-4 rounded-2xl bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 hover:border-emerald-500/50 transition-colors">
          <div className="flex items-center justify-between text-xs text-slate-400">
            <span>SMS Dispatched (24h)</span>
            <Send className="w-4 h-4 text-emerald-400" />
          </div>
          <div className="mt-2 flex items-baseline gap-2">
            <span className="text-2xl font-bold text-emerald-400">{summary?.sent_24h ?? 0}</span>
            <span className="text-xs text-slate-400">({deliveryRate}% delivered)</span>
          </div>
          <div className="text-[11px] text-slate-400 mt-1">{summary?.failed_24h ?? 0} failed • {summary?.total_messages ?? 0} lifetime</div>
        </div>

        <div className="p-4 rounded-2xl bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800">
          <div className="flex items-center justify-between text-xs text-slate-400">
            <span>OTPs & Auto-Purged</span>
            <Trash2 className="w-4 h-4 text-amber-400" />
          </div>
          <div className="mt-2 flex items-baseline gap-2">
            <span className="text-2xl font-bold text-amber-300">{summary?.otp_24h ?? 0}</span>
            <span className="text-xs text-emerald-400">{summary?.deleted_from_device_24h ?? 0} deleted</span>
          </div>
          <div className="text-[11px] text-slate-400 mt-1">Zero-trace OTP purge on gateway phones</div>
        </div>

        <div onClick={() => onNavigate('conversations')} className="cursor-pointer p-4 rounded-2xl bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 hover:border-violet-500/50 transition-colors">
          <div className="flex items-center justify-between text-xs text-slate-400">
            <span>2-Way Replies & DND</span>
            <MessageSquare className="w-4 h-4 text-violet-400" />
          </div>
          <div className="mt-2 flex items-baseline gap-2">
            <span className="text-2xl font-bold text-violet-300">{summary?.unread_conversations ?? 0}</span>
            <span className="text-xs text-slate-400">unread ({summary?.open_conversations ?? 0} open)</span>
          </div>
          <div className="text-[11px] text-rose-400 mt-1 flex items-center gap-1">
            <ShieldAlert className="w-3 h-3" /> {summary?.suppressed_numbers ?? 0} STOP/DND opted out
          </div>
        </div>
      </div>

      {/* Chart + Live Phone Fleet */}
      <div className="grid grid-cols-1 lg:grid-cols-12 gap-5">
        <div className="lg:col-span-7 p-5 rounded-2xl bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800">
          <div className="text-sm font-bold mb-3 flex items-center justify-between">
            <span>Traffic Breakdown by Message Mode</span>
            <span className="text-[11px] text-slate-400 font-normal">Live from recent dispatches</span>
          </div>
          <div className="h-56">
            <ResponsiveContainer width="100%" height="100%">
              <BarChart data={chartData}>
                <CartesianGrid strokeDasharray="3 3" stroke="#1e293b" />
                <XAxis dataKey="name" stroke="#94a3b8" fontSize={11} />
                <YAxis stroke="#94a3b8" fontSize={11} allowDecimals={false} />
                <Tooltip contentStyle={{ backgroundColor: '#0f172a', borderColor: '#334155', fontSize: 12 }} />
                <Bar dataKey="outbound" name="Outbound" fill="#06b6d4" radius={[6, 6, 0, 0]} />
                <Bar dataKey="inbound" name="Inbound Replies" fill="#a855f7" radius={[6, 6, 0, 0]} />
                <Bar dataKey="deleted" name="Auto-Deleted OTP" fill="#10b981" radius={[6, 6, 0, 0]} />
              </BarChart>
            </ResponsiveContainer>
          </div>
        </div>

        <div className="lg:col-span-5 p-5 rounded-2xl bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 space-y-3">
          <div className="flex items-center justify-between">
            <span className="text-sm font-bold flex items-center gap-1.5"><Radio className="w-4 h-4 text-emerald-400" /> Connected Gateway Phones</span>
            <button onClick={() => onNavigate('gateways')} className="text-xs text-cyan-400 hover:underline">Manage Fleet</button>
          </div>
          {gateways.length === 0 ? (
            <div className="p-6 text-center rounded-xl bg-slate-950/60 border border-dashed border-slate-800 text-xs text-slate-400 space-y-2">
              <p>No Android gateway phones enrolled yet.</p>
              <button onClick={() => onNavigate('gateways')} className="px-3 py-1.5 rounded-lg bg-cyan-500 text-slate-950 font-semibold">
                Generate Enrollment Code
              </button>
            </div>
          ) : (
            <div className="space-y-2.5 max-h-60 overflow-y-auto terminal-scroll pr-1">
              {gateways.map((gw) => {
                const seen = formatLastSeen(gw.last_seen_at, nowMs);
                return (
                  <div key={gw.id} className="p-3 rounded-xl bg-slate-50 dark:bg-slate-950/70 border border-slate-200 dark:border-slate-800">
                    <div className="flex items-center justify-between gap-2">
                      <div className="flex items-center gap-2 min-w-0">
                        <span className={`w-2.5 h-2.5 rounded-full shrink-0 ${gw.online ? 'bg-emerald-400 animate-pulse' : 'bg-slate-600'}`} />
                        <span className="text-xs font-bold truncate">{gw.name}</span>
                      </div>
                      <div className="flex items-center gap-2 text-[11px] text-slate-400">
                        <span className="flex items-center gap-0.5"><Battery className="w-3 h-3" /> {gw.battery_pct}%</span>
                        <span className="flex items-center gap-0.5"><Wifi className="w-3 h-3" /> {gw.network_type || 'NET'}</span>
                      </div>
                    </div>
                    <div className="flex flex-wrap items-center gap-1.5 mt-2">
                      {(gw.sims || []).map((s) => (
                        <span key={s.id} className={`text-[10px] px-2 py-0.5 rounded-full font-mono border ${s.enabled ? 'bg-cyan-500/10 border-cyan-500/30 text-cyan-300' : 'bg-slate-800 border-slate-700 text-slate-500'}`}>
                          SIM {s.slot_index}: {s.carrier_name || 'Unknown'} ({s.hourly_sent}/{s.hourly_limit}/hr)
                        </span>
                      ))}
                    </div>
                    <div className="text-[10px] text-slate-500 mt-1.5">Last seen: {seen.combined}</div>
                  </div>
                );
              })}
            </div>
          )}
        </div>
      </div>

      {/* Live Recent Messages Log */}
      <div className="p-5 rounded-2xl bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 space-y-3">
        <div className="flex items-center justify-between">
          <h3 className="text-sm font-bold">Real-Time SMS Dispatch & Inbound Stream</h3>
          <span className="text-[11px] text-slate-400">{messages.length} recent records</span>
        </div>
        <div className="overflow-x-auto">
          <table className="w-full text-left text-xs">
            <thead className="text-[11px] uppercase text-slate-400 border-b border-slate-200 dark:border-slate-800">
              <tr>
                <th className="py-2 pr-3">Dir / Mode</th>
                <th className="py-2 pr-3">Number</th>
                <th className="py-2 pr-3">Message</th>
                <th className="py-2 pr-3">Routed Phone / SIM</th>
                <th className="py-2 pr-3">Status & Purge</th>
                <th className="py-2">Time</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-200/60 dark:divide-slate-800/70">
              {messages.slice(0, 25).map((m) => (
                <tr key={m.id} className="hover:bg-slate-50 dark:hover:bg-slate-950/50">
                  <td className="py-2.5 pr-3 whitespace-nowrap">
                    <span className={`inline-flex items-center gap-1 px-2 py-0.5 rounded-full text-[10px] font-semibold ${
                      m.direction === 'inbound' ? 'bg-violet-500/20 text-violet-300' : 'bg-cyan-500/15 text-cyan-300'
                    }`}>
                      {m.direction === 'inbound' ? <ArrowDownLeft className="w-3 h-3" /> : <ArrowUpRight className="w-3 h-3" />}
                      {m.mode}
                    </span>
                  </td>
                  <td className="py-2.5 pr-3 font-mono text-[11px] whitespace-nowrap">
                    {m.direction === 'inbound' ? m.from_number : m.to_number}
                  </td>
                  <td className="py-2.5 pr-3 max-w-xs truncate text-slate-300" title={m.body}>{m.body}</td>
                  <td className="py-2.5 pr-3 whitespace-nowrap text-[11px] text-slate-400">
                    {m.gateway_name || '—'} {m.sim_slot > 0 ? `• SIM ${m.sim_slot}` : ''} {m.carrier_name ? `(${m.carrier_name})` : ''}
                  </td>
                  <td className="py-2.5 pr-3 whitespace-nowrap">
                    <div className="flex items-center gap-1.5">
                      <span className={`px-2 py-0.5 rounded text-[10px] font-bold uppercase ${
                        m.status === 'delivered' || m.status === 'sent' || m.status === 'received'
                          ? 'bg-emerald-500/15 text-emerald-300'
                          : m.status === 'failed'
                            ? 'bg-red-500/20 text-red-300'
                            : 'bg-amber-500/15 text-amber-300'
                      }`}>
                        {m.status}
                      </span>
                      {m.deleted_from_device && (
                        <span title={m.delete_note || 'Purged from phone SMS DB'} className="inline-flex items-center gap-0.5 px-1.5 py-0.5 rounded bg-emerald-500/20 text-emerald-300 text-[10px] font-medium">
                          <CheckCircle2 className="w-3 h-3" /> Purged
                        </span>
                      )}
                      {m.delete_after_send && !m.deleted_from_device && m.status !== 'dispatched' && (
                        <span title={m.delete_note || 'Auto-delete requested'} className="px-1.5 py-0.5 rounded bg-amber-500/15 text-amber-300 text-[10px]">
                          Purge Pending/NA
                        </span>
                      )}
                    </div>
                  </td>
                  <td className="py-2.5 text-[11px] text-slate-400 whitespace-nowrap">
                    {formatLastSeen(m.created_at, nowMs).relative}
                  </td>
                </tr>
              ))}
              {messages.length === 0 && (
                <tr>
                  <td colSpan={6} className="py-8 text-center text-slate-500">No SMS traffic yet. Enroll a phone gateway or run a test from API Docs.</td>
                </tr>
              )}
            </tbody>
          </table>
        </div>
      </div>
    </div>
  );
};
