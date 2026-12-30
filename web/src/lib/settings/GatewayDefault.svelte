<script>
  import { onMount } from 'svelte';
  import { api } from '../api.js';

  /** Số IP đầu (sau network) tự điền làm gateway khi tạo subnet mới (chỉ Quản trị sửa). 0 = không tự điền. */
  let count = $state(3);
  let saved = $state(3);
  let max = $state(16);
  let busy = $state(false);
  let error = $state('');
  let notice = $state('');

  onMount(async () => {
    try {
      const res = await api('/api/settings/gateway-default');
      count = saved = res.count;
      max = res.max;
    } catch (err) {
      error = err.message;
    }
  });

  async function save() {
    busy = true;
    error = '';
    notice = '';
    try {
      const res = await api('/api/settings/gateway-default', { method: 'PUT', body: { count: Number(count) } });
      count = saved = res.count;
      notice = 'Đã lưu';
    } catch (err) {
      error = err.message;
    } finally {
      busy = false;
    }
  }
</script>

<section class="card">
  <h2>Gateway mặc định</h2>
  <p class="muted small">
    Khi tạo subnet mới, <b>n</b> IP đầu (sau địa chỉ network) được điền sẵn làm gateway; sửa được trước khi lưu. Nhập 0 để không tự điền.
    Subnet Anycast và Master Subnet không có gateway.
  </p>
  <form class="row" onsubmit={(e) => (e.preventDefault(), save())}>
    <label>Số IP đầu làm gateway <input type="number" min="0" {max} step="1" bind:value={count} aria-label="Số IP đầu làm gateway" /></label>
    <button class="primary" type="submit" disabled={busy || Number(count) === saved}>{busy ? 'Đang lưu…' : 'Lưu'}</button>
    {#if notice}<span class="ok" role="status">{notice}</span>{/if}
  </form>
  {#if error}<div class="error-box" role="alert">{error}</div>{/if}
</section>

<style>
  .row {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
    align-items: center;
  }

  input {
    width: 80px;
    margin-left: 6px;
  }

  .small {
    font-size: 12px;
  }

  .ok {
    color: var(--ok);
  }
</style>
