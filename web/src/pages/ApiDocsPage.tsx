import React, { useMemo, useState } from 'react';
import {
  Code2, Copy, Check, Play, ShieldCheck, Trash2, MessageSquare, Sparkles,
  Smartphone, Layers, Zap, Terminal, Globe,
} from 'lucide-react';
import { getAccessToken, getServerBaseUrl } from '../api/client';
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

interface ApiDocsPageProps {
  pools: Pool[];
  gateways: Gateway[];
  apiKeys: APIKey[];
}

const ENDPOINTS: {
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

export const ApiDocsPage: React.FC<ApiDocsPageProps> = ({ pools, gateways, apiKeys }) => {
  const [endpoint, setEndpoint] = useState<EndpointKey>('sms_send');
  const [lang, setLang] = useState<CodeLang>('python');
  const [webhookLang, setWebhookLang] = useState<'python' | 'typescript' | 'go'>('typescript');
  const [copied, setCopied] = useState(false);

  // Dynamic parameters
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

  // OTP params
  const [otpAppName, setOtpAppName] = useState('TSL Pay');
  const [otpLength, setOtpLength] = useState(6);
  const [otpTTL, setOtpTTL] = useState(10);
  const [otpTemplate, setOtpTemplate] = useState('Your {{app}} code is {{code}}. Valid for {{ttl}} minutes.');
  const [challengeId, setChallengeId] = useState('chal_replace_me');
  const [otpVerifyCode, setOtpVerifyCode] = useState('492817');

  // Bulk params
  const [campaignName, setCampaignName] = useState('Weekend VIP Promo');
  const [bulkTemplate, setBulkTemplate] = useState('Hi {{name}}, enjoy 20% off today at TSL! Reply STOP to opt out.');
  const [jitterMinMs, setJitterMinMs] = useState(2500);
  const [jitterMaxMs, setJitterMaxMs] = useState(6500);

  // Path ID params
  const [conversationId, setConversationId] = useState('conv_replace_me');
  const [messageId, setMessageId] = useState('msg_replace_me');
  const [convStatusFilter, setConvStatusFilter] = useState('open');

  // Live test runner state
  const [running, setRunning] = useState(false);
  const [testResult, setTestResult] = useState<{ status: number; latencyMs: number; body: string } | null>(null);

  const epMeta = ENDPOINTS.find((e) => e.key === endpoint)!;

  const { fullUrl, resolvedPath, method, payload } = useMemo(() => {
    const cleanBase = baseUrl.trim().replace(/\/+$/, '');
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
      body = {
        to: toNumber,
        challenge_id: challengeId,
        code: otpVerifyCode,
      };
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

    return {
      fullUrl: `${cleanBase}${p}`,
      resolvedPath: p,
      method: epMeta.method,
      payload: body,
    };
  }, [
    baseUrl, epMeta, endpoint, toNumber, contactName, messageText, mode, pool, strategy,
    gatewayId, simSlot, deleteAfterSend, trackConversation, webhookUrl, otpAppName,
    otpLength, otpTTL, otpTemplate, challengeId, otpVerifyCode, campaignName, bulkTemplate,
    jitterMinMs, jitterMaxMs, conversationId, messageId, convStatusFilter,
  ]);

  const jsonBodyPretty = useMemo(() => (payload ? JSON.stringify(payload, null, 2) : ''), [payload]);

  const generatedCode = useMemo(() => {
    const key = apiKeyInput.trim() || 'tsl_tel_live_YOUR_API_KEY';

    if (lang === 'curl') {
      if (method === 'GET') {
        return `curl -X GET "${fullUrl}" \\\n  -H "X-API-Key: ${key}"`;
      }
      return `curl -X POST "${fullUrl}" \\\n  -H "Content-Type: application/json" \\\n  -H "X-API-Key: ${key}" \\\n  -d '${jsonBodyPretty}'`;
    }

    if (lang === 'python') {
      if (method === 'GET') {
        return `import requests

url = "${fullUrl}"
headers = {
    "X-API-Key": "${key}",
}

response = requests.get(url, headers=headers, timeout=15)
response.raise_for_status()
print(response.json())`;
      }
      const pyDict = jsonBodyPretty
        .replace(/: true/g, ': True')
        .replace(/: false/g, ': False')
        .replace(/: null/g, ': None');
      return `import requests

url = "${fullUrl}"
headers = {
    "Content-Type": "application/json",
    "X-API-Key": "${key}",
}
payload = ${pyDict}

response = requests.post(url, json=payload, headers=headers, timeout=15)
response.raise_for_status()
data = response.json()
print("Response:", data)`;
    }

    if (lang === 'typescript') {
      if (method === 'GET') {
        return `const response = await fetch("${fullUrl}", {
  method: "GET",
  headers: {
    "X-API-Key": "${key}",
  },
});

if (!response.ok) {
  throw new Error(\`TSL Telephony API error \${response.status}: \${await response.text()}\`);
}
const data = await response.json();
console.log(data);`;
      }
      return `const payload = ${jsonBodyPretty};

const response = await fetch("${fullUrl}", {
  method: "POST",
  headers: {
    "Content-Type": "application/json",
    "X-API-Key": "${key}",
  },
  body: JSON.stringify(payload),
});

if (!response.ok) {
  throw new Error(\`TSL Telephony API error \${response.status}: \${await response.text()}\`);
}
const data = await response.json();
console.log("Routed SMS Response:", data);`;
    }

    if (lang === 'nodejs') {
      if (method === 'GET') {
        return `import axios from "axios";

const { data } = await axios.get("${fullUrl}", {
  headers: { "X-API-Key": "${key}" },
  timeout: 15000,
});
console.log(data);`;
      }
      return `import axios from "axios";

const { data } = await axios.post(
  "${fullUrl}",
  ${jsonBodyPretty},
  {
    headers: {
      "Content-Type": "application/json",
      "X-API-Key": "${key}",
    },
    timeout: 15000,
  },
);
console.log(data);`;
    }

    if (lang === 'go') {
      if (method === 'GET') {
        return `package main

import (
	"fmt"
	"io"
	"net/http"
)

func main() {
	req, _ := http.NewRequest("GET", "${fullUrl}", nil)
	req.Header.Set("X-API-Key", "${key}")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		panic(err)
	}
	defer resp.Body.Close()
	out, _ := io.ReadAll(resp.Body)
	fmt.Printf("HTTP %d: %s\\n", resp.StatusCode, string(out))
}`;
      }
      return `package main

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
)

func main() {
	body := []byte(\`${jsonBodyPretty}\`)
	req, _ := http.NewRequest("POST", "${fullUrl}", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-API-Key", "${key}")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		panic(err)
	}
	defer resp.Body.Close()
	out, _ := io.ReadAll(resp.Body)
	fmt.Printf("HTTP %d: %s\\n", resp.StatusCode, string(out))
}`;
    }

    if (lang === 'php') {
      if (method === 'GET') {
        return `<?php
$ch = curl_init("${fullUrl}");
curl_setopt_array($ch, [
    CURLOPT_RETURNTRANSFER => true,
    CURLOPT_HTTPHEADER => [
        "X-API-Key: ${key}",
    ],
]);
$response = curl_exec($ch);
$status = curl_getinfo($ch, CURLINFO_HTTP_CODE);
curl_close($ch);
echo "HTTP {$status}: {$response}\\n";`;
      }
      const escaped = jsonBodyPretty.replace(/'/g, "\\'");
      return `<?php
$payload = '${escaped}';

$ch = curl_init("${fullUrl}");
curl_setopt_array($ch, [
    CURLOPT_POST => true,
    CURLOPT_RETURNTRANSFER => true,
    CURLOPT_HTTPHEADER => [
        "Content-Type: application/json",
        "X-API-Key: ${key}",
    ],
    CURLOPT_POSTFIELDS => $payload,
]);
$response = curl_exec($ch);
$status = curl_getinfo($ch, CURLINFO_HTTP_CODE);
curl_close($ch);
echo "HTTP {$status}: {$response}\\n";`;
    }

    // Kotlin (OkHttp)
    if (method === 'GET') {
      return `import okhttp3.OkHttpClient
import okhttp3.Request

val client = OkHttpClient()
val request = Request.Builder()
    .url("${fullUrl}")
    .addHeader("X-API-Key", "${key}")
    .get()
    .build()

client.newCall(request).execute().use { resp ->
    println("HTTP \${resp.code}: \${resp.body?.string()}")
}`;
    }
    return `import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody

val client = OkHttpClient()
val json = """
${jsonBodyPretty}
""".trimIndent()

val request = Request.Builder()
    .url("${fullUrl}")
    .addHeader("X-API-Key", "${key}")
    .post(json.toRequestBody("application/json".toMediaType()))
    .build()

client.newCall(request).execute().use { resp ->
    println("HTTP \${resp.code}: \${resp.body?.string()}")
}`;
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
      setEndpoint('otp_send');
      setMode('otp');
      setPool(pools.find((p) => p.slug === 'otp')?.slug || 'default');
      setStrategy('random');
      setDeleteAfterSend(true);
      setTrackConversation(false);
    } else if (preset === 'marketing') {
      setEndpoint('sms_bulk');
      setMode('marketing');
      setPool(pools.find((p) => p.slug === 'marketing')?.slug || 'default');
      setStrategy('least_used');
      setDeleteAfterSend(false);
      setTrackConversation(true);
      setJitterMinMs(3000);
      setJitterMaxMs(8000);
    } else {
      setEndpoint('sms_send');
      setMode('transactional');
      setPool('default');
      setStrategy('carrier_match');
      setDeleteAfterSend(false);
      setTrackConversation(true);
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
      const res = await fetch(fullUrl, {
        method,
        headers,
        body: payload ? JSON.stringify(payload) : undefined,
      });
      const text = await res.text();
      let pretty = text;
      try {
        pretty = JSON.stringify(JSON.parse(text), null, 2);
      } catch {
        // leave text
      }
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
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h2 className="text-xl font-bold flex items-center gap-2">
            <Code2 className="w-5 h-5 text-cyan-400" /> Dynamic Interactive Developer API Docs
          </h2>
          <p className="text-xs text-slate-400">
            Configure any routing, SIM, OTP auto-delete, pacing jitter, or conversation option below — every language SDK snippet updates live and can be executed immediately.
          </p>
        </div>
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
      </div>

      {/* Endpoint Selector Strip */}
      <div className="grid grid-cols-2 md:grid-cols-4 gap-2">
        {ENDPOINTS.map((ep) => {
          const active = ep.key === endpoint;
          return (
            <button
              key={ep.key}
              onClick={() => setEndpoint(ep.key)}
              className={`p-3 rounded-xl border text-left transition-all ${
                active
                  ? 'bg-cyan-500/15 border-cyan-400 shadow-lg shadow-cyan-500/10'
                  : 'bg-white dark:bg-slate-900 border-slate-200 dark:border-slate-800 hover:border-slate-600'
              }`}
            >
              <div className="flex items-center justify-between gap-1 mb-1">
                <span className={`text-[10px] font-bold px-1.5 py-0.5 rounded font-mono ${ep.method === 'POST' ? 'bg-emerald-500/20 text-emerald-300' : 'bg-sky-500/20 text-sky-300'}`}>
                  {ep.method}
                </span>
                <span className="text-[10px] font-mono text-slate-500">{ep.scope}</span>
              </div>
              <div className="text-xs font-semibold truncate">{ep.label}</div>
              <div className="text-[10px] font-mono text-slate-400 truncate mt-0.5">{ep.path}</div>
            </button>
          );
        })}
      </div>

      {/* Main Split: Dynamic Controls (left) + Live Multi-Language Code & Runner (right) */}
      <div className="grid grid-cols-1 xl:grid-cols-12 gap-5">
        {/* Left: Interactive Parameter Configurator */}
        <div className="xl:col-span-5 p-5 rounded-2xl bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 space-y-4">
          <div>
            <div className="text-sm font-bold flex items-center gap-2">
              <Sparkles className="w-4 h-4 text-cyan-400" /> {epMeta.label} Parameters
            </div>
            <p className="text-[11px] text-slate-400 mt-0.5">{epMeta.summary}</p>
          </div>

          {/* Auth & Server */}
          <div className="grid grid-cols-1 gap-2.5 p-3 rounded-xl bg-slate-50 dark:bg-slate-950/70 border border-slate-200 dark:border-slate-800">
            <div>
              <label className="text-[11px] text-slate-400 font-medium flex items-center gap-1"><Globe className="w-3 h-3" /> Server Base URL</label>
              <input value={baseUrl} onChange={(e) => setBaseUrl(e.target.value)} className={`${inputCls} font-mono mt-1`} />
            </div>
            <div>
              <label className="text-[11px] text-slate-400 font-medium flex items-center justify-between">
                <span>X-API-Key Header (for generated code)</span>
                {apiKeys.length > 0 && <span className="text-[10px] text-cyan-400">{apiKeys.filter((k) => k.active).length} active key(s)</span>}
              </label>
              <input value={apiKeyInput} onChange={(e) => setApiKeyInput(e.target.value)} placeholder="tsl_tel_live_..." className={`${inputCls} font-mono mt-1`} />
            </div>
            <label className="flex items-center gap-2 text-[11px] text-slate-300 cursor-pointer">
              <input type="checkbox" checked={useAdminSessionForTest} onChange={(e) => setUseAdminSessionForTest(e.target.checked)} />
              Use my current Admin Bearer Session when clicking "Run Live Request"
            </label>
          </div>

          {/* Routing Controls for SMS / OTP / Bulk / Gateways */}
          {(endpoint === 'sms_send' || endpoint === 'otp_send' || endpoint === 'sms_bulk' || endpoint === 'gateways_list') && (
            <div className="grid grid-cols-2 gap-3">
              <div>
                <label className="text-[11px] text-slate-400 flex items-center gap-1"><Layers className="w-3 h-3" /> Phone Pool</label>
                <select value={pool} onChange={(e) => setPool(e.target.value)} className={`${inputCls} mt-1`}>
                  <option value="default">default (Default Gateway Pool)</option>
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
                    <option value="random">random (Uniform Random Phone & SIM)</option>
                    <option value="round_robin">round_robin (Strict Rotation)</option>
                    <option value="least_used">least_used (Lowest Hourly Quota)</option>
                    <option value="carrier_match">carrier_match (Match Recipient Carrier)</option>
                    <option value="sticky_conversation">sticky_conversation (Same SIM Thread)</option>
                    <option value="pinned">pinned (Pin Specific Phone)</option>
                  </select>
                </div>
              )}
              {(endpoint === 'sms_send' || endpoint === 'otp_send') && (
                <div>
                  <label className="text-[11px] text-slate-400 flex items-center gap-1"><Smartphone className="w-3 h-3" /> SIM Slot Selection</label>
                  <select value={simSlot} onChange={(e) => setSimSlot(Number(e.target.value))} className={`${inputCls} mt-1`}>
                    <option value={0}>Auto (Any Active SIM)</option>
                    <option value={1}>SIM Slot 1 Only</option>
                    <option value={2}>SIM Slot 2 Only</option>
                  </select>
                </div>
              )}
              {(endpoint === 'sms_send' || endpoint === 'sms_bulk') && (
                <div>
                  <label className="text-[11px] text-slate-400">Message Mode</label>
                  <select value={mode} onChange={(e) => {
                    const m = e.target.value as any;
                    setMode(m);
                    if (m === 'otp') { setDeleteAfterSend(true); setTrackConversation(false); }
                    if (m === 'marketing' || m === 'conversation') { setDeleteAfterSend(false); setTrackConversation(true); }
                  }} className={`${inputCls} mt-1`}>
                    <option value="otp">otp (Auto-Delete Recommended)</option>
                    <option value="transactional">transactional (Alerts / Receipts)</option>
                    <option value="marketing">marketing (Respects STOP Opt-Out)</option>
                    <option value="conversation">conversation (2-Way Follow-Up)</option>
                  </select>
                </div>
              )}
              {strategy === 'pinned' && endpoint === 'sms_send' && (
                <div className="col-span-2">
                  <label className="text-[11px] text-slate-400">Pinned Gateway Phone</label>
                  <select value={gatewayId} onChange={(e) => setGatewayId(e.target.value)} className={`${inputCls} mt-1`}>
                    <option value="">Select gateway phone...</option>
                    {gateways.map((g) => (
                      <option key={g.id} value={g.id}>{g.name} ({g.online ? 'ONLINE' : 'OFFLINE'})</option>
                    ))}
                  </select>
                </div>
              )}
            </div>
          )}

          {/* Smart Toggle Switches: OTP Auto-Delete & Follow-Up Tracking */}
          {(endpoint === 'sms_send' || endpoint === 'otp_send' || endpoint === 'sms_bulk') && (
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-2.5">
              <label className={`p-3 rounded-xl border cursor-pointer transition-colors ${deleteAfterSend ? 'bg-amber-500/10 border-amber-500/40' : 'bg-slate-950/40 border-slate-800'}`}>
                <div className="flex items-center justify-between">
                  <span className="text-xs font-semibold flex items-center gap-1.5 text-amber-300"><Trash2 className="w-3.5 h-3.5" /> Auto-Delete SMS</span>
                  <input type="checkbox" checked={deleteAfterSend} onChange={(e) => setDeleteAfterSend(e.target.checked)} />
                </div>
                <p className="text-[10px] text-slate-400 mt-1">Immediately purge sent OTP from phone SMS inbox (Default SMS App or Root).</p>
              </label>

              {endpoint !== 'otp_send' && (
                <label className={`p-3 rounded-xl border cursor-pointer transition-colors ${trackConversation ? 'bg-cyan-500/10 border-cyan-500/40' : 'bg-slate-950/40 border-slate-800'}`}>
                  <div className="flex items-center justify-between">
                    <span className="text-xs font-semibold flex items-center gap-1.5 text-cyan-300"><MessageSquare className="w-3.5 h-3.5" /> Follow-Up Thread</span>
                    <input type="checkbox" checked={trackConversation} onChange={(e) => setTrackConversation(e.target.checked)} />
                  </div>
                  <p className="text-[10px] text-slate-400 mt-1">Auto-track outbound & inbound replies with sticky SIM routing.</p>
                </label>
              )}
            </div>
          )}

          {/* Endpoint-Specific Inputs */}
          {(endpoint === 'sms_send' || endpoint === 'otp_send' || endpoint === 'otp_verify') && (
            <div className="grid grid-cols-2 gap-3">
              <div className={endpoint === 'sms_send' && trackConversation ? '' : 'col-span-2'}>
                <label className="text-[11px] text-slate-400">Recipient Phone (E.164)</label>
                <input value={toNumber} onChange={(e) => setToNumber(e.target.value)} className={`${inputCls} font-mono mt-1`} />
              </div>
              {endpoint === 'sms_send' && trackConversation && (
                <div>
                  <label className="text-[11px] text-slate-400">Contact Name (optional)</label>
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
              <div>
                <label className="text-[11px] text-slate-400">App Name</label>
                <input value={otpAppName} onChange={(e) => setOtpAppName(e.target.value)} className={`${inputCls} mt-1`} />
              </div>
              <div>
                <label className="text-[11px] text-slate-400">Code Digits</label>
                <select value={otpLength} onChange={(e) => setOtpLength(Number(e.target.value))} className={`${inputCls} mt-1`}>
                  <option value={4}>4 digits</option>
                  <option value={6}>6 digits</option>
                  <option value={8}>8 digits</option>
                </select>
              </div>
              <div>
                <label className="text-[11px] text-slate-400">TTL (mins)</label>
                <input type="number" min={1} max={60} value={otpTTL} onChange={(e) => setOtpTTL(Number(e.target.value))} className={`${inputCls} mt-1`} />
              </div>
              <div className="col-span-3">
                <label className="text-[11px] text-slate-400">OTP Template (supports {'{{app}}'}, {'{{code}}'}, {'{{ttl}}'})</label>
                <input value={otpTemplate} onChange={(e) => setOtpTemplate(e.target.value)} className={`${inputCls} mt-1`} />
              </div>
            </div>
          )}

          {endpoint === 'otp_verify' && (
            <div className="grid grid-cols-2 gap-3">
              <div>
                <label className="text-[11px] text-slate-400">Challenge ID</label>
                <input value={challengeId} onChange={(e) => setChallengeId(e.target.value)} className={`${inputCls} font-mono mt-1`} />
              </div>
              <div>
                <label className="text-[11px] text-slate-400">User-Submitted Code</label>
                <input value={otpVerifyCode} onChange={(e) => setOtpVerifyCode(e.target.value)} className={`${inputCls} font-mono mt-1`} />
              </div>
            </div>
          )}

          {endpoint === 'sms_bulk' && (
            <div className="space-y-2.5">
              <div>
                <label className="text-[11px] text-slate-400">Campaign Name</label>
                <input value={campaignName} onChange={(e) => setCampaignName(e.target.value)} className={`${inputCls} mt-1`} />
              </div>
              <div>
                <label className="text-[11px] text-slate-400">Template (supports {'{{name}}'}, {'{{promo}}'}, etc.)</label>
                <textarea rows={2} value={bulkTemplate} onChange={(e) => setBulkTemplate(e.target.value)} className={`${inputCls} mt-1`} />
              </div>
              <div className="grid grid-cols-2 gap-3">
                <div>
                  <label className="text-[11px] text-slate-400">Anti-Spam Jitter Min (ms)</label>
                  <input type="number" min={0} step={500} value={jitterMinMs} onChange={(e) => setJitterMinMs(Number(e.target.value))} className={`${inputCls} mt-1`} />
                </div>
                <div>
                  <label className="text-[11px] text-slate-400">Anti-Spam Jitter Max (ms)</label>
                  <input type="number" min={0} step={500} value={jitterMaxMs} onChange={(e) => setJitterMaxMs(Number(e.target.value))} className={`${inputCls} mt-1`} />
                </div>
              </div>
            </div>
          )}

          {endpoint === 'conversations_list' && (
            <div>
              <label className="text-[11px] text-slate-400">Filter by Status</label>
              <select value={convStatusFilter} onChange={(e) => setConvStatusFilter(e.target.value)} className={`${inputCls} mt-1`}>
                <option value="all">all</option>
                <option value="open">open</option>
                <option value="awaiting_reply">awaiting_reply</option>
                <option value="resolved">resolved</option>
                <option value="opted_out">opted_out</option>
              </select>
            </div>
          )}

          {endpoint === 'message_get' && (
            <div>
              <label className="text-[11px] text-slate-400">Message ID</label>
              <input value={messageId} onChange={(e) => setMessageId(e.target.value)} className={`${inputCls} font-mono mt-1`} />
            </div>
          )}

          {(endpoint === 'sms_send' || endpoint === 'otp_send' || endpoint === 'sms_bulk') && (
            <div>
              <label className="text-[11px] text-slate-400">Per-Request Callback Webhook URL (optional)</label>
              <input value={webhookUrl} onChange={(e) => setWebhookUrl(e.target.value)} placeholder="https://yourapp.com/webhooks/tsl-sms" className={`${inputCls} font-mono mt-1`} />
            </div>
          )}
        </div>

        {/* Right: Synchronized Multi-Language Code Viewer & Live Runner */}
        <div className="xl:col-span-7 space-y-4">
          <div className="rounded-2xl bg-[#070d1d] border border-slate-800 overflow-hidden shadow-xl">
            <div className="flex flex-wrap items-center justify-between gap-2 px-4 py-3 border-b border-slate-800 bg-slate-900/80">
              <div className="flex flex-wrap gap-1.5">
                {([
                  ['curl', 'cURL'],
                  ['python', 'Python'],
                  ['typescript', 'TypeScript'],
                  ['nodejs', 'Node (Axios)'],
                  ['go', 'Go'],
                  ['php', 'PHP'],
                  ['kotlin', 'Kotlin'],
                ] as [CodeLang, string][]).map(([k, lbl]) => (
                  <button
                    key={k}
                    onClick={() => setLang(k)}
                    className={`px-2.5 py-1 rounded-lg text-xs font-medium transition-colors ${
                      lang === k ? 'bg-cyan-500 text-slate-950 font-bold' : 'bg-slate-800 text-slate-300 hover:bg-slate-700'
                    }`}
                  >
                    {lbl}
                  </button>
                ))}
              </div>

              <div className="flex items-center gap-2">
                <button
                  onClick={copyCode}
                  className="flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-slate-800 hover:bg-slate-700 text-xs text-slate-200"
                >
                  {copied ? <Check className="w-3.5 h-3.5 text-emerald-400" /> : <Copy className="w-3.5 h-3.5" />}
                  {copied ? 'Copied' : 'Copy'}
                </button>
                <button
                  disabled={running}
                  onClick={runLiveRequest}
                  className="flex items-center gap-1.5 px-3.5 py-1.5 rounded-lg bg-gradient-to-r from-cyan-500 to-emerald-500 text-slate-950 font-bold text-xs hover:opacity-95 disabled:opacity-50"
                >
                  <Play className="w-3.5 h-3.5" /> {running ? 'Sending...' : 'Run Live Request'}
                </button>
              </div>
            </div>

            <div className="px-4 py-2 bg-slate-950/60 border-b border-slate-800/80 flex items-center justify-between text-[11px] font-mono">
              <span className="text-slate-400 truncate">
                <span className="text-emerald-400 font-bold mr-2">{method}</span>
                {resolvedPath}
              </span>
              <span className="text-cyan-400 shrink-0 ml-2">Scope: {epMeta.scope}</span>
            </div>

            <pre className="p-4 text-xs font-mono text-cyan-100 overflow-x-auto terminal-scroll leading-relaxed max-h-[380px]">
              {generatedCode}
            </pre>
          </div>

          {/* Live Test Execution Response */}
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
              <pre className="p-4 text-xs font-mono text-emerald-200 overflow-x-auto terminal-scroll max-h-60">
                {testResult.body}
              </pre>
            </div>
          )}

          {/* HMAC-SHA256 Webhook Verification Reference */}
          <div className="rounded-2xl bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 p-4 space-y-3">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div className="text-xs font-bold flex items-center gap-1.5">
                <ShieldCheck className="w-4 h-4 text-emerald-400" /> Signed Webhook Verification (`X-TSL-Telephony-Signature`)
              </div>
              <div className="flex gap-1.5">
                {(['typescript', 'python', 'go'] as const).map((wl) => (
                  <button
                    key={wl}
                    onClick={() => setWebhookLang(wl)}
                    className={`px-2 py-0.5 rounded text-[11px] font-medium ${webhookLang === wl ? 'bg-emerald-500 text-slate-950 font-bold' : 'bg-slate-800 text-slate-300'}`}
                  >
                    {wl.toUpperCase()}
                  </button>
                ))}
              </div>
            </div>
            <p className="text-[11px] text-slate-400">
              Events fired: <code>sms.sent</code>, <code>sms.delivered</code>, <code>sms.failed</code>, <code>sms.received</code>, <code>opt_out.detected</code>. Verify HMAC-SHA256 over <code>{`<X-TSL-Telephony-Timestamp>.<rawBody>`}</code>.
            </p>
            <pre className="p-3 rounded-xl bg-slate-950 text-[11px] font-mono text-slate-200 overflow-x-auto terminal-scroll">
              {webhookVerifySnippet}
            </pre>
          </div>
        </div>
      </div>
    </div>
  );
};
