import React, { useEffect, useMemo, useState } from 'react';
import {
  Code2, Copy, Check, Play, ShieldCheck, Trash2, MessageSquare, Sparkles,
  Smartphone, Layers, Zap, Terminal, Globe, FileDown, BookOpen, Search,
  FileJson, FileText, ChevronDown, ChevronRight, ExternalLink, List,
} from 'lucide-react';
import { apiFetch, getAccessToken, getServerBaseUrl } from '../api/client';
import type { APIKey, Gateway, Pool } from '../types/telephony';

type EndpointKey =
  | 'sms_send'
  | 'otp_send'
  | 'otp_verify'
  | 'sms_bulk'
  | 'conversations_list'
  | 'conversation_reply'
  | 'message_get'
  | 'gateways_list';

type CodeLang = 'curl' | 'python' | 'typescript' | 'nodejs' | 'go' | 'php' | 'kotlin';

interface DocParam {
  name: string;
  in: 'path' | 'query' | 'body';
  type: string;
  required: boolean;
  default?: string;
  description: string;
}

interface DocEndpoint {
  id: string;
  category: string;
  method: string;
  path: string;
  title: string;
  auth: string;
  scope?: string;
  summary: string;
  params?: DocParam[];
  request_example?: string;
  response_status: number;
  response_example: string;
}

interface ApiDocsPageProps {
  pools: Pool[];
  gateways: Gateway[];
  apiKeys: APIKey[];
}

const PLAYGROUND_ENDPOINTS: {
  key: EndpointKey;
  method: 'GET' | 'POST';
  path: string;
  label: string;
  scope: string;
  summary: string;
}[] = [
  { key: 'sms_send', method: 'POST', path: '/api/v1/sms/send', label: 'Send Smart SMS', scope: 'sms:send', summary: 'Route a single SMS across an online phone/SIM pool with optional auto-delete or conversation tracking.' },
  { key: 'otp_send', method: 'POST', path: '/api/v1/otp/send', label: 'Send Managed OTP', scope: 'otp:manage', summary: 'Generate, send, and store a hashed OTP challenge; defaults to delete_after_send=true on the Android phone.' },
  { key: 'otp_verify', method: 'POST', path: '/api/v1/otp/verify', label: 'Verify Managed OTP', scope: 'otp:manage', summary: 'Validate a user-entered OTP against the active challenge with constant-time attempt limits.' },
  { key: 'sms_bulk', method: 'POST', path: '/api/v1/sms/bulk', label: 'Smart Bulk Campaign', scope: 'bulk:send', summary: 'Anti-spam paced bulk SMS with randomized jitter, {{name}} templates, STOP filtering & follow-up threads.' },
  { key: 'conversations_list', method: 'GET', path: '/api/v1/conversations', label: 'List Conversations', scope: 'conversations:read', summary: 'Fetch two-way SMS conversation threads with unread counts and sticky gateway/SIM bindings.' },
  { key: 'conversation_reply', method: 'POST', path: '/api/v1/conversations/{id}/reply', label: 'Reply to Thread', scope: 'conversations:reply', summary: 'Send a follow-up reply pinned automatically to the same phone & SIM the customer texted.' },
  { key: 'message_get', method: 'GET', path: '/api/v1/messages/{id}', label: 'Check SMS Status', scope: 'conversations:read', summary: 'Inspect delivery receipt, routed gateway/SIM, and deleted_from_device confirmation.' },
  { key: 'gateways_list', method: 'GET', path: '/api/v1/gateways', label: 'List Pool Gateways', scope: 'devices:read', summary: 'Query online Android gateway phones, dual-SIM carrier states, and remaining quotas.' },
];

const PLAYGROUND_ID_SET = new Set<string>(PLAYGROUND_ENDPOINTS.map((e) => e.key));

const METHOD_BADGE: Record<string, string> = {
  GET: 'bg-sky-500/20 text-sky-300 border-sky-500/30',
  POST: 'bg-emerald-500/20 text-emerald-300 border-emerald-500/30',
  PATCH: 'bg-amber-500/20 text-amber-300 border-amber-500/30',
  PUT: 'bg-amber-500/20 text-amber-300 border-amber-500/30',
  DELETE: 'bg-rose-500/20 text-rose-300 border-rose-500/30',
};

const ERROR_CODES = [
  ['200 OK', 'Request succeeded cleanly.'],
  ['201 Created', 'New resource (pool, enrollment token, API key, webhook, gateway) created.'],
  ['202 Accepted', 'SMS, managed OTP, conversation reply, or bulk campaign accepted & dispatched to gateway pool.'],
  ['400 Bad Request', 'Malformed JSON body, invalid phone number, or missing required parameter.'],
  ['401 Unauthorized', 'Missing, invalid, expired, or revoked API key, Bearer JWT, OTP code, or gateway HMAC signature.'],
  ['403 Forbidden', 'Insufficient RBAC role, missing required API key scope, or IP outside key allowlist.'],
  ['404 Not Found', 'Requested message, campaign, conversation, or gateway ID does not exist.'],
  ['429 Too Many Requests', 'API key RPM, hourly cap, daily cap, or monthly quota exceeded.'],
  ['503 Service Unavailable', 'No online eligible phone/SIM available in pool (or SIM hourly/daily safety limit reached).'],
];

export const ApiDocsPage: React.FC<ApiDocsPageProps> = ({ pools, gateways, apiKeys }) => {
  const [viewMode, setViewMode] = useState<'reference' | 'playground'>('reference');
  const [catalog, setCatalog] = useState<DocEndpoint[]>([]);
  const [catalogVersion, setCatalogVersion] = useState('1.0.1');
  const [loadingCatalog, setLoadingCatalog] = useState(true);
  const [searchQuery, setSearchQuery] = useState('');
  const [selectedCategory, setSelectedCategory] = useState('ALL');
  const [collapsedIds, setCollapsedIds] = useState<Record<string, boolean>>({});
  const [showIndexTable, setShowIndexTable] = useState(true);
  const [downloadingPdf, setDownloadingPdf] = useState(false);
  const [copiedId, setCopiedId] = useState('');

  // Playground state
  const [endpoint, setEndpoint] = useState<EndpointKey>('sms_send');
  const [lang, setLang] = useState<CodeLang>('python');
  const [webhookLang, setWebhookLang] = useState<'python' | 'typescript' | 'go'>('typescript');
  const [copied, setCopied] = useState(false);

  const [baseUrl, setBaseUrl] = useState(() => getServerBaseUrl());
  const [apiKeyInput, setApiKeyInput] = useState('tsl_tel_live_YOUR_API_KEY');
  const [useAdminSessionForTest, setUseAdminSessionForTest] = useState(true);

  const [mode, setMode] = useState<'otp' | 'transactional' | 'marketing' | 'conversation'>('otp');
  const [pool, setPool] = useState('default');
  const [strategy, setStrategy] = useState<'random' | 'round_robin' | 'least_used' | 'carrier_match' | 'sticky_conversation' | 'pinned'>('random');
  const [gatewayId, setGatewayId] = useState('');
  const [simSlot, setSimSlot] = useState<number>(0);
  const [deleteAfterSend, setDeleteAfterSend] = useState(true);
  const [trackConversation, setTrackConversation] = useState(false);
  const [toNumber, setToNumber] = useState('+2348031234567');
  const [contactName, setContactName] = useState('Adaeze');
  const [messageText, setMessageText] = useState('Your TSL verification code is 492817. Do not share.');
  const [webhookUrl, setWebhookUrl] = useState('');

  const [otpAppName, setOtpAppName] = useState('TSL Pay');
  const [otpLength, setOtpLength] = useState(6);
  const [otpTTL, setOtpTTL] = useState(10);
  const [otpTemplate, setOtpTemplate] = useState('Your {{app}} code is {{code}}. Valid for {{ttl}} minutes.');
  const [challengeId, setChallengeId] = useState('chal_replace_me');
  const [otpVerifyCode, setOtpVerifyCode] = useState('492817');

  const [campaignName, setCampaignName] = useState('Weekend VIP Promo');
  const [bulkTemplate, setBulkTemplate] = useState('Hi {{name}}, enjoy 20% off today at TSL! Reply STOP to opt out.');
  const [jitterMinMs, setJitterMinMs] = useState(2500);
  const [jitterMaxMs, setJitterMaxMs] = useState(6500);

  const [conversationId, setConversationId] = useState('conv_replace_me');
  const [messageId, setMessageId] = useState('msg_replace_me');
  const [convStatusFilter, setConvStatusFilter] = useState('open');

  const [running, setRunning] = useState(false);
  const [testResult, setTestResult] = useState<{ status: number; latencyMs: number; body: string } | null>(null);

  useEffect(() => {
    setLoadingCatalog(true);
    apiFetch<{ version: string; base_url: string; endpoints: DocEndpoint[] }>('/api/v1/docs/catalog', { skipAuth: true })
      .then((res) => {
        setCatalog(res.endpoints || []);
        if (res.version) setCatalogVersion(res.version);
      })
      .catch(() => setCatalog([]))
      .finally(() => setLoadingCatalog(false));
  }, []);

  const categories = useMemo(() => {
    const seen = new Set<string>();
    const list: string[] = [];
    for (const ep of catalog) {
      if (!seen.has(ep.category)) {
        seen.add(ep.category);
        list.push(ep.category);
      }
    }
    return list;
  }, [catalog]);

  const filteredCatalog = useMemo(() => {
    const q = searchQuery.trim().toLowerCase();
    return catalog.filter((ep) => {
      if (selectedCategory !== 'ALL' && ep.category !== selectedCategory) return false;
      if (!q) return true;
      return (
        ep.path.toLowerCase().includes(q) ||
        ep.title.toLowerCase().includes(q) ||
        ep.method.toLowerCase().includes(q) ||
        ep.summary.toLowerCase().includes(q) ||
        (ep.scope || '').toLowerCase().includes(q) ||
        ep.auth.toLowerCase().includes(q) ||
        (ep.params || []).some((p) => p.name.toLowerCase().includes(q) || p.description.toLowerCase().includes(q))
      );
    });
  }, [catalog, searchQuery, selectedCategory]);

  const groupedCatalog = useMemo(() => {
    const map = new Map<string, DocEndpoint[]>();
    for (const ep of filteredCatalog) {
      const arr = map.get(ep.category) || [];
      arr.push(ep);
      map.set(ep.category, arr);
    }
    return Array.from(map.entries());
  }, [filteredCatalog]);

  const cleanBase = baseUrl.trim().replace(/\/+$/, '');

  const downloadOfficialDoc = async (format: 'pdf' | 'openapi' | 'markdown') => {
    const url =
      format === 'pdf'
        ? `${cleanBase}/api/v1/docs/pdf?base_url=${encodeURIComponent(cleanBase)}`
        : format === 'openapi'
          ? `${cleanBase}/api/v1/docs/openapi.json?download=1&base_url=${encodeURIComponent(cleanBase)}`
          : `${cleanBase}/api/v1/docs/markdown?base_url=${encodeURIComponent(cleanBase)}`;
    const filename =
      format === 'pdf'
        ? `TSL-Telephony-Official-API-Documentation-v${catalogVersion}.pdf`
        : format === 'openapi'
          ? `tsl-telephony-openapi-v${catalogVersion}.json`
          : `TSL-Telephony-Official-API-Documentation-v${catalogVersion}.md`;

    if (format === 'pdf') setDownloadingPdf(true);
    try {
      const res = await fetch(url);
      if (!res.ok) throw new Error(`HTTP ${res.status}`);
      const blob = await res.blob();
      const objUrl = URL.createObjectURL(blob);
      const a = document.createElement('a');
      a.href = objUrl;
      a.download = filename;
      document.body.appendChild(a);
      a.click();
      a.remove();
      setTimeout(() => URL.revokeObjectURL(objUrl), 5000);
    } catch {
      window.open(url, '_blank');
    } finally {
      if (format === 'pdf') setDownloadingPdf(false);
    }
  };

  const toggleCollapseAll = (collapse: boolean) => {
    const next: Record<string, boolean> = {};
    if (collapse) {
      for (const ep of catalog) next[ep.id] = true;
    }
    setCollapsedIds(next);
  };

  const copyText = async (key: string, text: string) => {
    await navigator.clipboard.writeText(text);
    setCopiedId(key);
    setTimeout(() => setCopiedId(''), 1600);
  };

  const openInPlayground = (epId: string) => {
    if (PLAYGROUND_ID_SET.has(epId)) {
      setEndpoint(epId as EndpointKey);
    }
    setViewMode('playground');
    window.scrollTo({ top: 0, behavior: 'smooth' });
  };

  // ---------------- Playground Code Generation ----------------
  const epMeta = PLAYGROUND_ENDPOINTS.find((e) => e.key === endpoint)!;

  const { fullUrl, resolvedPath, method, payload } = useMemo(() => {
    let p = epMeta.path;
    let body: Record<string, any> | null = null;

    if (endpoint === 'sms_send') {
      body = {
        to: toNumber,
        message: messageText,
        mode,
        pool,
        strategy,
        delete_after_send: deleteAfterSend,
        track_conversation: trackConversation,
      };
      if (contactName.trim() && trackConversation) body.contact_name = contactName.trim();
      if (simSlot > 0) body.sim_slot = simSlot;
      if (strategy === 'pinned' && gatewayId) body.gateway_id = gatewayId;
      if (webhookUrl.trim()) body.webhook_url = webhookUrl.trim();
    } else if (endpoint === 'otp_send') {
      body = {
        to: toNumber,
        app_name: otpAppName,
        length: otpLength,
        ttl_minutes: otpTTL,
        template: otpTemplate,
        pool,
        strategy,
        delete_after_send: deleteAfterSend,
      };
      if (simSlot > 0) body.sim_slot = simSlot;
      if (webhookUrl.trim()) body.webhook_url = webhookUrl.trim();
    } else if (endpoint === 'otp_verify') {
      body = { to: toNumber, challenge_id: challengeId, code: otpVerifyCode };
    } else if (endpoint === 'sms_bulk') {
      body = {
        name: campaignName,
        pool,
        mode: mode === 'otp' ? 'marketing' : mode,
        strategy,
        template: bulkTemplate,
        delete_after_send: deleteAfterSend,
        track_conversation: trackConversation,
        jitter_min_ms: jitterMinMs,
        jitter_max_ms: jitterMaxMs,
        recipients: [
          { to: toNumber, name: contactName || 'Adaeze', vars: { promo: 'TSL20' } },
          { to: '+2348099876543', name: 'Chinedu', vars: { promo: 'TSL20' } },
        ],
      };
      if (webhookUrl.trim()) body.webhook_url = webhookUrl.trim();
    } else if (endpoint === 'conversations_list') {
      p = `/api/v1/conversations?status=${encodeURIComponent(convStatusFilter)}&limit=50`;
    } else if (endpoint === 'conversation_reply') {
      p = `/api/v1/conversations/${encodeURIComponent(conversationId)}/reply`;
      body = { message: messageText };
    } else if (endpoint === 'message_get') {
      p = `/api/v1/messages/${encodeURIComponent(messageId)}`;
    } else if (endpoint === 'gateways_list') {
      p = pool && pool !== 'all' ? `/api/v1/gateways?pool=${encodeURIComponent(pool)}` : '/api/v1/gateways';
    }

    return { fullUrl: `${cleanBase}${p}`, resolvedPath: p, method: epMeta.method, payload: body };
  }, [
    cleanBase, epMeta, endpoint, toNumber, contactName, messageText, mode, pool, strategy,
    gatewayId, simSlot, deleteAfterSend, trackConversation, webhookUrl, otpAppName,
    otpLength, otpTTL, otpTemplate, challengeId, otpVerifyCode, campaignName, bulkTemplate,
    jitterMinMs, jitterMaxMs, conversationId, messageId, convStatusFilter,
  ]);

  const jsonBodyPretty = useMemo(() => (payload ? JSON.stringify(payload, null, 2) : ''), [payload]);

  const generatedCode = useMemo(() => {
    const key = apiKeyInput.trim() || 'tsl_tel_live_YOUR_API_KEY';

    if (lang === 'curl') {
      if (method === 'GET') return `curl -X GET "${fullUrl}" \\\n  -H "X-API-Key: ${key}"`;
      return `curl -X POST "${fullUrl}" \\\n  -H "Content-Type: application/json" \\\n  -H "X-API-Key: ${key}" \\\n  -d '${jsonBodyPretty}'`;
    }
    if (lang === 'python') {
      if (method === 'GET') {
        return `import requests\n\nresponse = requests.get(\n    "${fullUrl}",\n    headers={"X-API-Key": "${key}"},\n    timeout=15,\n)\nresponse.raise_for_status()\nprint(response.json())`;
      }
      const pyDict = jsonBodyPretty.replace(/: true/g, ': True').replace(/: false/g, ': False').replace(/: null/g, ': None');
      return `import requests\n\nurl = "${fullUrl}"\nheaders = {\n    "Content-Type": "application/json",\n    "X-API-Key": "${key}",\n}\npayload = ${pyDict}\n\nresponse = requests.post(url, json=payload, headers=headers, timeout=15)\nresponse.raise_for_status()\nprint(response.json())`;
    }
    if (lang === 'typescript') {
      if (method === 'GET') {
        return `const response = await fetch("${fullUrl}", {\n  headers: { "X-API-Key": "${key}" },\n});\nif (!response.ok) throw new Error(\`HTTP \${response.status}: \${await response.text()}\`);\nconsole.log(await response.json());`;
      }
      return `const payload = ${jsonBodyPretty};\n\nconst response = await fetch("${fullUrl}", {\n  method: "POST",\n  headers: {\n    "Content-Type": "application/json",\n    "X-API-Key": "${key}",\n  },\n  body: JSON.stringify(payload),\n});\nif (!response.ok) throw new Error(\`HTTP \${response.status}: \${await response.text()}\`);\nconsole.log(await response.json());`;
    }
    if (lang === 'nodejs') {
      if (method === 'GET') return `import axios from "axios";\nconst { data } = await axios.get("${fullUrl}", { headers: { "X-API-Key": "${key}" } });\nconsole.log(data);`;
      return `import axios from "axios";\nconst { data } = await axios.post(\n  "${fullUrl}",\n  ${jsonBodyPretty},\n  { headers: { "Content-Type": "application/json", "X-API-Key": "${key}" } },\n);\nconsole.log(data);`;
    }
    if (lang === 'go') {
      if (method === 'GET') {
        return `package main\n\nimport (\n\t"fmt"\n\t"io"\n\t"net/http"\n)\n\nfunc main() {\n\treq, _ := http.NewRequest("GET", "${fullUrl}", nil)\n\treq.Header.Set("X-API-Key", "${key}")\n\tresp, _ := http.DefaultClient.Do(req)\n\tdefer resp.Body.Close()\n\tout, _ := io.ReadAll(resp.Body)\n\tfmt.Println(string(out))\n}`;
      }
      return `package main\n\nimport (\n\t"bytes"\n\t"fmt"\n\t"io"\n\t"net/http"\n)\n\nfunc main() {\n\tbody := []byte(\`${jsonBodyPretty}\`)\n\treq, _ := http.NewRequest("POST", "${fullUrl}", bytes.NewReader(body))\n\treq.Header.Set("Content-Type", "application/json")\n\treq.Header.Set("X-API-Key", "${key}")\n\tresp, _ := http.DefaultClient.Do(req)\n\tdefer resp.Body.Close()\n\tout, _ := io.ReadAll(resp.Body)\n\tfmt.Println(string(out))\n}`;
    }
    if (lang === 'php') {
      if (method === 'GET') {
        return `<?php\n$ch = curl_init("${fullUrl}");\ncurl_setopt_array($ch, [CURLOPT_RETURNTRANSFER => true, CURLOPT_HTTPHEADER => ["X-API-Key: ${key}"]]);\necho curl_exec($ch);\ncurl_close($ch);`;
      }
      const escaped = jsonBodyPretty.replace(/'/g, "\\'");
      return `<?php\n$payload = '${escaped}';\n$ch = curl_init("${fullUrl}");\ncurl_setopt_array($ch, [\n    CURLOPT_POST => true,\n    CURLOPT_RETURNTRANSFER => true,\n    CURLOPT_HTTPHEADER => ["Content-Type: application/json", "X-API-Key: ${key}"],\n    CURLOPT_POSTFIELDS => $payload,\n]);\necho curl_exec($ch);\ncurl_close($ch);`;
    }
    if (method === 'GET') {
      return `import okhttp3.*\nval client = OkHttpClient()\nval req = Request.Builder().url("${fullUrl}").addHeader("X-API-Key", "${key}").build()\nclient.newCall(req).execute().use { println(it.body?.string()) }`;
    }
    return `import okhttp3.*\nimport okhttp3.MediaType.Companion.toMediaType\nimport okhttp3.RequestBody.Companion.toRequestBody\n\nval client = OkHttpClient()\nval json = """\n${jsonBodyPretty}\n""".trimIndent()\nval req = Request.Builder()\n    .url("${fullUrl}")\n    .addHeader("X-API-Key", "${key}")\n    .post(json.toRequestBody("application/json".toMediaType()))\n    .build()\nclient.newCall(req).execute().use { println(it.body?.string()) }`;
  }, [lang, apiKeyInput, fullUrl, method, jsonBodyPretty]);

  const webhookVerifySnippet = useMemo(() => {
    if (webhookLang === 'python') {
      return `import hmac, hashlib

def verify_tsl_webhook(secret: str, timestamp: str, raw_body: bytes, sig_header: str) -> bool:
    expected = "sha256=" + hmac.new(
        secret.encode(), f"{timestamp}.".encode() + raw_body, hashlib.sha256
    ).hexdigest()
    return hmac.compare_digest(expected, sig_header)`;
    }
    if (webhookLang === 'go') {
      return `func VerifyTSLWebhook(secret, timestamp string, rawBody []byte, sigHeader string) bool {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(timestamp + "."))
	mac.Write(rawBody)
	expected := "sha256=" + hex.EncodeToString(mac.Sum(nil))
	return hmac.Equal([]byte(expected), []byte(sigHeader))
}`;
    }
    return `import crypto from "node:crypto";

export function verifyTslWebhook(secret: string, timestamp: string, rawBody: Buffer, sigHeader: string): boolean {
  const expected = "sha256=" + crypto
    .createHmac("sha256", secret)
    .update(Buffer.concat([Buffer.from(\`\${timestamp}.\`), rawBody]))
    .digest("hex");
  return crypto.timingSafeEqual(Buffer.from(expected), Buffer.from(sigHeader));
}`;
  }, [webhookLang]);

  const copyCode = async () => {
    await navigator.clipboard.writeText(generatedCode);
    setCopied(true);
    setTimeout(() => setCopied(false), 1800);
  };

  const applyPreset = (preset: 'otp' | 'marketing' | 'carrier') => {
    if (preset === 'otp') {
      setEndpoint('otp_send'); setMode('otp'); setPool(pools.find((p) => p.slug === 'otp')?.slug || 'default'); setStrategy('random'); setDeleteAfterSend(true); setTrackConversation(false);
    } else if (preset === 'marketing') {
      setEndpoint('sms_bulk'); setMode('marketing'); setPool(pools.find((p) => p.slug === 'marketing')?.slug || 'default'); setStrategy('least_used'); setDeleteAfterSend(false); setTrackConversation(true); setJitterMinMs(3000); setJitterMaxMs(8000);
    } else {
      setEndpoint('sms_send'); setMode('transactional'); setPool('default'); setStrategy('carrier_match'); setDeleteAfterSend(false); setTrackConversation(true);
    }
  };

  const runLiveRequest = async () => {
    setRunning(true);
    setTestResult(null);
    const start = performance.now();
    try {
      const headers: Record<string, string> = {};
      if (payload) headers['Content-Type'] = 'application/json';
      if (useAdminSessionForTest) {
        const tok = getAccessToken();
        if (tok) headers.Authorization = `Bearer ${tok}`;
      } else {
        headers['X-API-Key'] = apiKeyInput.trim();
      }
      const res = await fetch(fullUrl, { method, headers, body: payload ? JSON.stringify(payload) : undefined });
      const text = await res.text();
      let pretty = text;
      try { pretty = JSON.stringify(JSON.parse(text), null, 2); } catch { /* raw */ }
      setTestResult({ status: res.status, latencyMs: Math.round(performance.now() - start), body: pretty });
    } catch (e: any) {
      setTestResult({ status: 0, latencyMs: Math.round(performance.now() - start), body: JSON.stringify({ error: e.message }, null, 2) });
    } finally {
      setRunning(false);
    }
  };

  const inputCls = 'w-full bg-slate-100 dark:bg-slate-950 border border-slate-300 dark:border-slate-700 rounded-lg px-3 py-2 text-xs text-slate-900 dark:text-slate-100 focus:border-cyan-400 focus:outline-none';

  return (
    <div className="space-y-5">
      {/* Official Header + View Switcher + PDF / OpenAPI / Markdown Downloads */}
      <div className="p-5 rounded-2xl bg-gradient-to-br from-slate-900 via-[#0a1428] to-slate-900 border border-cyan-500/30 space-y-4">
        <div className="flex flex-wrap items-start justify-between gap-4">
          <div>
            <div className="inline-flex items-center gap-2 text-[11px] font-mono text-cyan-400 mb-1">
              <span>TSL TELEPHONY OFFICIAL API REFERENCE</span>
              <span className="px-1.5 py-0.5 rounded bg-cyan-500/20">v{catalogVersion}</span>
              <span className="px-1.5 py-0.5 rounded bg-emerald-500/15 text-emerald-300">OpenAPI 3.1.0</span>
            </div>
            <h2 className="text-xl font-bold text-white flex items-center gap-2">
              <BookOpen className="w-5 h-5 text-cyan-400" /> Developer API Documentation & Interactive Playground
            </h2>
            <p className="text-xs text-slate-400 mt-1">
              Browse all {catalog.length || 38} REST & WebSocket endpoints in one place, test live requests with dynamic SDK code generation, or download the complete official PDF manual.
            </p>
          </div>

          {/* Official Export & Download Buttons */}
          <div className="flex flex-wrap items-center gap-2">
            <button
              disabled={downloadingPdf}
              onClick={() => downloadOfficialDoc('pdf')}
              className="flex items-center gap-1.5 px-4 py-2 rounded-xl bg-gradient-to-r from-cyan-500 to-emerald-500 text-slate-950 font-bold text-xs shadow-lg shadow-cyan-500/20 hover:opacity-95 disabled:opacity-50"
            >
              <FileDown className="w-4 h-4" />
              {downloadingPdf ? 'Generating PDF...' : 'Download Full PDF Docs'}
            </button>
            <button
              onClick={() => downloadOfficialDoc('openapi')}
              className="flex items-center gap-1.5 px-3 py-2 rounded-xl bg-slate-800 hover:bg-slate-700 border border-slate-700 text-slate-200 text-xs font-semibold"
              title="Import into Postman, Insomnia, Swagger, or SDK generators"
            >
              <FileJson className="w-3.5 h-3.5 text-amber-400" /> OpenAPI 3.1 JSON
            </button>
            <button
              onClick={() => downloadOfficialDoc('markdown')}
              className="flex items-center gap-1.5 px-3 py-2 rounded-xl bg-slate-800 hover:bg-slate-700 border border-slate-700 text-slate-200 text-xs font-semibold"
              title="Download full Markdown reference"
            >
              <FileText className="w-3.5 h-3.5 text-cyan-400" /> Markdown (.md)
            </button>
          </div>
        </div>

        {/* Mode Switcher */}
        <div className="flex flex-wrap items-center justify-between gap-3 pt-3 border-t border-slate-800">
          <div className="flex gap-2">
            <button
              onClick={() => setViewMode('reference')}
              className={`flex items-center gap-2 px-4 py-2 rounded-xl text-xs font-bold transition-all ${
                viewMode === 'reference'
                  ? 'bg-cyan-500 text-slate-950 shadow-md shadow-cyan-500/20'
                  : 'bg-slate-800/80 text-slate-300 hover:bg-slate-800'
              }`}
            >
              <List className="w-4 h-4" /> All API Endpoints ({catalog.length || 38})
            </button>
            <button
              onClick={() => setViewMode('playground')}
              className={`flex items-center gap-2 px-4 py-2 rounded-xl text-xs font-bold transition-all ${
                viewMode === 'playground'
                  ? 'bg-cyan-500 text-slate-950 shadow-md shadow-cyan-500/20'
                  : 'bg-slate-800/80 text-slate-300 hover:bg-slate-800'
              }`}
            >
              <Code2 className="w-4 h-4" /> Interactive Playground & SDK Generator
            </button>
          </div>

          <div className="flex items-center gap-2 text-xs font-mono text-slate-400">
            <span>Base URL:</span>
            <code className="px-2 py-1 rounded bg-slate-950 border border-slate-800 text-cyan-300">{cleanBase}</code>
          </div>
        </div>
      </div>

      {/* ==================== VIEW 1: FULL OFFICIAL ALL-ENDPOINTS REFERENCE ==================== */}
      {viewMode === 'reference' && (
        <div className="space-y-5">
          {/* Quick Auth / Routing / OTP Overview Strip */}
          <div className="grid grid-cols-1 md:grid-cols-3 gap-3.5">
            <div className="p-4 rounded-2xl bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 space-y-1.5">
              <div className="text-xs font-bold text-cyan-400 flex items-center gap-1.5"><ShieldCheck className="w-4 h-4" /> Authentication Headers</div>
              <p className="text-[11px] text-slate-400">
                Developer requests send <code className="text-emerald-300">X-API-Key: tsl_tel_live_...</code> (or <code>Authorization: Bearer tsl_tel_live_...</code>). Admin endpoints use <code>Authorization: Bearer &lt;jwt&gt;</code>.
              </p>
              <div className="flex flex-wrap gap-1 pt-1">
                {['sms:send', 'otp:manage', 'bulk:send', 'conversations:read', 'conversations:reply', 'devices:read'].map((sc) => (
                  <span key={sc} className="px-1.5 py-0.5 rounded bg-slate-950 border border-slate-800 font-mono text-[10px] text-slate-300">{sc}</span>
                ))}
              </div>
            </div>

            <div className="p-4 rounded-2xl bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 space-y-1.5">
              <div className="text-xs font-bold text-emerald-400 flex items-center gap-1.5"><Zap className="w-4 h-4" /> 6 Smart Pool Routing Strategies</div>
              <p className="text-[11px] text-slate-400">
                <code>random</code>, <code>round_robin</code>, <code>least_used</code>, <code>carrier_match</code> (MTN/Airtel/Glo/9mobile), <code>sticky_conversation</code>, and <code>pinned</code> (<code>gateway_id</code> + <code>sim_slot</code> 1/2). Automatic failover retries failed dispatches on another SIM.
              </p>
            </div>

            <div className="p-4 rounded-2xl bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 space-y-1.5">
              <div className="text-xs font-bold text-amber-400 flex items-center gap-1.5"><Trash2 className="w-4 h-4" /> Instant OTP Deletion & STOP Guard</div>
              <p className="text-[11px] text-slate-400">
                Set <code>delete_after_send: true</code> to purge sent OTPs from the phone SMS DB immediately (via Default SMS App Role or persistent Root shell). Incoming <code>STOP</code>/<code>UNSUBSCRIBE</code> replies auto-suppress marketing blasts.
              </p>
            </div>
          </div>

          {/* Search, Category Filter & Expand/Collapse Controls */}
          <div className="p-4 rounded-2xl bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 space-y-3">
            <div className="flex flex-wrap items-center gap-2.5">
              <div className="relative flex-1 min-w-[220px]">
                <Search className="w-4 h-4 text-slate-400 absolute left-3 top-1/2 -translate-y-1/2" />
                <input
                  value={searchQuery}
                  onChange={(e) => setSearchQuery(e.target.value)}
                  placeholder="Search endpoints by path, method, scope, parameter, or description..."
                  className={`${inputCls} pl-9`}
                />
              </div>
              <button onClick={() => setShowIndexTable((v) => !v)} className="px-3 py-2 rounded-lg bg-slate-800 hover:bg-slate-700 text-xs font-medium text-slate-200">
                {showIndexTable ? 'Hide' : 'Show'} Quick Index
              </button>
              <button onClick={() => toggleCollapseAll(false)} className="px-3 py-2 rounded-lg bg-slate-800 hover:bg-slate-700 text-xs font-medium text-slate-200">
                Expand All
              </button>
              <button onClick={() => toggleCollapseAll(true)} className="px-3 py-2 rounded-lg bg-slate-800 hover:bg-slate-700 text-xs font-medium text-slate-200">
                Collapse All
              </button>
            </div>

            <div className="flex flex-wrap gap-1.5">
              <button
                onClick={() => setSelectedCategory('ALL')}
                className={`px-2.5 py-1 rounded-lg text-[11px] font-semibold ${selectedCategory === 'ALL' ? 'bg-cyan-500 text-slate-950' : 'bg-slate-800 text-slate-300 hover:bg-slate-700'}`}
              >
                All Categories ({catalog.length})
              </button>
              {categories.map((cat) => (
                <button
                  key={cat}
                  onClick={() => setSelectedCategory(cat)}
                  className={`px-2.5 py-1 rounded-lg text-[11px] font-semibold ${selectedCategory === cat ? 'bg-cyan-500 text-slate-950' : 'bg-slate-800 text-slate-300 hover:bg-slate-700'}`}
                >
                  {cat}
                </button>
              ))}
            </div>
          </div>

          {loadingCatalog ? (
            <div className="p-10 text-center text-xs text-slate-400 font-mono">Loading complete API specification...</div>
          ) : (
            <>
              {/* Quick Summary Index Table of ALL Endpoints at a Glance */}
              {showIndexTable && (
                <div className="rounded-2xl bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 overflow-hidden">
                  <div className="px-4 py-3 bg-slate-950/60 border-b border-slate-800 flex items-center justify-between">
                    <span className="text-xs font-bold text-cyan-400">Complete Endpoint Directory ({filteredCatalog.length} matching)</span>
                    <span className="text-[11px] text-slate-400">Click any endpoint row to jump directly to its full specification</span>
                  </div>
                  <div className="overflow-x-auto max-h-80 terminal-scroll">
                    <table className="w-full text-left text-xs">
                      <thead className="sticky top-0 bg-slate-900 text-[10px] uppercase text-slate-400 border-b border-slate-800">
                        <tr>
                          <th className="py-2 px-3 w-20">Method</th>
                          <th className="py-2 px-3">Path</th>
                          <th className="py-2 px-3">Title</th>
                          <th className="py-2 px-3">Auth / Scope</th>
                          <th className="py-2 px-3 text-right">Action</th>
                        </tr>
                      </thead>
                      <tbody className="divide-y divide-slate-800/60">
                        {filteredCatalog.map((ep) => (
                          <tr
                            key={ep.id}
                            onClick={() => {
                              setCollapsedIds((prev) => ({ ...prev, [ep.id]: false }));
                              document.getElementById(`doc-ep-${ep.id}`)?.scrollIntoView({ behavior: 'smooth', block: 'start' });
                            }}
                            className="cursor-pointer hover:bg-cyan-500/5 transition-colors"
                          >
                            <td className="py-2 px-3">
                              <span className={`inline-block w-16 text-center px-1.5 py-0.5 rounded border font-mono text-[10px] font-bold ${METHOD_BADGE[ep.method] || 'bg-slate-800 text-slate-200'}`}>
                                {ep.method}
                              </span>
                            </td>
                            <td className="py-2 px-3 font-mono text-[11px] text-cyan-300 whitespace-nowrap">{ep.path}</td>
                            <td className="py-2 px-3 font-medium text-slate-200 whitespace-nowrap">{ep.title}</td>
                            <td className="py-2 px-3 text-[11px] text-slate-400 whitespace-nowrap">{ep.scope ? `API Key (${ep.scope})` : ep.auth}</td>
                            <td className="py-2 px-3 text-right whitespace-nowrap">
                              {PLAYGROUND_ID_SET.has(ep.id) && (
                                <button
                                  onClick={(ev) => { ev.stopPropagation(); openInPlayground(ep.id); }}
                                  className="px-2 py-0.5 rounded bg-cyan-500/15 text-cyan-300 hover:bg-cyan-500/30 text-[10px] font-semibold"
                                >
                                  Try Live →
                                </button>
                              )}
                            </td>
                          </tr>
                        ))}
                      </tbody>
                    </table>
                  </div>
                </div>
              )}

              {/* Detailed Cards Grouped by Category */}
              <div className="space-y-6">
                {groupedCatalog.map(([category, items]) => (
                  <div key={category} className="space-y-3">
                    <div className="flex items-center justify-between border-b border-slate-800 pb-2">
                      <h3 className="text-sm font-bold text-cyan-300 tracking-wide uppercase">{category}</h3>
                      <span className="text-[11px] font-mono text-slate-500">{items.length} endpoint(s)</span>
                    </div>

                    {items.map((ep) => {
                      const collapsed = Boolean(collapsedIds[ep.id]);
                      return (
                        <div
                          id={`doc-ep-${ep.id}`}
                          key={ep.id}
                          className="rounded-2xl bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 overflow-hidden scroll-mt-4"
                        >
                          <div
                            onClick={() => setCollapsedIds((prev) => ({ ...prev, [ep.id]: !prev[ep.id] }))}
                            className="p-4 flex flex-wrap items-center justify-between gap-3 cursor-pointer hover:bg-slate-950/40 transition-colors"
                          >
                            <div className="flex flex-wrap items-center gap-2.5 min-w-0">
                              {collapsed ? <ChevronRight className="w-4 h-4 text-slate-400 shrink-0" /> : <ChevronDown className="w-4 h-4 text-cyan-400 shrink-0" />}
                              <span className={`px-2 py-0.5 rounded border font-mono text-[11px] font-bold ${METHOD_BADGE[ep.method] || 'bg-slate-800 text-slate-200'}`}>
                                {ep.method}
                              </span>
                              <code className="font-mono text-xs font-bold text-slate-100 break-all">{ep.path}</code>
                              <span className="text-xs text-slate-400">— {ep.title}</span>
                            </div>

                            <div className="flex items-center gap-2 shrink-0">
                              <span className="px-2 py-0.5 rounded-full bg-slate-950 border border-slate-800 text-[10px] font-mono text-slate-300">
                                {ep.auth}
                              </span>
                              <button
                                onClick={(ev) => { ev.stopPropagation(); copyText(`url-${ep.id}`, `${cleanBase}${ep.path}`); }}
                                className="p-1.5 rounded-lg bg-slate-800 hover:bg-slate-700 text-slate-300"
                                title="Copy full endpoint URL"
                              >
                                {copiedId === `url-${ep.id}` ? <Check className="w-3.5 h-3.5 text-emerald-400" /> : <Copy className="w-3.5 h-3.5" />}
                              </button>
                              {PLAYGROUND_ID_SET.has(ep.id) && (
                                <button
                                  onClick={(ev) => { ev.stopPropagation(); openInPlayground(ep.id); }}
                                  className="flex items-center gap-1 px-2.5 py-1 rounded-lg bg-cyan-500/20 hover:bg-cyan-500/30 text-cyan-300 text-[11px] font-semibold"
                                >
                                  Try in Playground <ExternalLink className="w-3 h-3" />
                                </button>
                              )}
                            </div>
                          </div>

                          {!collapsed && (
                            <div className="px-4 pb-4 pt-1 border-t border-slate-800/80 space-y-4">
                              <p className="text-xs text-slate-300 leading-relaxed">{ep.summary}</p>

                              {ep.params && ep.params.length > 0 && (
                                <div className="overflow-x-auto rounded-xl border border-slate-800">
                                  <table className="w-full text-left text-xs">
                                    <thead className="bg-slate-950/90 text-[10px] uppercase text-slate-400 border-b border-slate-800">
                                      <tr>
                                        <th className="py-2 px-3">Parameter</th>
                                        <th className="py-2 px-3">In</th>
                                        <th className="py-2 px-3">Type</th>
                                        <th className="py-2 px-3">Required</th>
                                        <th className="py-2 px-3">Default</th>
                                        <th className="py-2 px-3">Description</th>
                                      </tr>
                                    </thead>
                                    <tbody className="divide-y divide-slate-800/70">
                                      {ep.params.map((p) => (
                                        <tr key={`${ep.id}-${p.in}-${p.name}`}>
                                          <td className="py-2 px-3 font-mono font-bold text-cyan-300 whitespace-nowrap">{p.name}</td>
                                          <td className="py-2 px-3 font-mono text-[10px] text-slate-400">{p.in}</td>
                                          <td className="py-2 px-3 font-mono text-[11px] text-violet-300">{p.type}</td>
                                          <td className="py-2 px-3">
                                            {p.required ? (
                                              <span className="px-1.5 py-0.5 rounded bg-rose-500/20 text-rose-300 text-[10px] font-bold">Required</span>
                                            ) : (
                                              <span className="text-[10px] text-slate-500">Optional</span>
                                            )}
                                          </td>
                                          <td className="py-2 px-3 font-mono text-[10px] text-slate-400">{p.default || '—'}</td>
                                          <td className="py-2 px-3 text-slate-300">{p.description}</td>
                                        </tr>
                                      ))}
                                    </tbody>
                                  </table>
                                </div>
                              )}

                              <div className={`grid grid-cols-1 ${ep.request_example ? 'lg:grid-cols-2' : ''} gap-3`}>
                                {ep.request_example && (
                                  <div className="rounded-xl bg-[#070d1d] border border-slate-800 overflow-hidden">
                                    <div className="px-3 py-1.5 bg-slate-950 border-b border-slate-800 flex items-center justify-between text-[10px] font-mono text-slate-400">
                                      <span>REQUEST BODY EXAMPLE</span>
                                      <button onClick={() => copyText(`req-${ep.id}`, ep.request_example!)} className="text-cyan-400 hover:underline">
                                        {copiedId === `req-${ep.id}` ? 'Copied' : 'Copy'}
                                      </button>
                                    </div>
                                    <pre className="p-3 text-[11px] font-mono text-cyan-100 overflow-x-auto terminal-scroll">{ep.request_example}</pre>
                                  </div>
                                )}
                                <div className="rounded-xl bg-[#070d1d] border border-slate-800 overflow-hidden">
                                  <div className="px-3 py-1.5 bg-slate-950 border-b border-slate-800 flex items-center justify-between text-[10px] font-mono text-slate-400">
                                    <span>RESPONSE EXAMPLE (<span className="text-emerald-400">HTTP {ep.response_status}</span>)</span>
                                    <button onClick={() => copyText(`res-${ep.id}`, ep.response_example)} className="text-cyan-400 hover:underline">
                                      {copiedId === `res-${ep.id}` ? 'Copied' : 'Copy'}
                                    </button>
                                  </div>
                                  <pre className="p-3 text-[11px] font-mono text-emerald-200 overflow-x-auto terminal-scroll">{ep.response_example}</pre>
                                </div>
                              </div>
                            </div>
                          )}
                        </div>
                      );
                    })}
                  </div>
                ))}
              </div>

              {/* Error Codes & Webhook Verification Reference */}
              <div className="grid grid-cols-1 lg:grid-cols-2 gap-5">
                <div className="p-5 rounded-2xl bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 space-y-3">
                  <div className="text-sm font-bold">HTTP Status & Error Code Reference</div>
                  <div className="divide-y divide-slate-800 text-xs">
                    {ERROR_CODES.map(([code, desc]) => (
                      <div key={code} className="py-2 flex items-start gap-3">
                        <span className="font-mono font-bold text-cyan-300 w-36 shrink-0">{code}</span>
                        <span className="text-slate-300">{desc}</span>
                      </div>
                    ))}
                  </div>
                </div>

                <div className="p-5 rounded-2xl bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 space-y-3">
                  <div className="flex items-center justify-between gap-2">
                    <div className="text-sm font-bold flex items-center gap-1.5">
                      <ShieldCheck className="w-4 h-4 text-emerald-400" /> Signed Webhooks (`X-TSL-Telephony-Signature`)
                    </div>
                    <div className="flex gap-1">
                      {(['typescript', 'python', 'go'] as const).map((wl) => (
                        <button
                          key={wl}
                          onClick={() => setWebhookLang(wl)}
                          className={`px-2 py-0.5 rounded text-[10px] font-bold ${webhookLang === wl ? 'bg-emerald-500 text-slate-950' : 'bg-slate-800 text-slate-300'}`}
                        >
                          {wl.toUpperCase()}
                        </button>
                      ))}
                    </div>
                  </div>
                  <p className="text-[11px] text-slate-400">
                    Events emitted: <code>sms.sent</code>, <code>sms.delivered</code>, <code>sms.failed</code>, <code>sms.received</code>, <code>opt_out.detected</code>.
                  </p>
                  <pre className="p-3 rounded-xl bg-slate-950 text-[11px] font-mono text-slate-200 overflow-x-auto terminal-scroll">
                    {webhookVerifySnippet}
                  </pre>
                </div>
              </div>
            </>
          )}
        </div>
      )}

      {/* ==================== VIEW 2: INTERACTIVE PLAYGROUND & MULTI-LANGUAGE SDK GENERATOR ==================== */}
      {viewMode === 'playground' && (
        <div className="space-y-5">
          <div className="flex flex-wrap gap-2">
            <button onClick={() => applyPreset('otp')} className="px-3 py-1.5 rounded-lg bg-emerald-500/15 border border-emerald-500/30 text-emerald-300 text-xs font-medium hover:bg-emerald-500/25">
              Preset: Instant Auto-Delete OTP
            </button>
            <button onClick={() => applyPreset('marketing')} className="px-3 py-1.5 rounded-lg bg-cyan-500/15 border border-cyan-500/30 text-cyan-300 text-xs font-medium hover:bg-cyan-500/25">
              Preset: Anti-Spam Bulk Follow-Up
            </button>
            <button onClick={() => applyPreset('carrier')} className="px-3 py-1.5 rounded-lg bg-violet-500/15 border border-violet-500/30 text-violet-300 text-xs font-medium hover:bg-violet-500/25">
              Preset: Carrier-Match SIM Routing
            </button>
          </div>

          <div className="grid grid-cols-2 md:grid-cols-4 gap-2">
            {PLAYGROUND_ENDPOINTS.map((ep) => {
              const active = ep.key === endpoint;
              return (
                <button
                  key={ep.key}
                  onClick={() => setEndpoint(ep.key)}
                  className={`p-3 rounded-xl border text-left transition-all ${
                    active ? 'bg-cyan-500/15 border-cyan-400 shadow-lg shadow-cyan-500/10' : 'bg-white dark:bg-slate-900 border-slate-200 dark:border-slate-800 hover:border-slate-600'
                  }`}
                >
                  <div className="flex items-center justify-between gap-1 mb-1">
                    <span className={`text-[10px] font-bold px-1.5 py-0.5 rounded font-mono ${ep.method === 'POST' ? 'bg-emerald-500/20 text-emerald-300' : 'bg-sky-500/20 text-sky-300'}`}>{ep.method}</span>
                    <span className="text-[10px] font-mono text-slate-500">{ep.scope}</span>
                  </div>
                  <div className="text-xs font-semibold truncate">{ep.label}</div>
                  <div className="text-[10px] font-mono text-slate-400 truncate mt-0.5">{ep.path}</div>
                </button>
              );
            })}
          </div>

          <div className="grid grid-cols-1 xl:grid-cols-12 gap-5">
            <div className="xl:col-span-5 p-5 rounded-2xl bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 space-y-4">
              <div>
                <div className="text-sm font-bold flex items-center gap-2"><Sparkles className="w-4 h-4 text-cyan-400" /> {epMeta.label} Parameters</div>
                <p className="text-[11px] text-slate-400 mt-0.5">{epMeta.summary}</p>
              </div>

              <div className="grid grid-cols-1 gap-2.5 p-3 rounded-xl bg-slate-50 dark:bg-slate-950/70 border border-slate-200 dark:border-slate-800">
                <div>
                  <label className="text-[11px] text-slate-400 font-medium flex items-center gap-1"><Globe className="w-3 h-3" /> Server Base URL</label>
                  <input value={baseUrl} onChange={(e) => setBaseUrl(e.target.value)} className={`${inputCls} font-mono mt-1`} />
                </div>
                <div>
                  <label className="text-[11px] text-slate-400 font-medium flex items-center justify-between">
                    <span>X-API-Key Header</span>
                    {apiKeys.length > 0 && <span className="text-[10px] text-cyan-400">{apiKeys.filter((k) => k.active).length} active key(s)</span>}
                  </label>
                  <input value={apiKeyInput} onChange={(e) => setApiKeyInput(e.target.value)} placeholder="tsl_tel_live_..." className={`${inputCls} font-mono mt-1`} />
                </div>
                <label className="flex items-center gap-2 text-[11px] text-slate-300 cursor-pointer">
                  <input type="checkbox" checked={useAdminSessionForTest} onChange={(e) => setUseAdminSessionForTest(e.target.checked)} />
                  Use my current Admin Bearer Session when clicking "Run Live Request"
                </label>
              </div>

              {(endpoint === 'sms_send' || endpoint === 'otp_send' || endpoint === 'sms_bulk' || endpoint === 'gateways_list') && (
                <div className="grid grid-cols-2 gap-3">
                  <div>
                    <label className="text-[11px] text-slate-400 flex items-center gap-1"><Layers className="w-3 h-3" /> Phone Pool</label>
                    <select value={pool} onChange={(e) => setPool(e.target.value)} className={`${inputCls} mt-1`}>
                      <option value="default">default (Default Pool)</option>
                      {pools.filter((p) => p.slug !== 'default').map((p) => (
                        <option key={p.id} value={p.slug}>{p.slug} — {p.name} ({p.active_gateways} online)</option>
                      ))}
                      {endpoint === 'gateways_list' && <option value="all">All Pools</option>}
                    </select>
                  </div>
                  {endpoint !== 'gateways_list' && (
                    <div>
                      <label className="text-[11px] text-slate-400 flex items-center gap-1"><Zap className="w-3 h-3" /> Routing Strategy</label>
                      <select value={strategy} onChange={(e) => setStrategy(e.target.value as any)} className={`${inputCls} mt-1`}>
                        <option value="random">random</option>
                        <option value="round_robin">round_robin</option>
                        <option value="least_used">least_used</option>
                        <option value="carrier_match">carrier_match</option>
                        <option value="sticky_conversation">sticky_conversation</option>
                        <option value="pinned">pinned</option>
                      </select>
                    </div>
                  )}
                  {(endpoint === 'sms_send' || endpoint === 'otp_send') && (
                    <div>
                      <label className="text-[11px] text-slate-400 flex items-center gap-1"><Smartphone className="w-3 h-3" /> SIM Slot</label>
                      <select value={simSlot} onChange={(e) => setSimSlot(Number(e.target.value))} className={`${inputCls} mt-1`}>
                        <option value={0}>Auto (Any Active SIM)</option>
                        <option value={1}>SIM Slot 1</option>
                        <option value={2}>SIM Slot 2</option>
                      </select>
                    </div>
                  )}
                  {(endpoint === 'sms_send' || endpoint === 'sms_bulk') && (
                    <div>
                      <label className="text-[11px] text-slate-400">Mode</label>
                      <select value={mode} onChange={(e) => {
                        const m = e.target.value as any;
                        setMode(m);
                        if (m === 'otp') { setDeleteAfterSend(true); setTrackConversation(false); }
                        if (m === 'marketing' || m === 'conversation') { setDeleteAfterSend(false); setTrackConversation(true); }
                      }} className={`${inputCls} mt-1`}>
                        <option value="otp">otp</option>
                        <option value="transactional">transactional</option>
                        <option value="marketing">marketing</option>
                        <option value="conversation">conversation</option>
                      </select>
                    </div>
                  )}
                  {strategy === 'pinned' && endpoint === 'sms_send' && (
                    <div className="col-span-2">
                      <label className="text-[11px] text-slate-400">Pinned Gateway</label>
                      <select value={gatewayId} onChange={(e) => setGatewayId(e.target.value)} className={`${inputCls} mt-1`}>
                        <option value="">Select gateway...</option>
                        {gateways.map((g) => <option key={g.id} value={g.id}>{g.name} ({g.online ? 'ONLINE' : 'OFFLINE'})</option>)}
                      </select>
                    </div>
                  )}
                </div>
              )}

              {(endpoint === 'sms_send' || endpoint === 'otp_send' || endpoint === 'sms_bulk') && (
                <div className="grid grid-cols-1 sm:grid-cols-2 gap-2.5">
                  <label className={`p-3 rounded-xl border cursor-pointer ${deleteAfterSend ? 'bg-amber-500/10 border-amber-500/40' : 'bg-slate-950/40 border-slate-800'}`}>
                    <div className="flex items-center justify-between">
                      <span className="text-xs font-semibold flex items-center gap-1.5 text-amber-300"><Trash2 className="w-3.5 h-3.5" /> Auto-Delete SMS</span>
                      <input type="checkbox" checked={deleteAfterSend} onChange={(e) => setDeleteAfterSend(e.target.checked)} />
                    </div>
                    <p className="text-[10px] text-slate-400 mt-1">Purge sent OTP immediately from phone SMS inbox.</p>
                  </label>
                  {endpoint !== 'otp_send' && (
                    <label className={`p-3 rounded-xl border cursor-pointer ${trackConversation ? 'bg-cyan-500/10 border-cyan-500/40' : 'bg-slate-950/40 border-slate-800'}`}>
                      <div className="flex items-center justify-between">
                        <span className="text-xs font-semibold flex items-center gap-1.5 text-cyan-300"><MessageSquare className="w-3.5 h-3.5" /> Follow-Up Thread</span>
                        <input type="checkbox" checked={trackConversation} onChange={(e) => setTrackConversation(e.target.checked)} />
                      </div>
                      <p className="text-[10px] text-slate-400 mt-1">Auto-track replies with sticky SIM routing.</p>
                    </label>
                  )}
                </div>
              )}

              {(endpoint === 'sms_send' || endpoint === 'otp_send' || endpoint === 'otp_verify') && (
                <div className="grid grid-cols-2 gap-3">
                  <div className={endpoint === 'sms_send' && trackConversation ? '' : 'col-span-2'}>
                    <label className="text-[11px] text-slate-400">Recipient Phone (E.164)</label>
                    <input value={toNumber} onChange={(e) => setToNumber(e.target.value)} className={`${inputCls} font-mono mt-1`} />
                  </div>
                  {endpoint === 'sms_send' && trackConversation && (
                    <div>
                      <label className="text-[11px] text-slate-400">Contact Name</label>
                      <input value={contactName} onChange={(e) => setContactName(e.target.value)} className={`${inputCls} mt-1`} />
                    </div>
                  )}
                </div>
              )}

              {(endpoint === 'sms_send' || endpoint === 'conversation_reply') && (
                <div>
                  {endpoint === 'conversation_reply' && (
                    <div className="mb-2.5">
                      <label className="text-[11px] text-slate-400">Conversation ID</label>
                      <input value={conversationId} onChange={(e) => setConversationId(e.target.value)} className={`${inputCls} font-mono mt-1`} />
                    </div>
                  )}
                  <label className="text-[11px] text-slate-400">Message Body</label>
                  <textarea rows={3} value={messageText} onChange={(e) => setMessageText(e.target.value)} className={`${inputCls} mt-1`} />
                </div>
              )}

              {endpoint === 'otp_send' && (
                <div className="grid grid-cols-3 gap-2.5">
                  <div><label className="text-[11px] text-slate-400">App Name</label><input value={otpAppName} onChange={(e) => setOtpAppName(e.target.value)} className={`${inputCls} mt-1`} /></div>
                  <div><label className="text-[11px] text-slate-400">Digits</label><select value={otpLength} onChange={(e) => setOtpLength(Number(e.target.value))} className={`${inputCls} mt-1`}><option value={4}>4</option><option value={6}>6</option><option value={8}>8</option></select></div>
                  <div><label className="text-[11px] text-slate-400">TTL (min)</label><input type="number" min={1} max={60} value={otpTTL} onChange={(e) => setOtpTTL(Number(e.target.value))} className={`${inputCls} mt-1`} /></div>
                  <div className="col-span-3"><label className="text-[11px] text-slate-400">OTP Template</label><input value={otpTemplate} onChange={(e) => setOtpTemplate(e.target.value)} className={`${inputCls} mt-1`} /></div>
                </div>
              )}

              {endpoint === 'otp_verify' && (
                <div className="grid grid-cols-2 gap-3">
                  <div><label className="text-[11px] text-slate-400">Challenge ID</label><input value={challengeId} onChange={(e) => setChallengeId(e.target.value)} className={`${inputCls} font-mono mt-1`} /></div>
                  <div><label className="text-[11px] text-slate-400">Code</label><input value={otpVerifyCode} onChange={(e) => setOtpVerifyCode(e.target.value)} className={`${inputCls} font-mono mt-1`} /></div>
                </div>
              )}

              {endpoint === 'sms_bulk' && (
                <div className="space-y-2.5">
                  <div><label className="text-[11px] text-slate-400">Campaign Name</label><input value={campaignName} onChange={(e) => setCampaignName(e.target.value)} className={`${inputCls} mt-1`} /></div>
                  <div><label className="text-[11px] text-slate-400">Template</label><textarea rows={2} value={bulkTemplate} onChange={(e) => setBulkTemplate(e.target.value)} className={`${inputCls} mt-1`} /></div>
                  <div className="grid grid-cols-2 gap-3">
                    <div><label className="text-[11px] text-slate-400">Jitter Min (ms)</label><input type="number" value={jitterMinMs} onChange={(e) => setJitterMinMs(Number(e.target.value))} className={`${inputCls} mt-1`} /></div>
                    <div><label className="text-[11px] text-slate-400">Jitter Max (ms)</label><input type="number" value={jitterMaxMs} onChange={(e) => setJitterMaxMs(Number(e.target.value))} className={`${inputCls} mt-1`} /></div>
                  </div>
                </div>
              )}

              {endpoint === 'conversations_list' && (
                <div>
                  <label className="text-[11px] text-slate-400">Status</label>
                  <select value={convStatusFilter} onChange={(e) => setConvStatusFilter(e.target.value)} className={`${inputCls} mt-1`}>
                    <option value="all">all</option><option value="open">open</option><option value="awaiting_reply">awaiting_reply</option><option value="resolved">resolved</option><option value="opted_out">opted_out</option>
                  </select>
                </div>
              )}

              {endpoint === 'message_get' && (
                <div><label className="text-[11px] text-slate-400">Message ID</label><input value={messageId} onChange={(e) => setMessageId(e.target.value)} className={`${inputCls} font-mono mt-1`} /></div>
              )}

              {(endpoint === 'sms_send' || endpoint === 'otp_send' || endpoint === 'sms_bulk') && (
                <div><label className="text-[11px] text-slate-400">Callback Webhook URL (optional)</label><input value={webhookUrl} onChange={(e) => setWebhookUrl(e.target.value)} placeholder="https://yourapp.com/webhooks/tsl" className={`${inputCls} font-mono mt-1`} /></div>
              )}
            </div>

            <div className="xl:col-span-7 space-y-4">
              <div className="rounded-2xl bg-[#070d1d] border border-slate-800 overflow-hidden shadow-xl">
                <div className="flex flex-wrap items-center justify-between gap-2 px-4 py-3 border-b border-slate-800 bg-slate-900/80">
                  <div className="flex flex-wrap gap-1.5">
                    {([['curl', 'cURL'], ['python', 'Python'], ['typescript', 'TypeScript'], ['nodejs', 'Node (Axios)'], ['go', 'Go'], ['php', 'PHP'], ['kotlin', 'Kotlin']] as [CodeLang, string][]).map(([k, lbl]) => (
                      <button key={k} onClick={() => setLang(k)} className={`px-2.5 py-1 rounded-lg text-xs font-medium ${lang === k ? 'bg-cyan-500 text-slate-950 font-bold' : 'bg-slate-800 text-slate-300 hover:bg-slate-700'}`}>
                        {lbl}
                      </button>
                    ))}
                  </div>
                  <div className="flex items-center gap-2">
                    <button onClick={copyCode} className="flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-slate-800 hover:bg-slate-700 text-xs text-slate-200">
                      {copied ? <Check className="w-3.5 h-3.5 text-emerald-400" /> : <Copy className="w-3.5 h-3.5" />} {copied ? 'Copied' : 'Copy'}
                    </button>
                    <button disabled={running} onClick={runLiveRequest} className="flex items-center gap-1.5 px-3.5 py-1.5 rounded-lg bg-gradient-to-r from-cyan-500 to-emerald-500 text-slate-950 font-bold text-xs disabled:opacity-50">
                      <Play className="w-3.5 h-3.5" /> {running ? 'Sending...' : 'Run Live Request'}
                    </button>
                  </div>
                </div>
                <div className="px-4 py-2 bg-slate-950/60 border-b border-slate-800/80 flex items-center justify-between text-[11px] font-mono">
                  <span className="text-slate-400 truncate"><span className="text-emerald-400 font-bold mr-2">{method}</span>{resolvedPath}</span>
                  <span className="text-cyan-400 shrink-0 ml-2">Scope: {epMeta.scope}</span>
                </div>
                <pre className="p-4 text-xs font-mono text-cyan-100 overflow-x-auto terminal-scroll leading-relaxed max-h-[400px]">
                  {generatedCode}
                </pre>
              </div>

              {testResult && (
                <div className="rounded-2xl bg-[#070d1d] border border-slate-800 overflow-hidden">
                  <div className="px-4 py-2.5 bg-slate-900/90 border-b border-slate-800 flex items-center justify-between text-xs">
                    <span className="font-semibold flex items-center gap-1.5"><Terminal className="w-4 h-4 text-emerald-400" /> Live Response</span>
                    <div className="flex items-center gap-2 font-mono">
                      <span className={`px-2 py-0.5 rounded font-bold ${testResult.status >= 200 && testResult.status < 300 ? 'bg-emerald-500/20 text-emerald-300' : 'bg-red-500/20 text-red-300'}`}>
                        HTTP {testResult.status || 'ERR'}
                      </span>
                      <span className="text-slate-400">{testResult.latencyMs} ms</span>
                    </div>
                  </div>
                  <pre className="p-4 text-xs font-mono text-emerald-200 overflow-x-auto terminal-scroll max-h-60">{testResult.body}</pre>
                </div>
              )}
            </div>
          </div>
        </div>
      )}
    </div>
  );
};
