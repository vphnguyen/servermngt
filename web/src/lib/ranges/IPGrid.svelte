<script>
  import { onMount } from 'svelte';
  import { api } from '../api.js';
  import { ipCells } from '../ranges.js';
  import IpPanel from './IpPanel.svelte';

  /**
   * Lưới ô IP của một subnet: trống / đã dùng / cảnh báo / giữ chỗ / IP không gắn server.
   * Rê chuột xem chi tiết; bấm IP của server để mở server.
   * `canEdit` (Vận hành): bấm ô trống để thêm IP không gắn server hoặc đặt gateway, bấm IP không gắn server để sửa / xóa,
   * bấm ô gateway để bỏ gateway. Ô gateway sọc xanh dương, network / broadcast sọc đỏ; Anycast không giữ chỗ.
   */
  let { rangeId, canEdit = false } = $props();

  let data = $state(null);
  let error = $state('');

  let panel = $state(null); // { ip, address } đang mở form
  let notice = $state('');

  async function load() {
    try {
      data = await api(`/api/ranges/${rangeId}/ips`);
    } catch (err) {
      error = err.message;
    }
  }
  onMount(load);

  const editable = $derived(canEdit && data?.freeIps);

  function open(c) {
    notice = '';
    panel = { ip: c.ip ?? null, address: c.address, gateway: !c.ip && c.reason === 'gateway', key: c.address || '+' };
  }

  async function done(msg) {
    panel = null;
    notice = msg;
    await load();
  }

  const cells = $derived(data?.grid ? ipCells(data) : []);
  const counts = $derived({
    used: cells.filter((c) => c.state === 'used').length,
    held: cells.filter((c) => c.state === 'held').length,
    dhcp: cells.filter((c) => c.state === 'dhcp').length,
    offline: cells.filter((c) => c.state === 'offline').length,
    warn: cells.filter((c) => c.state === 'warn').length,
    free: cells.filter((c) => c.state === 'free').length,
    gateway: cells.filter((c) => c.state === 'reserved' && c.reason === 'gateway').length,
    edge: cells.filter((c) => c.state === 'reserved' && c.reason !== 'gateway').length,
  });
  const firstFree = $derived(cells.find((c) => c.state === 'free')?.address);

  function title(c) {
    if (c.state === 'reserved') return `${c.address} — ${c.reason} (giữ chỗ, không cấp)`;
    if (c.ip && c.ip.serverId == null)
      return [c.address, c.ip.status, c.ip.hostname, c.ip.mac, c.ip.owner, c.ip.note].filter(Boolean).join(' — ') + ' (không gắn server)';
    if (c.ip) return `${c.address} — ${c.ip.serial}${c.ip.retired ? ' (đã thu hồi)' : ''}${c.ip.warning ? ` ⚠ ${c.ip.warning}` : ''}`;
    return `${c.address} — trống`;
  }
</script>

<div class="ipgrid">
  {#if error}
    <div class="error-box" role="alert">{error}</div>
  {:else if !data}
    <span class="muted">Đang tải IP…</span>
  {:else if !data.grid}
    <p class="muted">
      Range {data.cidr} có {data.size.toLocaleString('vi-VN')} địa chỉ, quá lớn để vẽ lưới (chỉ vẽ từ /22 trở xuống).
      {data.ips.length} IP đã cấp:
    </p>
    <div class="list">
      {#each data.gateways as g (g)}
        <button class="chip mono gw-chip" disabled={!editable} title="Gateway {g}" onclick={() => open({ address: g, reason: 'gateway' })}>GW {g}</button>
      {/each}
      {#each data.ips as ip (ip.address)}
        {#if ip.serverId != null}
          <a class="chip mono" class:warn={ip.warning} href="#/server/{ip.serverId}" title={ip.serial}>{ip.address}</a>
        {:else}
          <button
            class="chip mono free-ip"
            disabled={!editable}
            title={[ip.status, ip.hostname, ip.owner].filter(Boolean).join(' — ')}
            onclick={() => open({ ip, address: ip.address })}>{ip.address}</button
          >
        {/if}
      {:else}<span class="muted">không có</span>{/each}
      {#if editable}<button class="add" onclick={() => open({ address: '' })}>+ Thêm IP</button>{/if}
    </div>
  {:else}
    <div class="legend">
      <span><i class="c used"></i> Đã dùng {counts.used}</span>
      <span><i class="c warn"></i> Cảnh báo {counts.warn}</span>
      {#if counts.held}<span><i class="c held"></i> Reserved {counts.held}</span>{/if}
      {#if counts.dhcp}<span><i class="c dhcp"></i> DHCP {counts.dhcp}</span>{/if}
      {#if counts.offline}<span><i class="c offline"></i> Offline {counts.offline}</span>{/if}
      <span><i class="c free"></i> Trống {counts.free}</span>
      {#if counts.gateway}<span><i class="c reserved gateway"></i> Gateway {counts.gateway}</span>{/if}
      {#if counts.edge}<span><i class="c reserved network"></i> Network / Broadcast {counts.edge}</span>{/if}
      {#if data.anycast}<span class="badge" title="Anycast không giữ chỗ network, gateway, broadcast">Anycast: dùng mọi địa chỉ</span>{/if}
      {#if !data.assignable}<span class="badge">{data.freeIps ? 'Chỉ nhận IP không gắn server' : 'Subnet không cấp IP'}</span>{/if}
      {#if firstFree && data.assignable}<span class="muted">IP trống đầu tiên: <b class="mono">{firstFree}</b></span>{/if}
      {#if editable}
        <span class="muted">Bấm ô trống để thêm IP không gắn server{data.anycast ? '' : ' hoặc gateway'}</span>
        <button class="add" onclick={() => open({ address: '' })}>+ Thêm IP</button>
      {/if}
      {#if notice}<span class="ok" role="status">{notice}</span>{/if}
    </div>
    <div class="cells" class:big={cells.length > 256}>
      {#each cells as c (c.address)}
        {#if c.ip && c.ip.serverId != null}
          <a class="cell {c.state}" href="#/server/{c.ip.serverId}" title={title(c)} aria-label={title(c)}>{c.label}</a>
        {:else if editable && (c.ip || c.state === 'free' || c.reason === 'gateway')}
          <button
            class="cell {c.state} {c.reason ?? ''}"
            class:sel={panel?.key === c.address}
            title={title(c)}
            aria-label={title(c)}
            onclick={() => open(c)}>{c.label}</button
          >
        {:else}
          <span class="cell {c.state} {c.reason ?? ''}" title={title(c)}>{c.label}</span>
        {/if}
      {/each}
    </div>
  {/if}
  {#if panel}
    {#key panel.key}
      <IpPanel
        {rangeId}
        ip={panel.ip}
        address={panel.address}
        gateway={panel.gateway}
        anycast={data?.anycast}
        onDone={done}
        onCancel={() => (panel = null)}
      />
    {/key}
  {/if}
</div>

<style>
  .ipgrid {
    padding: 8px 4px 12px;
    white-space: normal;
  }

  .legend {
    display: flex;
    flex-wrap: wrap;
    gap: 6px 16px;
    align-items: center;
    margin-bottom: 8px;
    font-size: 13px;
  }

  .legend .c {
    display: inline-block;
    width: 12px;
    height: 12px;
    border-radius: 3px;
    vertical-align: -2px;
  }

  .cells {
    display: grid;
    grid-template-columns: repeat(32, minmax(0, 1fr));
    gap: 2px;
    max-width: 1100px;
  }

  .cells.big {
    grid-template-columns: repeat(64, minmax(0, 1fr));
    max-width: 1400px;
  }

  .cell {
    display: block;
    text-align: center;
    font-size: 10px;
    line-height: 20px;
    border-radius: 3px;
    font-variant-numeric: tabular-nums;
    text-decoration: none;
    overflow: hidden;
  }

  .cells.big .cell {
    font-size: 0;
    line-height: 12px;
    height: 12px;
  }

  .used {
    background: var(--accent);
    color: var(--accent-text);
  }

  .warn {
    background: var(--warn);
    color: var(--surface);
  }

  .free {
    background: var(--surface-2);
    color: var(--text-muted);
    border: 1px solid var(--border);
  }

  /* Giữ chỗ: gateway sọc xanh dương, network / broadcast sọc đỏ. */
  .ipgrid {
    --gw-stripe: #3b82f6;
  }

  .reserved {
    background: repeating-linear-gradient(135deg, var(--surface-2) 0 3px, color-mix(in srgb, var(--border) 55%, var(--surface-2)) 3px 5px);
    color: var(--text-muted);
  }

  .reserved.gateway {
    background: repeating-linear-gradient(135deg, var(--surface-2) 0 3px, color-mix(in srgb, var(--gw-stripe) 28%, var(--surface-2)) 3px 5px);
    color: var(--text);
  }

  .reserved.network,
  .reserved.broadcast {
    background: repeating-linear-gradient(135deg, var(--surface-2) 0 3px, color-mix(in srgb, var(--danger) 28%, var(--surface-2)) 3px 5px);
    color: var(--text);
  }

  button.cell {
    width: 100%;
    min-height: 0;
    padding: 0;
    font: inherit;
    font-size: 10px;
    cursor: pointer;
  }

  .cells.big button.cell {
    font-size: 0;
  }

  .held {
    background: var(--warn-soft);
    color: var(--warn);
    border: 1px solid var(--warn);
  }

  .dhcp {
    background: var(--ok);
    color: var(--surface);
  }

  .offline {
    background: var(--border);
    color: var(--text-muted);
    text-decoration: line-through;
  }

  a.cell:hover,
  button.cell:hover,
  button.cell.sel {
    outline: 2px solid var(--text);
  }

  .ok {
    color: var(--ok);
  }

  .free-ip {
    border: 1px solid var(--border);
    cursor: pointer;
  }

  .add {
    min-height: 0;
    padding: 1px 8px;
    font-size: 12px;
  }

  .list {
    display: flex;
    flex-wrap: wrap;
    gap: 4px;
  }

  .chip {
    padding: 1px 6px;
    border-radius: 4px;
    background: var(--accent-soft);
    color: var(--accent);
    text-decoration: none;
    font-size: 12px;
  }

  .gw-chip {
    border: 1px solid var(--gw-stripe);
    background: var(--surface-2);
    color: var(--text);
  }

  .chip.warn {
    background: var(--warn-soft);
    color: var(--warn);
  }
</style>
