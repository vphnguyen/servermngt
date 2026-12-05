<script>
  import { onMount } from 'svelte';
  import { api } from '../api.js';
  import { loadPing, ping } from '../ping.svelte.js';

  /**
   * Cấu hình ping (chỉ Quản trị sửa): bật/tắt, chu kỳ, số gói (-c), thời gian chờ.
   * Ping mọi IP data của server đang lắp; server OK khi ít nhất một IP data trả lời.
   */
  let { isAdmin, canRun } = $props();

  let form = $state(null);
  let busy = $state(false);
  let error = $state('');
  let notice = $state('');

  const st = $derived(ping.status);

  async function refresh() {
    await loadPing();
    if (!form && ping.status) form = { ...ping.status.config };
  }

  onMount(() => {
    refresh();
    const t = setInterval(loadPing, 5000);
    return () => clearInterval(t);
  });

  const changed = $derived(
    form && st && ['enabled', 'intervalSec', 'count', 'timeoutMs'].some((k) => String(form[k]) !== String(st.config[k])),
  );

  async function save() {
    busy = true;
    error = '';
    notice = '';
    try {
      await api('/api/ping/config', {
        method: 'PUT',
        body: {
          enabled: Boolean(form.enabled),
          intervalSec: Number(form.intervalSec),
          count: Number(form.count),
          timeoutMs: Number(form.timeoutMs),
        },
      });
      await loadPing();
      form = { ...ping.status.config };
      notice = 'Đã lưu cấu hình ping';
    } catch (err) {
      error = err.message;
    } finally {
      busy = false;
    }
  }

  async function runNow() {
    busy = true;
    error = '';
    notice = '';
    try {
      const res = await api('/api/ping/run', { method: 'POST' });
      notice = res.started ? 'Đã bắt đầu một lượt ping' : 'Đang có lượt ping chạy';
      await loadPing();
    } catch (err) {
      error = err.message;
    } finally {
      busy = false;
    }
  }

  // Thời gian dạng UTC từ Go (RFC3339) → giờ máy.
  const at = (s) => (s ? new Date(s).toLocaleString('vi-VN') : '—');
</script>

<section class="card">
  <h2>Ping server</h2>
  <p class="muted small">
    Ping mọi <b>IP data</b> của server đang lắp đặt. Server có ít nhất một IP trả lời → chấm Network xanh; không IP nào trả lời → đỏ.
    Kết quả giữ trong bộ nhớ máy chủ: khởi động lại thì chờ lượt ping kế tiếp.
  </p>

  {#if ping.error && !st}
    <div class="error-box" role="alert">{ping.error}</div>
  {:else if !form}
    <div class="muted">Đang tải…</div>
  {:else}
    <div class="grid">
      <label class="check">
        <input type="checkbox" bind:checked={form.enabled} disabled={!isAdmin} />
        <span>Bật ping tự động</span>
      </label>
      <label>
        Chu kỳ (giây)
        <input type="number" min="10" max="86400" bind:value={form.intervalSec} disabled={!isAdmin} />
      </label>
      <label>
        Số gói mỗi IP (<code>-c</code>)
        <input type="number" min="1" max="10" bind:value={form.count} disabled={!isAdmin} />
      </label>
      <label>
        Chờ mỗi gói (ms)
        <input type="number" min="100" max="10000" step="100" bind:value={form.timeoutMs} disabled={!isAdmin} />
      </label>
    </div>
    <div class="actions">
      {#if isAdmin}
        <button class="primary" disabled={busy || !changed} onclick={save}>{busy ? 'Đang lưu…' : 'Lưu'}</button>
      {:else}
        <span class="badge" title="Chỉ role Quản trị được sửa">chỉ xem</span>
      {/if}
      {#if canRun}
        <button disabled={busy || st?.running} onclick={runNow}>{st?.running ? 'Đang ping…' : 'Ping ngay'}</button>
      {/if}
      {#if notice}<span class="ok" role="status">{notice}</span>{/if}
    </div>
    {#if error}<div class="error-box" role="alert">{error}</div>{/if}
  {/if}
</section>

{#if st}
  <section class="card">
    <h2>Lượt ping gần nhất</h2>
    <dl class="stats">
      <div><dt>Trạng thái</dt><dd>{st.running ? 'Đang chạy…' : st.config.enabled ? 'Tự động' : 'Đang tắt'}</dd></div>
      <div><dt>Bắt đầu</dt><dd>{at(st.lastStart)}</dd></div>
      <div><dt>Kết thúc</dt><dd>{at(st.lastEnd)}</dd></div>
      <div>
        <dt>Kết quả</dt>
        <dd>
          {#if st.total}
            <span class="up">{st.up} OK</span> · <span class="down">{st.total - st.up} not OK</span> / {st.total} server
          {:else}—{/if}
        </dd>
      </div>
    </dl>
    {#if st.error}
      <div class="error-box" role="alert">
        Ping không chạy được: {st.error}
        <div class="small">
          Trên K8s: thêm <code>securityContext.sysctls: net.ipv4.ping_group_range = "0 2147483647"</code> cho pod (Docker đã bật sẵn).
        </div>
      </div>
    {/if}
  </section>
{/if}

<style>
  .card {
    padding: 14px 16px;
    margin-bottom: 16px;
  }

  h2 {
    margin: 0 0 6px;
    font-size: 15px;
  }

  .grid {
    display: flex;
    flex-wrap: wrap;
    align-items: flex-end;
    gap: 10px 18px;
    margin: 12px 0;
  }

  .grid label {
    display: flex;
    flex-direction: column;
    gap: 3px;
    font-size: 12px;
    color: var(--text-muted);
  }

  .grid label.check {
    flex-direction: row;
    align-items: center;
    gap: 8px;
    font-size: 14px;
    color: var(--text);
  }

  .grid input[type='number'] {
    width: 120px;
  }

  .actions {
    display: flex;
    gap: 8px;
    align-items: center;
  }

  .stats {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(180px, 1fr));
    gap: 8px 20px;
    margin: 8px 0 0;
  }

  dt {
    font-size: 12px;
    color: var(--text-muted);
  }

  dd {
    margin: 2px 0 0;
    font-weight: 500;
  }

  .up {
    color: var(--ok);
  }

  .down {
    color: var(--danger);
  }

  .ok {
    color: var(--ok);
  }

  .small {
    font-size: 12px;
    margin-top: 4px;
  }
</style>
