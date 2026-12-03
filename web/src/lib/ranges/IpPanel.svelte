<script>
  import { untrack } from 'svelte';
  import { api } from '../api.js';

  /**
   * Thêm / sửa / xóa một IP không gắn server trong subnet.
   * `ip` null → thêm mới với `address` gợi ý; có `ip` → sửa (địa chỉ cố định).
   */
  let { rangeId, ip = null, address = '', onDone, onCancel } = $props();

  const STATUSES = ['Reserved', 'Used', 'DHCP', 'Offline'];

  // Giá trị ban đầu chỉ lấy một lần khi mở form (component được dựng lại theo {#key}).
  const init = untrack(() => ({
    address: ip?.address ?? address,
    status: ip?.status ?? 'Reserved',
    hostname: ip?.hostname ?? '',
    mac: ip?.mac ?? '',
    owner: ip?.owner ?? '',
    note: ip?.note ?? '',
  }));
  let form = $state(init);
  let busy = $state(false);
  let error = $state('');
  let confirmDelete = $state(false);

  async function save() {
    busy = true;
    error = '';
    try {
      if (ip) await api(`/api/ips/${ip.id}`, { method: 'PUT', body: form });
      else await api(`/api/ranges/${rangeId}/ips`, { method: 'POST', body: form });
      onDone?.(ip ? `Đã lưu IP ${form.address}` : `Đã thêm IP ${form.address}`);
    } catch (err) {
      error = err.message;
    } finally {
      busy = false;
    }
  }

  async function remove() {
    busy = true;
    error = '';
    try {
      await api(`/api/ips/${ip.id}`, { method: 'DELETE' });
      onDone?.(`Đã xóa IP ${ip.address}`);
    } catch (err) {
      error = err.message;
    } finally {
      busy = false;
    }
  }
</script>

<form
  class="ippanel"
  onsubmit={(e) => {
    e.preventDefault();
    save();
  }}
>
  <strong>{ip ? `IP ${ip.address}` : 'Thêm IP không gắn server'}</strong>
  <div class="fields">
    <label>Địa chỉ <input class="mono" bind:value={form.address} disabled={!!ip} required /></label>
    <label>
      Trạng thái
      <select bind:value={form.status}>{#each STATUSES as s (s)}<option value={s}>{s}</option>{/each}</select>
    </label>
    <label>Hostname <input bind:value={form.hostname} maxlength="253" placeholder="duy nhất toàn hệ thống" /></label>
    <label>MAC <input class="mono" bind:value={form.mac} placeholder="aa:bb:cc:dd:ee:ff" /></label>
    <label>Người phụ trách <input bind:value={form.owner} maxlength="200" /></label>
    <label class="wide">Ghi chú <input bind:value={form.note} maxlength="500" /></label>
  </div>
  {#if error}<div class="error-box" role="alert">{error}</div>{/if}
  <div class="actions">
    <button class="primary" type="submit" disabled={busy}>{busy ? 'Đang lưu…' : ip ? 'Lưu' : 'Thêm IP'}</button>
    <button type="button" disabled={busy} onclick={onCancel}>Hủy</button>
    {#if ip}
      {#if confirmDelete}
        <button type="button" class="danger" disabled={busy} onclick={remove}>Xác nhận xóa {ip.address}</button>
      {:else}
        <button type="button" class="right" disabled={busy} onclick={() => (confirmDelete = true)}>Xóa IP</button>
      {/if}
    {/if}
  </div>
</form>

<style>
  .ippanel {
    display: grid;
    gap: 8px;
    margin-top: 10px;
    padding: 10px 12px;
    max-width: 1100px;
    border: 1px solid var(--accent);
    border-radius: var(--radius);
    background: var(--surface);
  }

  .fields {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(200px, 1fr));
    gap: 8px 12px;
  }

  label {
    display: grid;
    gap: 2px;
    font-size: 12px;
    color: var(--text-muted);
  }

  label input,
  label select {
    font-size: 14px;
    color: var(--text);
  }

  .wide {
    grid-column: span 2;
  }

  .actions {
    display: flex;
    gap: 8px;
  }

  .right {
    margin-left: auto;
  }

  .danger {
    margin-left: auto;
    background: var(--danger);
    border-color: var(--danger);
    color: #fff;
  }
</style>
