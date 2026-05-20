<script lang="ts">
  import { getTheme, toggleTheme, type Theme } from '$lib/theme';

  let current = $state<Theme>(getTheme());

  function handleToggle() {
    current = toggleTheme();
  }
</script>

<button class="theme-toggle" onclick={handleToggle} title="切换主题">
  {current === 'dark' ? '☀️' : '🌙'}
</button>

<style>
  .theme-toggle {
    background: none; border: 1px solid var(--border); border-radius: 6px;
    padding: 4px 8px; cursor: pointer; font-size: 1rem;
    color: var(--text);
  }
  .theme-toggle:hover { background: var(--hover-bg); }
</style>
