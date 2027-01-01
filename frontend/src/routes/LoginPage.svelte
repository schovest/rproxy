<script lang="ts">
  import { authStore, login } from '$lib/stores/auth';

  let username = $state('');
  let password = $state('');

  async function submit(e: SubmitEvent) {
    e.preventDefault();
    await login(username.trim(), password);
    password = '';
  }
</script>

<div class="login-wrapper">
  <form class="login-card" onsubmit={submit}>
    <h1>rproxy</h1>
    <p class="hint">
      当前访问来自非本机地址，需要登录后才能管理规则。
    </p>

    <label>
      用户名
      <input
        type="text"
        autocomplete="username"
        bind:value={username}
        disabled={$authStore.busy}
      />
    </label>
    <label>
      密码
      <input
        type="password"
        autocomplete="current-password"
        bind:value={password}
        disabled={$authStore.busy}
      />
    </label>

    {#if $authStore.error}
      <p class="error" role="alert">{$authStore.error}</p>
    {/if}

    <button type="submit" disabled={$authStore.busy || !username || !password}>
      {$authStore.busy ? '登录中…' : '登录'}
    </button>
  </form>
</div>

<style>
  .login-wrapper {
    display: flex;
    align-items: center;
    justify-content: center;
    min-height: 100vh;
    background: var(--bg);
    color: var(--text);
    padding: 24px;
  }
  .login-card {
    width: 100%;
    max-width: 360px;
    display: flex;
    flex-direction: column;
    gap: 14px;
    padding: 28px;
    background: var(--card-bg);
    border: 1px solid var(--border);
    border-radius: 12px;
  }
  h1 {
    margin: 0;
    font-size: 22px;
    letter-spacing: 0.02em;
  }
  .hint {
    margin: 0 0 6px;
    font-size: 13px;
    color: var(--text-muted);
    line-height: 1.5;
  }
  label {
    display: flex;
    flex-direction: column;
    gap: 6px;
    font-size: 13px;
    color: var(--text-muted);
  }
  input {
    padding: 8px 10px;
    border-radius: 8px;
    border: 1px solid var(--border);
    background: var(--bg);
    color: var(--text);
    font-size: 14px;
  }
  input:focus {
    outline: 2px solid var(--accent);
    outline-offset: 1px;
  }
  button {
    margin-top: 4px;
    padding: 9px 12px;
    border: none;
    border-radius: 8px;
    background: var(--accent);
    color: #fff;
    font-size: 14px;
    cursor: pointer;
  }
  button:disabled {
    opacity: 0.6;
    cursor: not-allowed;
  }
  .error {
    margin: 0;
    font-size: 13px;
    color: var(--error);
  }
</style>
