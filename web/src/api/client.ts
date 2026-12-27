const BASE_URL_KEY = 'tsl_telephony_server_url';
const ACCESS_KEY = 'tsl_telephony_access_token';
const REFRESH_KEY = 'tsl_telephony_refresh_token';

export function getServerBaseUrl(): string {
  const saved = localStorage.getItem(BASE_URL_KEY);
  if (saved) return saved.replace(/\/+$/, '');
  if (typeof window !== 'undefined' && window.location.protocol.startsWith('http') && !window.telephonyDesktop) {
    return window.location.origin;
  }
  return 'http://127.0.0.1:8450';
}

export function setServerBaseUrl(url: string) {
  const clean = url.trim().replace(/\/+$/, '');
  if (!clean) localStorage.removeItem(BASE_URL_KEY);
  else localStorage.setItem(BASE_URL_KEY, clean);
}

export function getAccessToken(): string | null {
  return localStorage.getItem(ACCESS_KEY);
}

export function saveTokens(access: string, refresh?: string) {
  localStorage.setItem(ACCESS_KEY, access);
  if (refresh) localStorage.setItem(REFRESH_KEY, refresh);
}

export function clearTokens() {
  localStorage.removeItem(ACCESS_KEY);
  localStorage.removeItem(REFRESH_KEY);
}

async function tryRefresh(): Promise<boolean> {
  const refresh = localStorage.getItem(REFRESH_KEY);
  if (!refresh) return false;
  try {
    const res = await fetch(`${getServerBaseUrl()}/api/v1/auth/refresh`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ refresh_token: refresh }),
    });
    if (!res.ok) return false;
    const data = await res.json();
    if (data.access_token) {
      saveTokens(data.access_token, data.refresh_token);
      return true;
    }
  } catch {
    // ignore
  }
  return false;
}

export async function apiFetch<T = any>(
  path: string,
  options: RequestInit & { skipAuth?: boolean } = {},
): Promise<T> {
  const doFetch = async () => {
    const headers: Record<string, string> = {
      ...(options.body ? { 'Content-Type': 'application/json' } : {}),
      ...((options.headers as Record<string, string>) || {}),
    };
    const tok = getAccessToken();
    if (!options.skipAuth && tok && !headers.Authorization && !headers['X-API-Key']) {
      headers.Authorization = `Bearer ${tok}`;
    }
    return fetch(`${getServerBaseUrl()}${path}`, { ...options, headers });
  };

  let res = await doFetch();
  if (res.status === 401 && !options.skipAuth) {
    const refreshed = await tryRefresh();
    if (refreshed) {
      res = await doFetch();
    }
  }
  const text = await res.text();
  let json: any = {};
  try {
    json = text ? JSON.parse(text) : {};
  } catch {
    json = { raw: text };
  }
  if (!res.ok) {
    throw new Error(json.error || `HTTP ${res.status}`);
  }
  return json as T;
}

export type WSEventHandler = (ev: { type: string; gateway_id?: string; payload: any }) => void;

export class AdminSocket {
  private ws: WebSocket | null = null;
  private closed = false;
  private timer: number | null = null;

  constructor(private onEvent: WSEventHandler, private onStatus?: (connected: boolean) => void) {}

  connect() {
    this.closed = false;
    const tok = getAccessToken();
    if (!tok) return;
    const base = getServerBaseUrl().replace(/^http/i, 'ws');
    const url = `${base}/ws/admin?token=${encodeURIComponent(tok)}`;
    try {
      this.ws = new WebSocket(url);
      this.ws.onopen = () => this.onStatus?.(true);
      this.ws.onmessage = (e) => {
        try {
          const parsed = JSON.parse(e.data);
          this.onEvent(parsed);
        } catch {
          // ignore
        }
      };
      this.ws.onclose = () => {
        this.onStatus?.(false);
        if (!this.closed) {
          this.timer = window.setTimeout(() => this.connect(), 3500);
        }
      };
      this.ws.onerror = () => this.ws?.close();
    } catch {
      this.onStatus?.(false);
    }
  }

  disconnect() {
    this.closed = true;
    if (this.timer) clearTimeout(this.timer);
    this.ws?.close();
    this.ws = null;
  }
}
