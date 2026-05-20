// frontend/src/lib/api.ts

export interface RuleDTO {
  name: string;
  local_addr: string;
  remote_addr?: string;
  upstream?: string;
  protocol: string;
  active: boolean;
  conn_count: number;
  bytes_in: number;
  bytes_out: number;
  conn_total: number;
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

export function onEvent(name: string, handler: (data: any) => void): () => void {
  if (isDesktop) {
    try {
      // Wails runtime events — will be available after wails3 generate bindings
      // For now, return a no-op cleanup function
      return () => {};
    } catch {
      return () => {};
    }
  }
  // WebSocket listener will be set up separately in web mode
  return () => {};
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

  const resp = await fetch(`/api/${service}/${method}`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(args),
  });
  const data = await resp.json();
  if (data.error) throw new Error(data.error);
  return data.result;
}

export const api = {
  rules: {
    list: (): Promise<RuleDTO[]> => callBinding('RuleService', 'ListRules'),
    add: (name: string, localAddr: string, remoteAddr: string, upstream: string, protocol: string) =>
      callBinding('RuleService', 'AddRule', name, localAddr, remoteAddr, upstream, protocol),
    remove: (name: string) => callBinding('RuleService', 'RemoveRule', name),
    pause: (name: string) => callBinding('RuleService', 'PauseRule', name),
    resume: (name: string) => callBinding('RuleService', 'ResumeRule', name),
  },
  stats: {
    get: (): Promise<StatsSnapshot> => callBinding('StatsService', 'GetStats'),
  },
  logs: {
    get: (): Promise<LogEntry[]> => callBinding('LogService', 'GetLogs'),
  },
  system: {
    status: () => callBinding('SystemService', 'GetStatus'),
    shutdown: () => callBinding('SystemService', 'Shutdown'),
    exportConfig: (): Promise<string> => callBinding('SystemService', 'ExportConfig'),
    importConfig: (toml: string) => callBinding('SystemService', 'ImportConfig', toml),
  },
};
