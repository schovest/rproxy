<script lang="ts">
  let { title, value, icon, color = 'var(--accent)' } = $props<{
    title: string;
    value: string;
    icon?: string;
    color?: string;
  }>();
</script>

<div class="stats-card" style="border-top: 3px solid {color};">
  {#if icon}
    <span class="stats-icon">{icon}</span>
  {/if}
  <div class="stats-info">
    <div class="stats-value">{value}</div>
    <div class="stats-title">{title}</div>
  </div>
</div>

<style>
  .stats-card {
    background: var(--card-bg);
    border: 1px solid var(--border);
    border-radius: 8px;
    padding: 16px;
    display: flex;
    align-items: center;
    gap: 12px;
  }
  .stats-icon { font-size: 1.5rem; }
  .stats-value { font-size: 1.5rem; font-weight: 700; color: var(--text); }
  .stats-title { font-size: 0.8rem; color: var(--text-muted); text-transform: uppercase; }
</style>
