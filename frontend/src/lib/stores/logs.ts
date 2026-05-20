import { writable } from 'svelte/store';
import { api, onEvent, type LogEntry } from '$lib/api';

function createLogsStore() {
  const { subscribe, update } = writable<LogEntry[]>([]);

  async function fetch() {
    try {
      const logs = await api.logs.get();
      update(() => logs || []);
    } catch (e) {
      console.error('Failed to fetch logs:', e);
    }
  }

  onEvent('log:entry', (entry: LogEntry) => {
    update(logs => {
      const next = [...logs, entry];
      return next.length > 500 ? next.slice(-500) : next;
    });
  });

  return { subscribe, update, fetch };
}

export const logsStore = createLogsStore();
