<script lang="ts">
  type NavItem = { id: string; icon: string; label: string };

  const navItems: NavItem[] = [
    { id: 'rules', icon: '⚡', label: '规则管理' },
    { id: 'monitor', icon: '📊', label: '连接监控' },
    { id: 'logs', icon: '📝', label: '日志告警' },
    { id: 'settings', icon: '⚙️', label: '系统设置' },
  ];

  let { activePage = 'rules', errorCount = 0, onchange, footer } = $props<{
    activePage?: string;
    errorCount?: number;
    onchange?: (page: string) => void;
    footer?: () => import('svelte').Snippet;
  }>();

  function selectPage(id: string) {
    activePage = id;
    onchange?.(id);
  }
</script>

<nav class="sidebar">
  <div class="sidebar-header">
    <h1 class="sidebar-title">rproxy</h1>
  </div>
  <ul class="sidebar-nav">
    {#each navItems as item}
      <li>
        <button
          class="sidebar-item"
          class:active={activePage === item.id}
          onclick={() => selectPage(item.id)}
        >
          <span class="sidebar-icon">{item.icon}</span>
          <span class="sidebar-label">{item.label}</span>
          {#if item.id === 'logs' && errorCount > 0}
            <span class="badge">{errorCount}</span>
          {/if}
        </button>
      </li>
    {/each}
  </ul>
  <div class="sidebar-footer">
    {#if footer}{@render footer()}{/if}
  </div>
</nav>

<style>
  .sidebar {
    width: 220px;
    min-height: 100vh;
    display: flex;
    flex-direction: column;
    border-right: 1px solid var(--border);
    background: var(--sidebar-bg);
    flex-shrink: 0;
  }
  .sidebar-header { padding: 20px 16px; }
  .sidebar-title { font-size: 1.25rem; font-weight: 700; color: var(--text); margin: 0; }
  .sidebar-nav { list-style: none; padding: 0; margin: 0; flex: 1; }
  .sidebar-item {
    display: flex; align-items: center; gap: 10px;
    width: 100%; padding: 10px 16px;
    border: none; background: none; cursor: pointer;
    color: var(--text-muted); font-size: 0.9rem; text-align: left;
    transition: all 0.15s;
  }
  .sidebar-item:hover { background: var(--hover-bg); color: var(--text); }
  .sidebar-item.active { background: var(--active-bg); color: var(--accent); font-weight: 600; }
  .sidebar-icon { font-size: 1.1rem; }
  .sidebar-label { flex: 1; }
  .badge {
    background: #ef4444; color: white; font-size: 0.7rem;
    padding: 1px 6px; border-radius: 10px; min-width: 18px; text-align: center;
  }
  .sidebar-footer { padding: 12px 16px; border-top: 1px solid var(--border); }
</style>
