<script lang="ts">
  import { settingsStore } from '$lib/stores/settings';
  import { api } from '$lib/api';
  import { setTheme, type Theme } from '$lib/theme';

  let uptime = $state('加载中...');
  let ruleCount = $state(0);
  let version = $state('');
  let configText = $state('');
  let configLoading = $state(false);
  let proxyType = $state('');
  let proxyAddress = $state('');
  let proxyUsername = $state('');
  let proxyPassword = $state('');
  let proxyLoading = $state(false);
  let proxyError = $state('');
  let proxySuccess = $state('');
  let configError = $state('');
  let configSuccess = $state('');

  async function loadStatus() {
    try {
      const status = await api.system.status();
      uptime = status.uptime || '';
      ruleCount = status.ruleCount || 0;
      version = status.version || '';
    } catch (e) {
      console.error('Failed to load status:', e);
    }
  }

  async function loadConfig() {
    configLoading = true;
    configError = '';
    try {
      configText = await api.system.exportConfig();
    } catch (e: any) {
      configError = e?.message || String(e);
    } finally {
      configLoading = false;
    }
  }

  async function importConfig() {
    configError = '';
    configSuccess = '';
    try {
      await api.system.importConfig(configText);
      configSuccess = '配置导入成功';
    } catch (e: any) {
      configError = e?.message || String(e);
    }
  }

  async function loadProxyConfig() {
    proxyLoading = true;
    proxyError = '';
    try {
      const cfg = await api.system.getProxyConfig();
      proxyType = cfg.type || '';
      proxyAddress = cfg.address || '';
      proxyUsername = cfg.username || '';
      proxyPassword = cfg.password || '';
    } catch (e: any) {
      proxyError = e?.message || String(e);
    } finally {
      proxyLoading = false;
    }
  }

  async function saveProxyConfig() {
    proxyError = '';
    proxySuccess = '';
    try {
      await api.system.setProxyConfig(proxyType, proxyAddress, proxyUsername, proxyPassword);
      proxySuccess = '代理配置已保存';
    } catch (e: any) {
      proxyError = e?.message || String(e);
    }
  }

  function handleThemeChange(theme: Theme) {
    settingsStore.setTheme(theme);
  }

  $effect(() => {
    loadStatus();
    loadConfig();
    loadProxyConfig();
  });
</script>

<div class="settings-page">
  <h2>系统设置</h2>

  <div class="section">
    <h3>守护进程</h3>
    <div class="info-grid">
      <div class="info-item"><span class="info-label">版本</span><span class="info-value">{version}</span></div>
      <div class="info-item"><span class="info-label">运行时长</span><span class="info-value">{uptime}</span></div>
      <div class="info-item"><span class="info-label">规则数</span><span class="info-value">{ruleCount}</span></div>
    </div>
    <div class="button-group">
      <button class="btn btn-danger" onclick={() => api.system.shutdown()}>停止守护进程</button>
    </div>
  </div>

  <div class="section">
    <h3>配置管理</h3>
    {#if configError}
      <div class="error-msg">{configError}</div>
    {/if}
    {#if configSuccess}
      <div class="success-msg">{configSuccess}</div>
    {/if}
    <textarea class="config-textarea" bind:value={configText} rows="12" readonly={configLoading}></textarea>
    <div class="button-group">
      <button class="btn" onclick={loadConfig} disabled={configLoading}>刷新配置</button>
      <button class="btn btn-primary" onclick={importConfig} disabled={configLoading}>导入配置</button>
    </div>
  </div>


  <div class="section">
    <h3>全局代理</h3>
    {#if proxyError}
      <div class="error-msg">{proxyError}</div>
    {/if}
    {#if proxySuccess}
      <div class="success-msg">{proxySuccess}</div>
    {/if}
    <div class="form-group">
      <label for="proxy-type">类型</label>
      <select id="proxy-type" bind:value={proxyType}>
        <option value="">关闭</option>
        <option value="socks5">SOCKS5</option>
        <option value="http">HTTP CONNECT</option>
      </select>
    </div>
    <div class="form-group">
      <label for="proxy-address">地址</label>
      <input id="proxy-address" type="text" bind:value={proxyAddress} placeholder="127.0.0.1:1080" />
    </div>
    <div class="form-group">
      <label for="proxy-username">用户名</label>
      <input id="proxy-username" type="text" bind:value={proxyUsername} placeholder="可选" />
    </div>
    <div class="form-group">
      <label for="proxy-password">密码</label>
      <input id="proxy-password" type="password" bind:value={proxyPassword} placeholder="可选" />
    </div>
    <div class="button-group">
      <button class="btn btn-primary" onclick={saveProxyConfig} disabled={proxyLoading}>保存代理配置</button>
    </div>
  </div>

  <div class="section">
    <h3>界面设置</h3>

    <div class="setting-row">
      <span>主题</span>
      <div class="theme-buttons">
        <button class="btn" class:active={$settingsStore.theme === 'dark'} onclick={() => handleThemeChange('dark')}>深色</button>
        <button class="btn" class:active={$settingsStore.theme === 'light'} onclick={() => handleThemeChange('light')}>浅色</button>
      </div>
    </div>
  </div>

  <div class="section">
    <h3>关于</h3>
    <p class="about-text">rproxy v{version}</p>
    <p class="about-text">轻量级反向代理工具，支持 TCP/UDP/HTTP/WebSocket 转发</p>
  </div>
</div>

<style>
  .settings-page { max-width: 800px; }
  .settings-page h2 { color: var(--text); margin-bottom: 20px; }
  .section { background: var(--card-bg); border: 1px solid var(--border); border-radius: 8px; padding: 16px; margin-bottom: 16px; }
  .section h3 { color: var(--text); margin: 0 0 12px 0; font-size: 1rem; }
  .info-grid { display: grid; grid-template-columns: repeat(3, 1fr); gap: 12px; margin-bottom: 12px; }
  .info-item { display: flex; flex-direction: column; gap: 4px; }
  .info-label { font-size: 0.75rem; color: var(--text-muted); text-transform: uppercase; }
  .info-value { font-size: 1.1rem; font-weight: 600; color: var(--text); }
  .button-group { display: flex; gap: 8px; }
  .btn { padding: 8px 16px; border-radius: 6px; border: 1px solid var(--border); background: var(--card-bg); color: var(--text); cursor: pointer; font-size: 0.85rem; }
  .btn:hover { background: var(--hover-bg); }
  .btn:disabled { opacity: 0.5; }
  .btn-primary { background: var(--accent); color: white; border-color: var(--accent); }
  .btn-danger { color: var(--error); border-color: var(--error); }
  .config-textarea { width: 100%; padding: 12px; border-radius: 6px; border: 1px solid var(--border); background: var(--bg); color: var(--text); font-family: 'SF Mono', monospace; font-size: 0.85rem; resize: vertical; margin-bottom: 8px; }
  .config-textarea:focus { outline: none; border-color: var(--accent); }
  .setting-row { display: flex; justify-content: space-between; align-items: center; }
  .theme-buttons { display: flex; gap: 8px; }
  .theme-buttons .btn.active { background: var(--accent); color: white; border-color: var(--accent); }
  .error-msg { background: rgba(239,68,68,0.1); color: var(--error); padding: 8px 12px; border-radius: 6px; margin-bottom: 8px; font-size: 0.85rem; }
  .success-msg { background: rgba(74,222,128,0.1); color: var(--success); padding: 8px 12px; border-radius: 6px; margin-bottom: 8px; font-size: 0.85rem; }
  .form-group { margin-bottom: 12px; }
  .form-group label { display: block; margin-bottom: 4px; font-size: 0.85rem; color: var(--text-muted); }
  .form-group input, .form-group select { width: 100%; padding: 8px 12px; border-radius: 6px; border: 1px solid var(--border); background: var(--bg); color: var(--text); font-size: 0.9rem; }
  .form-group input:focus, .form-group select:focus { outline: none; border-color: var(--accent); }
  .about-text { color: var(--text-muted); font-size: 0.9rem; margin: 4px 0; }
</style>
