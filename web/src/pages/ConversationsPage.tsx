import React, { useEffect, useState } from 'react';
import {
  MessageSquare, Send, ShieldOff, CheckCircle2, Trash2, Plus, Smartphone,
} from 'lucide-react';
import { apiFetch } from '../api/client';
import type { Conversation, SMSMessage, SuppressionEntry } from '../types/telephony';
import { formatLastSeen, useNowTick } from '../utils/time';

interface ConversationsPageProps {
  conversations: Conversation[];
  suppressions: SuppressionEntry[];
  onRefresh: () => void;
  onNotify: (msg: string) => void;
}

export const ConversationsPage: React.FC<ConversationsPageProps> = ({
  conversations, suppressions, onRefresh, onNotify,
}) => {
  const nowMs = useNowTick(5000);
  const [subTab, setSubTab] = useState<'inbox' | 'suppression'>('inbox');
  const [selectedId, setSelectedId] = useState<string>('');
  const [threadMessages, setThreadMessages] = useState<SMSMessage[]>([]);
  const [replyText, setReplyText] = useState('');
  const [sending, setSending] = useState(false);

  const [newSuppressPhone, setNewSuppressPhone] = useState('');
  const [newSuppressReason, setNewSuppressReason] = useState('manual_dnd');

  const selectedConv = conversations.find((c) => c.id === selectedId) || conversations[0] || null;

  const loadThread = async (id: string) => {
    if (!id) return;
    try {
      const res = await apiFetch<{ messages: SMSMessage[] }>(`/api/v1/conversations/${id}/messages`);
      setThreadMessages([...(res.messages || [])].reverse());
    } catch {
      // ignore
    }
  };

  useEffect(() => {
    if (selectedConv) {
      setSelectedId(selectedConv.id);
      loadThread(selectedConv.id);
    }
  }, [selectedConv?.id, conversations.length]);

  const sendReply = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!selectedConv || !replyText.trim()) return;
    setSending(true);
    try {
      await apiFetch(`/api/v1/conversations/${selectedConv.id}/reply`, {
        method: 'POST',
        body: JSON.stringify({ message: replyText }),
      });
      setReplyText('');
      await loadThread(selectedConv.id);
      onRefresh();
    } catch (err: any) {
      onNotify(`Reply failed: ${err.message}`);
    } finally {
      setSending(false);
    }
  };

  const markResolved = async (id: string) => {
    await apiFetch(`/api/v1/conversations/${id}`, {
      method: 'PATCH',
      body: JSON.stringify({ status: 'resolved', mark_read: true }),
    });
    onNotify('Conversation marked resolved.');
    onRefresh();
  };

  const addSuppression = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!newSuppressPhone.trim()) return;
    await apiFetch('/api/v1/suppression', {
      method: 'POST',
      body: JSON.stringify({ phone_number: newSuppressPhone, reason: newSuppressReason }),
    });
    setNewSuppressPhone('');
    onNotify('Added to STOP/DND suppression list.');
    onRefresh();
  };

  const removeSuppression = async (phone: string) => {
    await apiFetch(`/api/v1/suppression/${encodeURIComponent(phone)}`, { method: 'DELETE' });
    onRefresh();
  };

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h2 className="text-xl font-bold flex items-center gap-2">
            <MessageSquare className="w-5 h-5 text-cyan-400" /> Two-Way SMS Follow-Up Inbox & Opt-Out Guard
          </h2>
          <p className="text-xs text-slate-400">
            Every outbound marketing/support message & inbound customer reply is threaded automatically with sticky SIM routing. Replies of "STOP" auto-suppress future campaigns.
          </p>
        </div>
        <div className="flex gap-1.5">
          <button onClick={() => setSubTab('inbox')} className={`px-3 py-1.5 rounded-lg text-xs font-semibold ${subTab === 'inbox' ? 'bg-cyan-500 text-slate-950' : 'bg-slate-800 text-slate-300'}`}>
            Inbox ({conversations.length})
          </button>
          <button onClick={() => setSubTab('suppression')} className={`px-3 py-1.5 rounded-lg text-xs font-semibold ${subTab === 'suppression' ? 'bg-rose-500 text-white' : 'bg-slate-800 text-slate-300'}`}>
            STOP / DND List ({suppressions.length})
          </button>
        </div>
      </div>

      {subTab === 'inbox' ? (
        <div className="grid grid-cols-1 lg:grid-cols-12 gap-4 min-h-[520px]">
          {/* Thread List */}
          <div className="lg:col-span-4 rounded-2xl bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 overflow-hidden flex flex-col">
            <div className="p-3 border-b border-slate-200 dark:border-slate-800 text-xs font-bold text-slate-400">
              Tracked Conversations ({conversations.length})
            </div>
            <div className="flex-1 overflow-y-auto terminal-scroll divide-y divide-slate-800/70">
              {conversations.map((c) => {
                const active = selectedConv?.id === c.id;
                return (
                  <button
                    key={c.id}
                    onClick={() => { setSelectedId(c.id); loadThread(c.id); }}
                    className={`w-full text-left p-3.5 transition-colors ${active ? 'bg-cyan-500/15' : 'hover:bg-slate-950/60'}`}
                  >
                    <div className="flex items-center justify-between gap-2">
                      <span className="font-mono font-bold text-xs">{c.contact_name || c.phone_number}</span>
                      {c.unread_count > 0 && (
                        <span className="px-1.5 py-0.5 rounded-full bg-cyan-500 text-slate-950 text-[10px] font-bold">{c.unread_count}</span>
                      )}
                    </div>
                    {c.contact_name && <div className="text-[10px] font-mono text-slate-400">{c.phone_number}</div>}
                    <div className="text-xs text-slate-400 truncate mt-1">{c.last_message_preview}</div>
                    <div className="flex items-center justify-between mt-1.5 text-[10px] text-slate-500">
                      <span className="uppercase">{c.status}</span>
                      <span>{formatLastSeen(c.last_message_at, nowMs).relative}</span>
                    </div>
                  </button>
                );
              })}
              {conversations.length === 0 && (
                <div className="p-8 text-center text-xs text-slate-500">No tracked conversations yet.</div>
              )}
            </div>
          </div>

          {/* Chat Pane */}
          <div className="lg:col-span-8 rounded-2xl bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 flex flex-col overflow-hidden">
            {selectedConv ? (
              <>
                <div className="p-4 border-b border-slate-200 dark:border-slate-800 flex flex-wrap items-center justify-between gap-2">
                  <div>
                    <div className="font-bold text-sm">{selectedConv.contact_name || selectedConv.phone_number}</div>
                    <div className="text-[11px] font-mono text-slate-400 flex items-center gap-2">
                      <span>{selectedConv.phone_number}</span>
                      <span className="text-cyan-400 flex items-center gap-1"><Smartphone className="w-3 h-3" /> Sticky SIM {selectedConv.sticky_sim_slot || 1}</span>
                      <span className={`px-1.5 py-0.5 rounded text-[10px] ${selectedConv.status === 'opted_out' ? 'bg-rose-500/20 text-rose-300' : 'bg-emerald-500/15 text-emerald-300'}`}>
                        {selectedConv.status}
                      </span>
                    </div>
                  </div>
                  {selectedConv.status !== 'resolved' && (
                    <button onClick={() => markResolved(selectedConv.id)} className="flex items-center gap-1 px-3 py-1.5 rounded-lg bg-slate-800 hover:bg-slate-700 text-xs">
                      <CheckCircle2 className="w-3.5 h-3.5 text-emerald-400" /> Resolve
                    </button>
                  )}
                </div>

                <div className="flex-1 p-4 space-y-3 overflow-y-auto terminal-scroll max-h-[380px] bg-slate-950/40">
                  {threadMessages.map((m) => (
                    <div key={m.id} className={`flex ${m.direction === 'outbound' ? 'justify-end' : 'justify-start'}`}>
                      <div className={`max-w-[78%] rounded-2xl px-3.5 py-2.5 text-xs space-y-1 ${
                        m.direction === 'outbound'
                          ? 'bg-cyan-600/25 border border-cyan-500/30 text-slate-100'
                          : 'bg-slate-800 border border-slate-700 text-slate-100'
                      }`}>
                        <div className="whitespace-pre-wrap">{m.body}</div>
                        <div className="text-[10px] text-slate-400 flex items-center justify-between gap-3">
                          <span>{m.gateway_name ? `${m.gateway_name} SIM ${m.sim_slot}` : m.direction}</span>
                          <span>{m.status} • {formatLastSeen(m.created_at, nowMs).relative}</span>
                        </div>
                      </div>
                    </div>
                  ))}
                </div>

                <form onSubmit={sendReply} className="p-3 border-t border-slate-200 dark:border-slate-800 flex gap-2">
                  <input
                    value={replyText}
                    onChange={(e) => setReplyText(e.target.value)}
                    placeholder={selectedConv.status === 'opted_out' ? 'Recipient opted out (STOP) — reply only for support' : 'Write follow-up reply (routes via same sticky phone/SIM)...'}
                    className="flex-1 bg-slate-100 dark:bg-slate-950 border border-slate-300 dark:border-slate-700 rounded-xl px-3.5 py-2 text-xs"
                  />
                  <button disabled={sending || !replyText.trim()} className="flex items-center gap-1.5 px-4 py-2 rounded-xl bg-cyan-500 text-slate-950 font-bold text-xs disabled:opacity-40">
                    <Send className="w-3.5 h-3.5" /> Reply
                  </button>
                </form>
              </>
            ) : (
              <div className="flex-1 flex items-center justify-center text-xs text-slate-500 p-8">
                Select a conversation thread to view messages and send sticky-SIM replies.
              </div>
            )}
          </div>
        </div>
      ) : (
        <div className="p-5 rounded-2xl bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 space-y-4">
          <div className="text-sm font-bold flex items-center gap-2"><ShieldOff className="w-4 h-4 text-rose-400" /> STOP / Unsubscribe Suppression List</div>
          <form onSubmit={addSuppression} className="flex flex-wrap gap-2">
            <input value={newSuppressPhone} onChange={(e) => setNewSuppressPhone(e.target.value)} placeholder="+23480..." className="bg-slate-950 border border-slate-700 rounded-lg px-3 py-2 text-xs font-mono" required />
            <input value={newSuppressReason} onChange={(e) => setNewSuppressReason(e.target.value)} placeholder="Reason" className="bg-slate-950 border border-slate-700 rounded-lg px-3 py-2 text-xs" />
            <button className="flex items-center gap-1 px-4 py-2 rounded-lg bg-rose-600 hover:bg-rose-500 text-white text-xs font-semibold"><Plus className="w-3.5 h-3.5" /> Add DND</button>
          </form>
          <div className="divide-y divide-slate-800">
            {suppressions.map((s) => (
              <div key={s.phone_number} className="py-2.5 flex items-center justify-between text-xs">
                <div>
                  <span className="font-mono font-bold text-rose-300">{s.phone_number}</span>
                  <span className="ml-3 text-slate-400">{s.reason} ({s.source})</span>
                </div>
                <button onClick={() => removeSuppression(s.phone_number)} className="p-1.5 text-slate-400 hover:text-emerald-400" title="Remove opt-out"><Trash2 className="w-3.5 h-3.5" /></button>
              </div>
            ))}
            {suppressions.length === 0 && <div className="py-6 text-center text-xs text-slate-500">No opted-out numbers yet.</div>}
          </div>
        </div>
      )}
    </div>
  );
};
