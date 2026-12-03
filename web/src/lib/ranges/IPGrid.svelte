<script>
  import { onMount } from 'svelte';
  import { api } from '../api.js';
  import { ipCells } from '../ranges.js';

  /** Lưới ô IP của một range: trống / đã dùng / cảnh báo / giữ chỗ. Rê chuột xem server, bấm để mở server. */
  let { rangeId } = $props();

  let data = $state(null);
  let error = $state('');

  onMount(async () => {
    try {
      data = await api(`/api/ranges/${rangeId}/ips`);
    } catch (err) {
      error = err.message;
    }
  });

  const cells = $derived(data?.grid ? ipCells(data) : []);
  const counts = $derived({
    used: cells.filter((c) => c.state === 'used').length,
    warn: cells.filter((c) => c.state === 'warn').length,
    free: cells.filter((c) => c.state === 'free').length,
    reserved: cells.filter((c) => c.state === 'reserved').length,
  });
  const firstFree = $derived(cells.find((c) => c.state === 'free')?.address);

  function title(c) {
    if (c.state === 'reserved') return `${c.address} — ${c.reason} (giữ chỗ, không cấp)`;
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
      {#each data.ips as ip (ip.address)}
        <a class="chip mono" class:warn={ip.warning} href="#/server/{ip.serverId}" title={ip.serial}>{ip.address}</a>
      {:else}<span class="muted">không có</span>{/each}
    </div>
  {:else}
    <div class="legend">
      <span><i class="c used"></i> Đã dùng {counts.used}</span>
      <span><i class="c warn"></i> Cảnh báo {counts.warn}</span>
      <span><i class="c free"></i> Trống {counts.free}</span>
      <span><i class="c reserved"></i> Giữ chỗ {counts.reserved}</span>
      {#if !data.assignable}<span class="badge">Range không cấp IP</span>{/if}
      {#if firstFree && data.assignable}<span class="muted">IP trống đầu tiên: <b class="mono">{firstFree}</b></span>{/if}
    </div>
    <div class="cells" class:big={cells.length > 256}>
      {#each cells as c (c.address)}
        {#if c.ip}
          <a class="cell {c.state}" href="#/server/{c.ip.serverId}" title={title(c)} aria-label={title(c)}>{c.label}</a>
        {:else}
          <span class="cell {c.state}" title={title(c)}>{c.label}</span>
        {/if}
      {/each}
    </div>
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

  .reserved {
    background: repeating-linear-gradient(135deg, var(--surface-2) 0 3px, var(--border) 3px 5px);
    color: var(--text-muted);
  }

  a.cell:hover {
    outline: 2px solid var(--text);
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

  .chip.warn {
    background: var(--warn-soft);
    color: var(--warn);
  }
</style>
