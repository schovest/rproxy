import { get, writable } from 'svelte/store';
import { api, clearToken, getToken, setToken, setUnauthorizedHandler } from '$lib/api';

export interface AuthState {
  /** true when the server requires a login from this client's address */
  required: boolean;
  authenticated: boolean;
  username: string;
  error: string;
  busy: boolean;
}

const initialState: AuthState = {
  required: false,
  authenticated: true,
  username: '',
  error: '',
  busy: false,
};

export const authStore = writable<AuthState>(initialState);

const isUnauthorized = () => {
  authStore.update((s) => {
    clearToken();
    return { ...s, authenticated: false, error: '登录已过期，请重新登录' };
  });
};

/** Wire the 401 hook from api.ts into the store. Call once at app start. */
export function installUnauthorizedHandler(): void {
  setUnauthorizedHandler(isUnauthorized);
}

/** Ask the server whether this client needs a token and whether ours is valid. */
export async function refreshAuthStatus(): Promise<void> {
  try {
    const status = await api.auth.status();
    const required = Boolean(status?.required);
    authStore.update((s) => ({
      ...s,
      required,
      authenticated: required ? Boolean(status?.authenticated) : true,
      username: status?.username ?? '',
    }));
    if (!required) clearToken();
  } catch {
    // Older server without the auth endpoints: stay in the open-access path.
    authStore.update((s) => ({ ...s, required: false, authenticated: true }));
  }
}

export async function login(username: string, password: string): Promise<boolean> {
  authStore.update((s) => ({ ...s, busy: true, error: '' }));
  try {
    const result = await api.auth.login(username, password);
    if (!result?.token) throw new Error('服务器未返回令牌');
    setToken(result.token);
    authStore.update((s) => ({
      ...s,
      busy: false,
      authenticated: true,
      required: true,
      username: result.username ?? username,
      error: '',
    }));
    return true;
  } catch (e) {
    authStore.update((s) => ({
      ...s,
      busy: false,
      authenticated: false,
      error: e instanceof Error ? e.message : '登录失败',
    }));
    return false;
  }
}

export function logout(): void {
  clearToken();
  authStore.update((s) => ({ ...s, authenticated: false, error: '' }));
}

export { get as getAuthState, getToken };
