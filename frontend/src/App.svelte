<script lang="ts">
  import './app.css';
  import Sidebar from './components/Sidebar.svelte';
  import ThemeToggle from './components/ThemeToggle.svelte';
  import RulesPage from './routes/RulesPage.svelte';
  import MonitorPage from './routes/MonitorPage.svelte';
  import LogsPage from './routes/LogsPage.svelte';
  import SettingsPage from './routes/SettingsPage.svelte';
  import LoginPage from './routes/LoginPage.svelte';
  import { onMount } from 'svelte';

  import { setTheme, getTheme } from '$lib/theme';
  import { authStore, installUnauthorizedHandler, logout, refreshAuthStatus } from '$lib/stores/auth';

  let activePage = $state('rules');

  setTheme(getTheme());

  onMount(() => {
    installUnauthorizedHandler();
    refreshAuthStatus();
  });

  const pages: Record<string, any> = {
    rules: RulesPage,
    monitor: MonitorPage,
    logs: LogsPage,
    settings: SettingsPage,
  };
</script>

{#if $authStore.required && !$authStore.authenticated}
  <LoginPage />
{:else}
<div class="app-layout">
  <Sidebar {activePage} onchange={(p) => activePage = p}>
    {#snippet footer()}
      {#if $authStore.required && $authStore.authenticated}
        <button class="logout" onclick={logout} title="退出登录">退出</button>
      {/if}
      <ThemeToggle />
    {/snippet}
  </Sidebar>
  <main class="main-content">
    {#if pages[activePage]}
      {@const Page = pages[activePage]}
      <Page />
    {/if}
  </main>
</div>
{/if}

<style>
  :global(:root) {
    --bg: #0f172a; --sidebar-bg: #1e293b; --card-bg: #1e293b;
    --text: #e2e8f0; --text-muted: #94a3b8; --border: #334155;
    --accent: #6366f1; --hover-bg: #334155; --active-bg: rgba(99,102,241,0.15);
    --success: #4ade80; --warning: #facc15; --error: #f87171;
  }
  :global([data-theme="light"]) {
    --bg: #f8fafc; --sidebar-bg: #ffffff; --card-bg: #f1f5f9;
    --text: #1e293b; --text-muted: #64748b; --border: #e2e8f0;
    --accent: #6366f1; --hover-bg: #f1f5f9; --active-bg: rgba(99,102,241,0.1);
    --success: #16a34a; --warning: #ca8a04; --error: #dc2626;
  }
  .app-layout { display: flex; min-height: 100vh; background: var(--bg); color: var(--text); }
  .main-content { flex: 1; padding: 24px; overflow-y: auto; }
  .logout {
    margin-right: 8px;
    padding: 4px 10px;
    font-size: 12px;
    color: var(--text-muted);
    background: transparent;
    border: 1px solid var(--border);
    border-radius: 6px;
    cursor: pointer;
  }
  .logout:hover { color: var(--text); background: var(--hover-bg); }
</style>
