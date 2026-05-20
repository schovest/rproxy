<script lang="ts">
  import type { LogEntry } from '$lib/api';

  let { entry } = $props<{ entry: LogEntry }>();

  const levelNames = ['DEBUG', 'INFO', 'WARN', 'ERROR'];
  const levelColors: Record<number, string> = {
    0: '#94a3b8', // Debug - gray
    1: '#60a5fa', // Info - blue
    2: '#fbbf24', // Warn - yellow
    3: '#ef4444', // Error - red
  };

  let levelName = $derived(levelNames[entry.level] || 'UNKNOWN');
  let levelColor = $derived(levelColors[entry.level] || '#94a3b8');
  let time = $derived(new Date(entry.timestamp).toLocaleTimeString());
</script>

<div class="log-entry" style="border-left: 3px solid {levelColor};">
  <span class="log-time">{time}</span>
  <span class="log-level" style="color: {levelColor};">{levelName}</span>
  {#if entry.rule}
    <span class="log-rule">[{entry.rule}]</span>
  {/if}
  <span class="log-message">{entry.message}</span>
</div>

<style>
  .log-entry { padding: 4px 8px 4px 12px; border-radius: 2px; font-family: 'SF Mono', 'Fira Code', monospace; font-size: 0.82rem; display: flex; gap: 8px; align-items: baseline; }
  .log-entry:hover { background: var(--hover-bg); }
  .log-time { color: var(--text-muted); flex-shrink: 0; }
  .log-level { font-weight: 600; flex-shrink: 0; min-width: 50px; }
  .log-rule { color: var(--accent); flex-shrink: 0; }
  .log-message { color: var(--text); word-break: break-all; }
</style>
