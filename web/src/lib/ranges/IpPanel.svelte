<script>
  import { untrack } from 'svelte';
  import { api } from '../api.js';

  /**
   * Thêm / sửa / xóa một IP không gắn server trong subnet.
   * `ip` null → thêm mới với `address` gợi ý; có `ip` → sửa (địa chỉ cố định).
   * Thêm mới chọn trạng thái "Gateway" → đặt địa chỉ làm gateway của subnet (subnet có thể có nhiều gateway).
   * `gateway` true → địa chỉ đang là gateway: chỉ có nút bỏ gateway. Anycast không có gateway.
   */
  let { rangeId, ip = null, address = '', gateway = false, anycast = false, onDone, onCancel } = $props();

  const STATUSES = $derived(anycast ? ['Reserved', 'Used', 'DHCP', 'Offline'] : ['Reserved', 'Used', 'DHCP', 'Offline', 'Gateway']);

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
      else if (asGateway) {
        await api(`/api/ranges/${rangeId}/gateways`, { method: 'POST', body: { address: form.address } });
        onDone?.(`Đã đặt ${form.address} làm gateway`);
        return;
      } else await api(`/api/ranges/${rangeId}/ips`, { method: 'POST', body: form });
      onDone?.(ip ? `Đã lưu IP ${form.address}` : `Đã thêm IP ${form.address}`);
    } catch (err) {
      error = err.message;
    } finally {
      busy = false;
    }
  }

  const asGateway = $derived(!ip && form.status === 'Gateway');

  async function removeGateway() {
    busy = true;
    error = '';
    try {
      await api(`/api/ranges/${rangeId}/gateways`, { method: 'DELETE', body: { address } });
      onDone?.(`Đã bỏ gateway ${address}`);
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

{#if gateway}
  <div class="ippanel">
    <strong>Gateway {address}</strong>
    <p class="muted small">Địa chỉ này là gateway của subnet (giữ chỗ, không cấp cho server). Bỏ gateway thì địa chỉ thành trống.</p>
    {#if error}<div class="error-box" role="alert">{error}</div>{/if}
    <div class="actions">
      <button type="button" class="primary" disabled={busy} onclick={removeGateway}>{busy ? 'Đang lưu…' : 'Bỏ gateway'}</button>
      <button type="button" disabled={busy} onclick={onCancel}>Hủy</button>
    </div>
  </div>
{:else}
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
    {#if asGateway}
      <p class="muted small wide">Đặt địa chỉ này làm gateway của subnet (giữ chỗ như network / broadcast). Subnet có thể có nhiều gateway.</p>
    {:else}
      <label>Hostname <input bind:value={form.hostname} maxlength="253" placeholder="duy nhất toàn hệ thống" /></label>
      <label>MAC <input class="mono" bind:value={form.mac} placeholder="aa:bb:cc:dd:ee:ff" /></label>
      <label>Người phụ trách <input bind:value={form.owner} maxlength="200" /></label>
      <label class="wide">Ghi chú <input bind:value={form.note} maxlength="500" /></label>
    {/if}
  </div>
  {#if error}<div class="error-box" role="alert">{error}</div>{/if}
  <div class="actions">
    <button class="primary" type="submit" disabled={busy}>{busy ? 'Đang lưu…' : ip ? 'Lưu' : asGateway ? 'Đặt gateway' : 'Thêm IP'}</button>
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
{/if}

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

  .small {
    font-size: 12px;
    margin: 0;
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
