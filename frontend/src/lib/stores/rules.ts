import { writable } from 'svelte/store';
import { api, onEvent, type RewriteOptions, type RuleDTO } from '$lib/api';

function createRulesStore() {
  const { subscribe, set, update } = writable<RuleDTO[]>([]);

  async function fetch() {
    try {
      const rules = await api.rules.list();
      set(rules || []);
    } catch (e) {
      console.error('Failed to fetch rules:', e);
    }
  }

  async function add(name: string, localAddr: string, remoteAddr: string, upstream: string, protocol: string, proxy: string, rewrite: RewriteOptions) {
    await api.rules.add(name, localAddr, remoteAddr, upstream, protocol, proxy, rewrite);
    await fetch();
  }

  async function remove(name: string) {
    await api.rules.remove(name);
    await fetch();
  }

  async function pause(name: string) {
    await api.rules.pause(name);
    await fetch();
  }

  async function resume(name: string) {
    await api.rules.resume(name);
    await fetch();
  }

  async function edit(originalName: string, name: string, localAddr: string, remoteAddr: string, upstream: string, protocol: string, proxy: string, rewrite: RewriteOptions) {
    await api.rules.update(originalName, name, localAddr, remoteAddr, upstream, protocol, proxy, rewrite);
    await fetch();
  }

  onEvent('rules:changed', () => fetch());

  return { subscribe, set, update, fetch, add, edit, remove, pause, resume };
}

export const rulesStore = createRulesStore();
