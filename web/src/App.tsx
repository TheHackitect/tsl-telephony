import React, { useCallback, useEffect, useState } from 'react';
import {
  Radio, Activity, Smartphone, Send, MessageSquare, Code2, ShieldCheck, Rocket,
  LogOut, Sun, Moon, Menu, X, Wifi,
} from 'lucide-react';
import { AdminSocket, apiFetch, clearTokens, getAccessToken } from './api/client';
import type {
  AnalyticsSummary, APIKey, Campaign, Conversation, Gateway, GatewayToken,
  Pool, SMSMessage, SuppressionEntry, User, Webhook,
} from './types/telephony';
import { AuthPage } from './pages/AuthPage';
import { OverviewPage } from './pages/OverviewPage';
import { GatewaysPage } from './pages/GatewaysPage';
import { CampaignsPage } from './pages/CampaignsPage';
import { ConversationsPage } from './pages/ConversationsPage';
import { ApiDocsPage } from './pages/ApiDocsPage';
import { SecurityAdminPage } from './pages/SecurityAdminPage';
import { VPSDeployPage } from './pages/VPSDeployPage';

type NavTab = 'overview' | 'gateways' | 'campaigns' | 'conversations' | 'apidocs' | 'security' | 'deploy';

export default function App() {
  const [user, setUser] = useState<User | null>(null);
  const [checkingAuth, setCheckingAuth] = useState(true);
  const [showPreAuthDeploy, setShowPreAuthDeploy] = useState(false);

  const [tab, setTab] = useState<NavTab>('overview');
  const [dark, setDark] = useState(true);
  const [mobileMenu, setMobileMenu] = useState(false);
  const [wsLive, setWsLive] = useState(false);
  const [toast, setToast] = useState('');

  const [summary, setSummary] = useState<AnalyticsSummary | null>(null);
  const [pools, setPools] = useState<Pool[]>([]);
  const [gateways, setGateways] = useState<Gateway[]>([]);
  const [tokens, setTokens] = useState<GatewayToken[]>([]);
  const [messages, setMessages] = useState<SMSMessage[]>([]);
  const [campaigns, setCampaigns] = useState<Campaign[]>([]);
  const [conversations, setConversations] = useState<Conversation[]>([]);
  const [suppressions, setSuppressions] = useState<SuppressionEntry[]>([]);
  const [apiKeys, setApiKeys] = useState<APIKey[]>([]);
  const [webhooks, setWebhooks] = useState<Webhook[]>([]);

  const notify = useCallback((msg: string) => {
    setToast(msg);
    window.setTimeout(() => setToast((cur) => (cur === msg ? '' : cur)), 4500);
  }, []);

  useEffect(() => {
    document.documentElement.classList.toggle('dark', dark);
  }, [dark]);

  useEffect(() => {
    const tok = getAccessToken();
    if (!tok) {
      setCheckingAuth(false);
      return;
    }
    apiFetch<{ user: User }>('/api/v1/auth/me')
      .then((res) => setUser(res.user))
      .catch(() => clearTokens())
      .finally(() => setCheckingAuth(false));
  }, []);

  const loadAll = useCallback(async () => {
    if (!user) return;
    const [sumR, poolR, gwR, tokR, msgR, campR, convR, supR, keyR, whR] = await Promise.all([
      apiFetch<AnalyticsSummary>('/api/v1/analytics/summary').catch(() => null),
      apiFetch<{ pools: Pool[] }>('/api/v1/pools').catch(() => ({ pools: [] })),
      apiFetch<{ gateways: Gateway[] }>('/api/v1/gateways').catch(() => ({ gateways: [] })),
      apiFetch<{ tokens: GatewayToken[] }>('/api/v1/gateway-tokens').catch(() => ({ tokens: [] })),
      apiFetch<{ messages: SMSMessage[] }>('/api/v1/messages?limit=80').catch(() => ({ messages: [] })),
      apiFetch<{ campaigns: Campaign[] }>('/api/v1/campaigns').catch(() => ({ campaigns: [] })),
      apiFetch<{ conversations: Conversation[] }>('/api/v1/conversations?status=all&limit=100').catch(() => ({ conversations: [] })),
      apiFetch<{ suppressions: SuppressionEntry[] }>('/api/v1/suppression').catch(() => ({ suppressions: [] })),
      apiFetch<{ api_keys: APIKey[] }>('/api/v1/api-keys').catch(() => ({ api_keys: [] })),
      apiFetch<{ webhooks: Webhook[] }>('/api/v1/webhooks').catch(() => ({ webhooks: [] })),
    ]);
    if (sumR) setSummary(sumR);
    setPools(poolR.pools || []);
    setGateways(gwR.gateways || []);
    setTokens(tokR.tokens || []);
    setMessages(msgR.messages || []);
    setCampaigns(campR.campaigns || []);
    setConversations(convR.conversations || []);
    setSuppressions(supR.suppressions || []);
    setApiKeys(keyR.api_keys || []);
    setWebhooks(whR.webhooks || []);
  }, [user]);

  useEffect(() => {
    if (!user) return;
    loadAll();
    const sock = new AdminSocket(
      (ev) => {
        if (
          ev.type.startsWith('gateway.') ||
          ev.type.startsWith('sms.') ||
          ev.type.startsWith('campaign.')
        ) {
          loadAll();
        }
      },
      setWsLive,
    );
    sock.connect();
    const poll = window.setInterval(loadAll, 20000);
    return () => {
      sock.disconnect();
      window.clearInterval(poll);
    };
  }, [user, loadAll]);

  const logout = async () => {
    await apiFetch('/api/v1/auth/logout', { method: 'POST' }).catch(() => {});
    clearTokens();
    setUser(null);
  };

  if (checkingAuth) {
    return (
      <div className="min-h-screen bg-[#050914] text-cyan-400 flex items-center justify-center text-sm font-mono">
        Connecting to TSL Telephony...
      </div>
    );
  }

  if (!user) {
    if (showPreAuthDeploy && window.telephonyDesktop) {
      return (
        <div className="min-h-screen bg-[#050914] text-slate-100 p-6 max-w-6xl mx-auto space-y-4">
          <button onClick={() => setShowPreAuthDeploy(false)} className="px-3 py-1.5 rounded-lg bg-slate-800 text-xs">← Back to Sign In</button>
          <VPSDeployPage onServerReady={() => setShowPreAuthDeploy(false)} />
        </div>
      );
    }
    return <AuthPage onAuthenticated={setUser} onOpenDeployer={() => setShowPreAuthDeploy(true)} />;
  }

  const unreadTotal = conversations.reduce((acc, c) => acc + (c.unread_count || 0), 0);

  const navItems: { key: NavTab; label: string; icon: React.ReactNode; badge?: number }[] = [
    { key: 'overview', label: 'Operations Hub', icon: <Activity className="w-4 h-4" /> },
    { key: 'gateways', label: 'Phones & Pools', icon: <Smartphone className="w-4 h-4" />, badge: summary?.gateways_online },
    { key: 'campaigns', label: 'Send & Bulk SMS', icon: <Send className="w-4 h-4" /> },
    { key: 'conversations', label: '2-Way Inbox', icon: <MessageSquare className="w-4 h-4" />, badge: unreadTotal || undefined },
    { key: 'apidocs', label: 'Dynamic API Docs', icon: <Code2 className="w-4 h-4" /> },
    { key: 'security', label: 'API Keys & Admin', icon: <ShieldCheck className="w-4 h-4" /> },
    { key: 'deploy', label: 'VPS Auto-Deploy', icon: <Rocket className="w-4 h-4" /> },
  ];

  return (
    <div className="min-h-screen flex bg-slate-100 dark:bg-[#050914] text-slate-900 dark:text-slate-100">
      {/* Sidebar */}
      <aside className={`fixed lg:static inset-y-0 left-0 z-40 w-64 bg-white dark:bg-[#080f20] border-r border-slate-200 dark:border-slate-800/80 flex flex-col transition-transform ${mobileMenu ? 'translate-x-0' : '-translate-x-full lg:translate-x-0'}`}>
        <div className="p-4 border-b border-slate-200 dark:border-slate-800 flex items-center justify-between">
          <div className="flex items-center gap-2.5">
            <div className="w-9 h-9 rounded-xl bg-gradient-to-br from-cyan-500 to-emerald-500 flex items-center justify-center shadow-lg shadow-cyan-500/20">
              <Radio className="w-5 h-5 text-slate-950" />
            </div>
            <div>
              <div className="font-bold text-sm tracking-tight">TSL Telephony</div>
              <div className="text-[10px] text-cyan-400 font-mono">v1.0.1 • SMS Ecosystem</div>
            </div>
          </div>
          <button onClick={() => setMobileMenu(false)} className="lg:hidden p-1 text-slate-400"><X className="w-5 h-5" /></button>
        </div>

        <nav className="flex-1 p-3 space-y-1 overflow-y-auto">
          {navItems.map((item) => {
            const active = tab === item.key;
            return (
              <button
                key={item.key}
                onClick={() => { setTab(item.key); setMobileMenu(false); }}
                className={`w-full flex items-center justify-between px-3 py-2.5 rounded-xl text-xs font-semibold transition-all ${
                  active
                    ? 'bg-gradient-to-r from-cyan-500/20 to-emerald-500/10 text-cyan-300 border border-cyan-500/30'
                    : 'text-slate-600 dark:text-slate-300 hover:bg-slate-200/60 dark:hover:bg-slate-800/60'
                }`}
              >
                <span className="flex items-center gap-2.5">{item.icon} {item.label}</span>
                {item.badge !== undefined && item.badge > 0 && (
                  <span className="px-1.5 py-0.5 rounded-full bg-cyan-500/20 text-cyan-300 font-mono text-[10px]">{item.badge}</span>
                )}
              </button>
            );
          })}
        </nav>

        <div className="p-3 border-t border-slate-200 dark:border-slate-800 space-y-2">
          <div className="px-2.5 py-2 rounded-xl bg-slate-100 dark:bg-slate-950/70 text-[11px]">
            <div className="font-semibold truncate">{user.name}</div>
            <div className="text-slate-400 truncate">{user.email}</div>
            <div className="flex items-center justify-between mt-1">
              <span className="text-[10px] uppercase font-mono text-cyan-400">{user.role}</span>
              <span className={`flex items-center gap-1 text-[10px] ${wsLive ? 'text-emerald-400' : 'text-amber-400'}`}>
                <Wifi className="w-3 h-3" /> {wsLive ? 'LIVE' : 'SYNC'}
              </span>
            </div>
          </div>
          <div className="flex gap-1.5">
            <button onClick={() => setDark((d) => !d)} className="flex-1 flex items-center justify-center gap-1 py-2 rounded-xl bg-slate-200 dark:bg-slate-800 text-xs">
              {dark ? <Sun className="w-3.5 h-3.5" /> : <Moon className="w-3.5 h-3.5" />} Theme
            </button>
            <button onClick={logout} className="flex-1 flex items-center justify-center gap-1 py-2 rounded-xl bg-red-500/15 text-red-400 hover:bg-red-500/25 text-xs font-medium">
              <LogOut className="w-3.5 h-3.5" /> Sign Out
            </button>
          </div>
        </div>
      </aside>

      {/* Main Content */}
      <div className="flex-1 flex flex-col min-w-0">
        <header className="lg:hidden sticky top-0 z-30 flex items-center justify-between px-4 py-3 bg-white/90 dark:bg-[#080f20]/90 backdrop-blur border-b border-slate-200 dark:border-slate-800">
          <button onClick={() => setMobileMenu(true)} className="p-1.5 rounded-lg bg-slate-800"><Menu className="w-5 h-5" /></button>
          <span className="font-bold text-sm">TSL Telephony</span>
          <span className={`w-2.5 h-2.5 rounded-full ${wsLive ? 'bg-emerald-400' : 'bg-amber-400'}`} />
        </header>

        {toast && (
          <div className="fixed bottom-4 right-4 z-50 max-w-md px-4 py-3 rounded-xl bg-slate-900 border border-cyan-500/50 text-xs text-cyan-200 shadow-2xl">
            {toast}
          </div>
        )}

        <main className="flex-1 p-4 md:p-6 max-w-7xl w-full mx-auto">
          {tab === 'overview' && (
            <OverviewPage
              summary={summary}
              gateways={gateways}
              pools={pools}
              messages={messages}
              onRefresh={loadAll}
              onNavigate={(k) => setTab(k as NavTab)}
            />
          )}
          {tab === 'gateways' && (
            <GatewaysPage pools={pools} gateways={gateways} tokens={tokens} onRefresh={loadAll} onNotify={notify} />
          )}
          {tab === 'campaigns' && (
            <CampaignsPage pools={pools} campaigns={campaigns} onRefresh={loadAll} onNotify={notify} />
          )}
          {tab === 'conversations' && (
            <ConversationsPage conversations={conversations} suppressions={suppressions} onRefresh={loadAll} onNotify={notify} />
          )}
          {tab === 'apidocs' && (
            <ApiDocsPage pools={pools} gateways={gateways} apiKeys={apiKeys} />
          )}
          {tab === 'security' && (
            <SecurityAdminPage currentUser={user} pools={pools} apiKeys={apiKeys} webhooks={webhooks} onRefresh={loadAll} onNotify={notify} />
          )}
          {tab === 'deploy' && (
            <VPSDeployPage onServerReady={() => { notify('Connected to new TSL Telephony Server!'); loadAll(); }} />
          )}
        </main>
      </div>
    </div>
  );
}
