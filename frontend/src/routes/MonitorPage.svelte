<script lang="ts">
  import { statsStore } from '$lib/stores/stats';
  import StatsCard from '../components/StatsCard.svelte';

  $effect(() => {
    statsStore.fetch();
  });

  function formatBytes(bytes: number): string {
    if (bytes < 1024) return bytes + ' B';
    if (bytes < 1048576) return (bytes / 1024).toFixed(1) + ' KB';
    return (bytes / 1048576).toFixed(1) + ' MB';
  }
</script>

<div class="monitor-page">
  <h2>连接监控</h2>

  <div class="stats-grid">
    <StatsCard title="活跃连接" value={String($statsStore.total_conns)} icon="🔗" color="var(--accent)" />
    <StatsCard title="入站流量" value={formatBytes($statsStore.bytes_in)} icon="📥" color="var(--success)" />
    <StatsCard title="出站流量" value={formatBytes($statsStore.bytes_out)} icon="📤" color="#818cf8" />
  </div>

  <div class="section" style="margin-top: 24px;">
    <h3>规则统计</h3>
    <table class="stats-table">
      <thead>
        <tr>
          <th>规则名称</th>
          <th>活跃连接</th>
          <th>入站流量</th>
          <th>出站流量</th>
          <th>总连接数</th>
        </tr>
      </thead>
      <tbody>
        {#each $statsStore.rules as rule (rule.name)}
          <tr>
            <td>{rule.name}</td>
            <td>{rule.conn_count}</td>
            <td>{formatBytes(rule.bytes_in)}</td>
            <td>{formatBytes(rule.bytes_out)}</td>
            <td>{rule.conn_total}</td>
          </tr>
        {/each}
      </tbody>
    </table>
  </div>
</div>

<style>
  .monitor-page { max-width: 1100px; }
  .monitor-page h2 { color: var(--text); margin-bottom: 20px; }
  .stats-grid { display: grid; grid-template-columns: repeat(3, 1fr); gap: 16px; }
  .section h3 { color: var(--text); margin-bottom: 12px; font-size: 1rem; }
  .stats-table { width: 100%; border-collapse: collapse; }
  .stats-table th { text-align: left; padding: 10px 12px; border-bottom: 2px solid var(--border); color: var(--text-muted); font-size: 0.8rem; text-transform: uppercase; }
  .stats-table td { padding: 10px 12px; border-bottom: 1px solid var(--border); }
</style>
