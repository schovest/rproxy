import { writable } from 'svelte/store';
import { api, onEvent, type StatsSnapshot } from '$lib/api';

function createStatsStore() {
  const { subscribe, set } = writable<StatsSnapshot>({
    rules: [],
    total_conns: 0,
    bytes_in: 0,
    bytes_out: 0,
  });

  async function fetch() {
    try {
      const stats = await api.stats.get();
      set(stats);
    } catch (e) {
      console.error('Failed to fetch stats:', e);
    }
  }

  onEvent('stats:update', (data: StatsSnapshot) => {
    set(data);
  });

  return { subscribe, set, fetch };
}

export const statsStore = createStatsStore();
