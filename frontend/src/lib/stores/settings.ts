import { writable } from 'svelte/store';
import { type Theme, getTheme, setTheme as applyTheme } from '$lib/theme';

function createSettingsStore() {
  const { subscribe, update } = writable({
    theme: getTheme() as Theme,
    refreshInterval: 2,
  });

  function setTheme(theme: Theme) {
    applyTheme(theme);
    update(s => ({ ...s, theme }));
  }

  function setRefreshInterval(ms: number) {
    update(s => ({ ...s, refreshInterval: ms }));
  }

  return { subscribe, update, setTheme, setRefreshInterval };
}

export const settingsStore = createSettingsStore();
