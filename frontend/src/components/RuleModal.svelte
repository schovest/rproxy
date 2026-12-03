<script lang="ts">
  import { rulesStore } from '$lib/stores/rules';
  import type { RewriteOptions, RuleDTO } from '$lib/api';

  let { onclose, editRule = $bindable(undefined) }: { onclose: () => void; editRule?: RuleDTO } = $props();

  let isEditing = $derived(editRule !== undefined);
  let name = $state(editRule?.name ?? '');
  let protocol = $state(editRule?.protocol ?? 'tcp');
  let localAddr = $state(editRule?.local_addr ?? '');
  let remoteAddr = $state(editRule?.remote_addr ?? '');
  let upstream = $state(editRule?.upstream ?? '');
  let proxyMode = $state(editRule?.proxy === 'direct' ? 'direct' : editRule?.proxy ? 'custom' : 'inherit');
  let proxyUrl = $state(editRule?.proxy && editRule.proxy !== 'direct' ? editRule.proxy : '');
  let rewriteReferer = $state(editRule?.rewrite_referer ?? true);
  let rewriteOrigin = $state(editRule?.rewrite_origin ?? true);
  let rewriteLocation = $state(editRule?.rewrite_location ?? true);
  let rewriteCookie = $state(editRule?.rewrite_cookie ?? true);
  let forwardWSHeaders = $state(editRule?.forward_ws_headers ?? true);
  let error = $state('');
  let submitting = $state(false);

  let isL4 = $derived(protocol === 'tcp' || protocol === 'udp');
  let showTransparent = $derived(protocol === 'http' || protocol === 'ws');

  $effect(() => {
    if (protocol === 'tcp' || protocol === 'udp') {
      upstream = '';
    } else {
      remoteAddr = '';
    }
  });

  function getProxy(): string {
    if (proxyMode === 'direct') return 'direct';
    if (proxyMode === 'custom' && proxyUrl) return proxyUrl;
    return '';
  }

  async function handleSubmit(e: Event) {
    e.preventDefault();
    error = '';
    if (remoteAddr !== '') {
      const lastColon = remoteAddr.lastIndexOf(':');
      const port = lastColon !== -1 ? parseInt(remoteAddr.slice(lastColon + 1), 10) : NaN;
      if (lastColon === -1 || isNaN(port) || port < 0 || port > 65535) {
        error = '远程地址格式错误，需为 host:port（端口 0-65535）';
        return;
      }
    }
    if (proxyMode === 'custom' && !proxyUrl) {
      error = '请输入自定义代理 URL';
      return;
    }
    submitting = true;
    try {
      const proxy = getProxy();
      const rewrite: RewriteOptions = {
        rewrite_referer: rewriteReferer,
        rewrite_origin: rewriteOrigin,
        rewrite_location: rewriteLocation,
        rewrite_cookie: rewriteCookie,
        forward_ws_headers: forwardWSHeaders,
      };
      if (isEditing) {
        await rulesStore.edit(editRule!.name, name, localAddr, remoteAddr, upstream, protocol, proxy, rewrite);
      } else {
        await rulesStore.add(name, localAddr, remoteAddr, upstream, protocol, proxy, rewrite);
      }
      onclose();
    } catch (err: any) {
      error = err?.message || String(err);
    } finally {
      submitting = false;
    }
  }
</script>

{#if true}
  <!-- svelte-ignore a11y_click_events_have_key_events a11y_no_static_element_interactions -->
  <div class="modal-backdrop" onclick={onclose} role="presentation"></div>
  <div class="modal">
    <div class="modal-header">
      <h3>{isEditing ? '编辑规则' : '添加规则'}</h3>
      <button class="modal-close" onclick={onclose}>✕</button>
    </div>
    <form onsubmit={handleSubmit}>
      {#if error}
        <div class="error-msg">{error}</div>
      {/if}
      <div class="form-group">
        <label for="rule-name">名称</label>
        <input id="rule-name" type="text" bind:value={name} placeholder="my-rule" required />
      </div>
      <div class="form-group">
        <label for="rule-protocol">协议</label>
        <select id="rule-protocol" bind:value={protocol}>
          <option value="tcp">TCP</option>
          <option value="udp">UDP</option>
          <option value="http">HTTP</option>
          <option value="ws">WebSocket</option>
        </select>
      </div>
      <div class="form-group">
        <label for="rule-local-addr">本地地址</label>
        <input id="rule-local-addr" type="text" bind:value={localAddr} placeholder="0.0.0.0:8080" required />
      </div>
      {#if isL4}
        <div class="form-group">
          <label for="rule-remote-addr">远程地址</label>
          <input id="rule-remote-addr" type="text" bind:value={remoteAddr} placeholder="192.168.1.100:80" />
        </div>
      {:else}
        <div class="form-group">
          <label for="rule-upstream">上游 URL</label>
          <input id="rule-upstream" type="text" bind:value={upstream} placeholder={protocol === 'http' ? 'https://example.com' : 'wss://example.com/ws'} />
        </div>
      {/if}
      <div class="form-group">
        <label for="rule-proxy-mode">代理</label>
        <select id="rule-proxy-mode" bind:value={proxyMode}>
          <option value="inherit">使用全局设置</option>
          <option value="direct">直连（不走代理）</option>
          <option value="custom">自定义...</option>
        </select>
      </div>
      {#if proxyMode === 'custom'}
        <div class="form-group form-group--proxy-url">
          <label for="rule-proxy-url">代理 URL</label>
          <input id="rule-proxy-url" type="text" bind:value={proxyUrl} placeholder="socks5://127.0.0.1:1080" />
        </div>
      {/if}
      {#if showTransparent}
        <div class="transparent-box">
          <div class="transparent-head">
            <span class="transparent-title">透明反代</span>
            <span class="transparent-hint">默认开启；仅当 header 中的地址与访问代理时的地址一致时才替换。</span>
          </div>
          <div class="checkbox-grid">
            <label class="checkbox-row" class:disabled={protocol === 'ws' && !forwardWSHeaders}>
              <input type="checkbox" bind:checked={rewriteReferer} disabled={protocol === 'ws' && !forwardWSHeaders} />
              Referer 覆写
            </label>
            <label class="checkbox-row" class:disabled={protocol === 'ws' && !forwardWSHeaders}>
              <input type="checkbox" bind:checked={rewriteOrigin} disabled={protocol === 'ws' && !forwardWSHeaders} />
              Origin 覆写
            </label>
            {#if protocol === 'http'}
              <label class="checkbox-row">
                <input type="checkbox" bind:checked={rewriteLocation} />
                响应 Location 覆写
              </label>
            {/if}
            <label class="checkbox-row">
              <input type="checkbox" bind:checked={rewriteCookie} />
              Set-Cookie 域名 / Secure 覆写
            </label>
            {#if protocol === 'ws'}
              <label class="checkbox-row">
                <input type="checkbox" bind:checked={forwardWSHeaders} />
                转发 WS 握手头
              </label>
            {/if}
          </div>
          {#if protocol === 'ws' && !forwardWSHeaders}
            <p class="transparent-hint">未开启握手头转发时，Referer/Origin 开关不会生效。</p>
          {/if}
        </div>
      {/if}
      <div class="form-actions">
        <button type="button" class="btn" onclick={onclose}>取消</button>
        <button type="submit" class="btn btn-primary" disabled={submitting}>
          {submitting ? (isEditing ? '保存中...' : '添加中...') : (isEditing ? '保存' : '添加规则')}
        </button>
      </div>
    </form>
  </div>
{/if}

<style>
  .modal-backdrop { position: fixed; inset: 0; background: rgba(0,0,0,0.5); z-index: 100; }
  .modal { position: fixed; top: 50%; left: 50%; transform: translate(-50%, -50%); background: var(--card-bg); border-radius: 12px; padding: 24px; width: 480px; max-width: 90vw; z-index: 101; border: 1px solid var(--border); }
  .modal-header { display: flex; justify-content: space-between; align-items: center; margin-bottom: 16px; }
  .modal-header h3 { margin: 0; color: var(--text); }
  .modal-close { background: none; border: none; color: var(--text-muted); font-size: 1.2rem; cursor: pointer; }
  .modal-close:hover { color: var(--text); }
  .form-group { margin-bottom: 12px; }
  .form-group label { display: block; margin-bottom: 4px; font-size: 0.85rem; color: var(--text-muted); }
  .form-group input, .form-group select { width: 100%; padding: 8px 12px; border-radius: 6px; border: 1px solid var(--border); background: var(--bg); color: var(--text); font-size: 0.9rem; }
  .form-group input:focus, .form-group select:focus { outline: none; border-color: var(--accent); }
  .form-actions { display: flex; gap: 8px; justify-content: flex-end; margin-top: 16px; }
  .btn { padding: 8px 16px; border-radius: 6px; border: 1px solid var(--border); background: var(--card-bg); color: var(--text); cursor: pointer; font-size: 0.85rem; }
  .btn:hover { background: var(--hover-bg); }
  .btn-primary { background: var(--accent); color: white; border-color: var(--accent); }
  .btn-primary:hover { opacity: 0.9; }
  .btn-primary:disabled { opacity: 0.5; cursor: not-allowed; }
  .error-msg { background: rgba(239,68,68,0.1); color: var(--error); padding: 8px 12px; border-radius: 6px; margin-bottom: 12px; font-size: 0.85rem; }
  .transparent-box { margin-bottom: 12px; padding: 10px 12px; border: 1px solid var(--border); border-radius: 8px; background: var(--bg); }
  .transparent-head { display: flex; flex-direction: column; gap: 2px; margin-bottom: 8px; }
  .transparent-title { font-size: 0.85rem; color: var(--text); font-weight: 600; }
  .transparent-hint { margin: 0; font-size: 0.75rem; color: var(--text-muted); line-height: 1.4; }
  .checkbox-grid { display: grid; grid-template-columns: 1fr 1fr; gap: 6px 12px; }
  .checkbox-row { display: flex; align-items: center; gap: 6px; font-size: 0.82rem; color: var(--text); cursor: pointer; }
  .checkbox-row input { width: auto; margin: 0; }
  .checkbox-row.disabled { opacity: 0.5; cursor: not-allowed; }
</style>
