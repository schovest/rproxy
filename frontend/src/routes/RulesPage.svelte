<script lang="ts">
  import { rulesStore } from '$lib/stores/rules';
  import type { RuleDTO } from '$lib/api';
  import RuleModal from '../components/RuleModal.svelte';

  let searchQuery = $state('');
  let protocolFilter = $state('');
  let showModal = $state(false);
  let editingRule = $state<RuleDTO | undefined>(undefined);

  $effect(() => {
    rulesStore.fetch();
  });

  let filteredRules = $derived(
    ($rulesStore || [])
      .filter((r: any) => {
        if (searchQuery && !r.name.toLowerCase().includes(searchQuery.toLowerCase())) return false;
        if (protocolFilter && r.protocol !== protocolFilter) return false;
        return true;
      })
  );

  function formatBytes(bytes: number): string {
    if (bytes < 1024) return bytes + ' B';
    if (bytes < 1048576) return (bytes / 1024).toFixed(1) + ' KB';
    return (bytes / 1048576).toFixed(1) + ' MB';
  }
</script>

<div class="rules-page">
  <div class="page-header">
    <h2>规则管理</h2>
    <div class="header-actions">
      <input
        class="search-input"
        type="text"
        placeholder="搜索规则..."
        bind:value={searchQuery}
      />
      <select class="filter-select" bind:value={protocolFilter}>
        <option value="">全部协议</option>
        <option value="tcp">TCP</option>
        <option value="udp">UDP</option>
        <option value="http">HTTP</option>
        <option value="ws">WebSocket</option>
      </select>
      <button class="btn btn-primary" onclick={() => showModal = true}>+ 添加规则</button>
    </div>
  </div>

  <table class="rules-table">
    <thead>
      <tr>
        <th>名称</th>
        <th>协议</th>
        <th>本地地址</th>
        <th>远程地址</th>
        <th>连接</th>
        <th>流量</th>
	        <th>代理</th>
        <th>状态</th>
        <th>操作</th>
      </tr>
    </thead>
    <tbody>
      {#each filteredRules as rule (rule.name)}
        <tr>
          <td class="rule-name">{rule.name}</td>
          <td><span class="protocol-tag" data-proto={rule.protocol}>{rule.protocol.toUpperCase()}</span></td>
          <td class="mono">{rule.local_addr}</td>
          <td class="mono">{rule.remote_addr || rule.upstream}</td>
          <td>{rule.conn_count}</td>
          <td>{formatBytes(rule.bytes_in + rule.bytes_out)}</td>
          <td>{rule.proxy === "direct" ? "直连" : rule.proxy || "—"}</td>
          <td>
            {#if rule.active}
              <span class="status-badge status-active">● 运行中</span>
            {:else}
              <span class="status-badge status-paused">● 已暂停</span>
            {/if}
          </td>
          <td class="actions">
            <button class="btn btn-sm" onclick={() => editingRule = rule}>编辑</button>
            {#if rule.active}
              <button class="btn btn-sm" onclick={() => rulesStore.pause(rule.name)}>暂停</button>
            {:else}
              <button class="btn btn-sm btn-success" onclick={() => rulesStore.resume(rule.name)}>启动</button>
            {/if}
            <button class="btn btn-sm btn-danger" onclick={() => { if(confirm(`删除规则 "${rule.name}"？`)) rulesStore.remove(rule.name); }}>删除</button>
          </td>
        </tr>
      {/each}
    </tbody>
  </table>

  {#if showModal}
    <RuleModal onclose={() => showModal = false} />
  {/if}
  {#if editingRule}
    <RuleModal onclose={() => editingRule = undefined} editRule={editingRule} />
  {/if}
</div>

<style>
  .rules-page { max-width: 1100px; }
  .page-header { display: flex; justify-content: space-between; align-items: center; margin-bottom: 20px; flex-wrap: wrap; gap: 12px; }
  .page-header h2 { margin: 0; color: var(--text); }
  .header-actions { display: flex; gap: 8px; align-items: center; }
  .search-input, .filter-select { padding: 6px 12px; border-radius: 6px; border: 1px solid var(--border); background: var(--card-bg); color: var(--text); }
  .search-input:focus, .filter-select:focus { outline: none; border-color: var(--accent); }
  .rules-table { width: 100%; border-collapse: collapse; }
  .rules-table th { text-align: left; padding: 10px 12px; border-bottom: 2px solid var(--border); color: var(--text-muted); font-size: 0.8rem; text-transform: uppercase; }
  .rules-table td { padding: 10px 12px; border-bottom: 1px solid var(--border); }
  .mono { font-family: 'SF Mono', 'Fira Code', monospace; font-size: 0.85rem; }
  .protocol-tag { padding: 2px 8px; border-radius: 4px; font-size: 0.75rem; font-weight: 600; }
  .protocol-tag[data-proto="tcp"], .protocol-tag[data-proto="udp"] { background: rgba(99,102,241,0.15); color: #818cf8; }
  .protocol-tag[data-proto="http"], .protocol-tag[data-proto="ws"] { background: rgba(74,222,128,0.15); color: #4ade80; }
  .status-badge { font-size: 0.8rem; }
  .status-active { color: var(--success); }
  .status-paused { color: var(--warning); }
  .btn { padding: 6px 14px; border-radius: 6px; border: 1px solid var(--border); background: var(--card-bg); color: var(--text); cursor: pointer; font-size: 0.85rem; }
  .btn:hover { background: var(--hover-bg); }
  .btn-primary { background: var(--accent); color: white; border-color: var(--accent); }
  .btn-primary:hover { opacity: 0.9; }
  .btn-sm { padding: 3px 10px; font-size: 0.78rem; }
  .btn-success { color: var(--success); border-color: var(--success); }
  .btn-danger { color: var(--error); border-color: var(--error); }
  .actions { display: flex; gap: 6px; }
</style>
