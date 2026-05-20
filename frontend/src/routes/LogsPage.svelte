<script lang="ts">
  import { logsStore } from '$lib/stores/logs';
  import LogEntry from '../components/LogEntry.svelte';

  let levelFilter = $state<number | ''>('');
  let ruleFilter = $state('');
  let searchQuery = $state('');
  let autoScroll = $state(true);
  let logContainer: HTMLDivElement | undefined = $state();

  $effect(() => {
    logsStore.fetch();
  });

  // Auto-scroll on new logs
  $effect(() => {
    const logs = $logsStore;
    if (autoScroll && logContainer) {
      requestAnimationFrame(() => {
        logContainer!.scrollTop = logContainer!.scrollHeight;
      });
    }
  });

  function handleScroll() {
    if (!logContainer) return;
    const atBottom = logContainer.scrollHeight - logContainer.scrollTop - logContainer.clientHeight < 50;
    autoScroll = atBottom;
  }

  let filtered = $derived(
    ($logsStore || []).filter((entry: any) => {
      if (levelFilter !== '' && entry.level !== levelFilter) return false;
      if (ruleFilter && !entry.rule.toLowerCase().includes(ruleFilter.toLowerCase())) return false;
      if (searchQuery && !entry.message.toLowerCase().includes(searchQuery.toLowerCase())) return false;
      return true;
    })
  );

  // Count error-level logs for badge
  let errorCount = $derived(($logsStore || []).filter((e: any) => e.level === 3).length);
</script>

<div class="logs-page">
  <div class="page-header">
    <h2>日志告警</h2>
    <div class="header-actions">
      <select class="filter-select" bind:value={levelFilter}>
        <option value="">全部级别</option>
        <option value={0}>DEBUG</option>
        <option value={1}>INFO</option>
        <option value={2}>WARN</option>
        <option value={3}>ERROR</option>
      </select>
      <input class="search-input" type="text" placeholder="过滤规则名..." bind:value={ruleFilter} />
      <input class="search-input" type="text" placeholder="搜索日志..." bind:value={searchQuery} />
    </div>
  </div>

  <div class="log-container" bind:this={logContainer} onscroll={handleScroll}>
    {#each filtered as entry (entry.timestamp + entry.message)}
      <LogEntry {entry} />
    {/each}
    {#if filtered.length === 0}
      <div class="empty">暂无日志</div>
    {/if}
  </div>
</div>

<style>
  .logs-page { display: flex; flex-direction: column; height: calc(100vh - 48px); }
  .page-header { display: flex; justify-content: space-between; align-items: center; margin-bottom: 12px; flex-wrap: wrap; gap: 8px; }
  .page-header h2 { margin: 0; color: var(--text); }
  .header-actions { display: flex; gap: 8px; align-items: center; }
  .search-input, .filter-select { padding: 6px 12px; border-radius: 6px; border: 1px solid var(--border); background: var(--card-bg); color: var(--text); font-size: 0.85rem; }
  .search-input:focus, .filter-select:focus { outline: none; border-color: var(--accent); }
  .log-container { flex: 1; overflow-y: auto; border: 1px solid var(--border); border-radius: 8px; background: var(--bg); }
  .empty { text-align: center; padding: 40px; color: var(--text-muted); }
</style>
