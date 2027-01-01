// frontend/src/lib/api.ts
//
// 统一 API 层 —— 封装桌面模式（Wails bindings）和 Web 模式（HTTP）的差异。
//
// ## 调用约定 (callBinding protocol)
//
// 所有后端方法调用统一为：
//   POST /api/{Service}/{Method}
//   Body: JSON 数组 —— 方法的**位置参数**列表
//   Response: { "result": <值> } 成功，{ "error": "<消息>" } 失败
//
// 示例 —— 添加规则：
//   callBinding('RuleService', 'AddRule', name, localAddr, remoteAddr, upstream, protocol, proxy)
//   → POST /api/RuleService/AddRule
//     Body: ["ssh-proxy","0.0.0.0:2222","192.168.1.100:22","","tcp"]
//     Response: {}  (成功)
//
// ## 模式检测
//
// 桌面模式（isDesktop=true）：动态 import Wails 自动生成的 bindings JavaScript 文件
//   import('../bindings/rproxy/{Service}.js').{Method}(...args)
//
// Web 模式（isDesktop=false）：发 HTTP 请求到同源 API 服务
//
// ## 类型映射
//
// Go 端 Service struct 的每个导出方法自动对应一个 API 方法。
// 前端 TypeScript 接口（RuleDTO/StatsSnapshot/LogEntry）与 Go JSON 标签保持同步。

export interface RewriteOptions {
  rewrite_referer: boolean;
  rewrite_origin: boolean;
  rewrite_location: boolean;
  rewrite_cookie: boolean;
  forward_ws_headers: boolean;
}

export interface RuleDTO {
  name: string;
  local_addr: string;
  remote_addr?: string;
  upstream?: string;
  protocol: string;
  proxy?: string;
  enabled?: boolean;
  active: boolean;
  conn_count: number;
  bytes_in: number;
  bytes_out: number;
  conn_total: number;
  rewrite_referer: boolean;
  rewrite_origin: boolean;
  rewrite_location: boolean;
  rewrite_cookie: boolean;
  forward_ws_headers: boolean;
}

export interface ProxyConfigDTO {
  type: string;
  address: string;
  username: string;
  password: string;
}

export interface StatsSnapshot {
  rules: RuleStats[];
  total_conns: number;
  bytes_in: number;
  bytes_out: number;
}

export interface RuleStats {
  name: string;
  conn_count: number;
  bytes_in: number;
  bytes_out: number;
  conn_total: number;
}

export interface LoginResult {
  token: string;
  expires_at: number;
  username: string;
}

export interface AuthStatusDTO {
  required: boolean;
  authenticated: boolean;
  username: string;
}

export interface LogEntry {
  timestamp: string;
  level: number;
  rule: string;
  message: string;
}

let isDesktop = typeof window !== 'undefined' && !window.location.port?.match(/5173/);

export function setMode(desktop: boolean) {
  isDesktop = desktop;
}

// --- Auth token (JWT, signed with a per-process secret) ---

const TOKEN_STORAGE_KEY = 'rproxy_token';

export function getToken(): string {
  try {
    return localStorage.getItem(TOKEN_STORAGE_KEY) ?? '';
  } catch {
    return '';
  }
}

export function setToken(token: string): void {
  try {
    localStorage.setItem(TOKEN_STORAGE_KEY, token);
  } catch {
    /* private mode / quota: keep the in-memory flow working */
  }
}

export function clearToken(): void {
  try {
    localStorage.removeItem(TOKEN_STORAGE_KEY);
  } catch {
    /* ignore */
  }
}

let unauthorizedHandler: (() => void) | null = null;

/** Called when the API answers 401, i.e. the token expired or the server restarted. */
export function setUnauthorizedHandler(fn: (() => void) | null): void {
  unauthorizedHandler = fn;
}

// --- WebSocket singleton for server-pushed events ---

type EventHandler = (data: any) => void;
const eventHandlers: Map<string, Set<EventHandler>> = new Map();
let ws: WebSocket | null = null;
let reconnectDelay = 1000;
const MAX_RECONNECT_DELAY = 30_000;
const STABLE_CONNECTION_MS = 5_000;
let openedAt = 0;
let reconnectTimer: ReturnType<typeof setTimeout> | null = null;

function ensureWebSocket(): void {
  if (typeof window === 'undefined') return;
  if (ws && (ws.readyState === WebSocket.OPEN || ws.readyState === WebSocket.CONNECTING)) {
    return;
  }
  const proto = window.location.protocol === 'https:' ? 'wss:' : 'ws:';
  const token = getToken();
  // Browsers cannot set headers on the WebSocket handshake, so the token rides
  // in the query string; the server accepts it there for /ws only.
  const url = `${proto}//${window.location.host}/ws${token ? `?token=${encodeURIComponent(token)}` : ''}`;
  try {
    ws = new WebSocket(url);
  } catch (e) {
    console.error('WebSocket constructor failed:', e);
    scheduleReconnect();
    return;
  }
  if (reconnectTimer) {
    clearTimeout(reconnectTimer);
    reconnectTimer = null;
  }
  ws.onopen = () => {
    openedAt = Date.now();
  };
  ws.onmessage = (ev) => {
    let payload: { event?: string; data?: any };
    try {
      payload = JSON.parse(ev.data);
    } catch {
      return;
    }
    if (!payload.event) return;
    const handlers = eventHandlers.get(payload.event);
    if (!handlers) return;
    for (const h of handlers) {
      try { h(payload.data); } catch (e) { console.error('event handler error:', e); }
    }
  };
  ws.onclose = () => {
    ws = null;
    // Only treat a connection that stayed up as healthy; otherwise an
    // accept-then-drop server would reset the backoff on every attempt.
    if (openedAt > 0 && Date.now() - openedAt >= STABLE_CONNECTION_MS) {
      reconnectDelay = 1000;
    }
    openedAt = 0;
    scheduleReconnect();
  };
  ws.onerror = (ev) => {
    console.warn('websocket error', ev);
    // onclose will follow; it handles reconnect
  };
}

function scheduleReconnect(): void {
  if (reconnectTimer) return;
  if (eventHandlers.size === 0) return;
  // Jitter (+-50%) keeps many tabs from reconnecting in lockstep after a restart.
  const delay = Math.min(reconnectDelay * (0.5 + Math.random()), MAX_RECONNECT_DELAY);
  reconnectDelay = Math.min(reconnectDelay * 2, MAX_RECONNECT_DELAY);
  reconnectTimer = setTimeout(() => {
    reconnectTimer = null;
    ensureWebSocket();
  }, delay);
}

const REQUEST_TIMEOUT_MS = 15_000;

export function onEvent(name: string, handler: EventHandler): () => void {
  let set = eventHandlers.get(name);
  if (!set) {
    set = new Set();
    eventHandlers.set(name, set);
  }
  set.add(handler);
  ensureWebSocket();
  return () => {
    const s = eventHandlers.get(name);
    if (!s) return;
    s.delete(handler);
    if (s.size === 0) eventHandlers.delete(name);
  };
}

async function callBinding(service: string, method: string, ...args: any[]): Promise<any> {
  if (isDesktop) {
    try {
      const mod = await import(`../bindings/rproxy/${service}.js`);
      return mod[method](...args);
    } catch {
      // Fallback to HTTP if bindings not available
      isDesktop = false;
    }
  }

  const url = `/api/${service}/${method}`;
  const controller = new AbortController();
  const timer = setTimeout(() => controller.abort(), REQUEST_TIMEOUT_MS);
  const headers: Record<string, string> = { 'Content-Type': 'application/json' };
  const token = getToken();
  if (token) headers.Authorization = `Bearer ${token}`;
  try {
    const resp = await fetch(url, {
      method: 'POST',
      headers,
      body: JSON.stringify(args),
      signal: controller.signal,
    });
    const text = await resp.text();
    if (resp.status === 401 && service !== 'SystemService') {
      clearToken();
      unauthorizedHandler?.();
      throw new Error(`${service}.${method}: 未登录或登录已过期`);
    }
    if (!resp.ok) {
      throw new Error(`${service}.${method} failed: HTTP ${resp.status} ${text.slice(0, 200)}`);
    }
    let data: { result?: any; error?: string };
    try {
      data = JSON.parse(text);
    } catch {
      throw new Error(`${service}.${method}: invalid JSON response`);
    }
    if (data.error) throw new Error(data.error);
    return data.result;
  } catch (e) {
    if (e instanceof DOMException && e.name === 'AbortError') {
      throw new Error(`${service}.${method} timed out after ${REQUEST_TIMEOUT_MS}ms`);
    }
    throw e;
  } finally {
    clearTimeout(timer);
  }
}

export const api = {
  rules: {
    list: (): Promise<RuleDTO[]> => callBinding('RuleService', 'ListRules'),
    add: (name: string, localAddr: string, remoteAddr: string, upstream: string, protocol: string, proxy: string, rewrite: RewriteOptions) =>
      callBinding('RuleService', 'AddRule', name, localAddr, remoteAddr, upstream, protocol, proxy,
        rewrite.rewrite_referer, rewrite.rewrite_origin, rewrite.rewrite_location,
        rewrite.rewrite_cookie, rewrite.forward_ws_headers),
    remove: (name: string) => callBinding('RuleService', 'RemoveRule', name),
    pause: (name: string) => callBinding('RuleService', 'PauseRule', name),
    resume: (name: string) => callBinding('RuleService', 'ResumeRule', name),
    update: (originalName: string, name: string, localAddr: string, remoteAddr: string, upstream: string, protocol: string, proxy: string, rewrite: RewriteOptions) =>
      callBinding('RuleService', 'UpdateRule', originalName, name, localAddr, remoteAddr, upstream, protocol, proxy,
        rewrite.rewrite_referer, rewrite.rewrite_origin, rewrite.rewrite_location,
        rewrite.rewrite_cookie, rewrite.forward_ws_headers),
  },
  stats: {
    get: (): Promise<StatsSnapshot> => callBinding('StatsService', 'GetStats'),
  },
  logs: {
    get: (): Promise<LogEntry[]> => callBinding('LogService', 'GetLogs'),
  },
  auth: {
    status: (): Promise<AuthStatusDTO> => callBinding('SystemService', 'AuthStatus'),
    login: (username: string, password: string): Promise<LoginResult> =>
      callBinding('SystemService', 'Login', username, password),
  },
  system: {
    status: () => callBinding('SystemService', 'GetStatus'),
    shutdown: () => callBinding('SystemService', 'Shutdown'),
    exportConfig: (): Promise<string> => callBinding('SystemService', 'ExportConfig'),
    importConfig: (toml: string) => callBinding('SystemService', 'ImportConfig', toml),
    getProxyConfig: (): Promise<ProxyConfigDTO> => callBinding('SystemService', 'GetProxyConfig'),
    setProxyConfig: (type_: string, address: string, username: string, password: string) =>
      callBinding('SystemService', 'SetProxyConfig', type_, address, username, password),
  },
};
