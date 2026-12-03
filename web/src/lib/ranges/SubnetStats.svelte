<script>
  import { onMount } from 'svelte';
  import { api } from '../api.js';
  import { ipListRows, ipSummary } from '../ranges.js';

  /** Thống kê IP của một subnet: Đã dùng | Giữ chỗ | Trống (biểu đồ tròn) + danh sách IP gộp IP trống liền nhau. */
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

  const sum = $derived(data ? ipSummary(data) : null);
  const rows = $derived(data ? ipListRows(data) : []);

  // Donut: vòng r=40 (chu vi C), mỗi phần cách nhau 2px nền. Thứ tự cố định: Đã dùng, Giữ chỗ, Trống.
  const R = 40;
  const C = 2 * Math.PI * R;
  const GAP = 2;
  const parts = $derived.by(() => {
    if (!sum || sum.total === 0) return [];
    const list = [
      { key: 'used', label: 'Đã dùng', n: sum.used },
      { key: 'reserved', label: 'Giữ chỗ', n: sum.reserved },
      { key: 'free', label: 'Trống', n: sum.free },
    ];
    const shown = list.filter((p) => p.n > 0);
    let offset = 0;
    return list.map((p) => {
      const len = (p.n / sum.total) * C;
      const seg = { ...p, pct: Math.round((p.n / sum.total) * 1000) / 10, dash: Math.max(0, len - (shown.length > 1 ? GAP : 0)), offset };
      offset += len;
      return seg;
    });
  });

  function rowText(r) {
    if (r.ip?.serverId != null) return r.ip.serial;
    if (r.ip) return [r.ip.status, r.ip.hostname, r.ip.owner].filter(Boolean).join(' · ');
    return { network: 'Network', gateway: 'Gateway', broadcast: 'Broadcast' }[r.reason] ?? '';
  }
</script>

{#if error}
  <div class="error-box" role="alert">{error}</div>
{:else if !sum}
  <span class="muted">Đang tải IP…</span>
{:else}
  <div class="stats">
    <figure class="donut" aria-label="Đã dùng {sum.used}, giữ chỗ {sum.reserved}, trống {sum.free} trên {sum.total} địa chỉ">
      <svg viewBox="0 0 100 100" width="132" height="132" role="img">
        <circle cx="50" cy="50" r={R} class="track" />
        {#each parts as p (p.key)}
          {#if p.dash > 0}
            <circle
              cx="50"
              cy="50"
              r={R}
              class="seg {p.key}"
              stroke-dasharray="{p.dash} {C - p.dash}"
              stroke-dashoffset={-p.offset}
              transform="rotate(-90 50 50)"><title>{p.label}: {p.n} ({p.pct}%)</title></circle
            >
          {/if}
        {/each}
        <text x="50" y="47" class="big">{parts[0]?.pct ?? 0}%</text>
        <text x="50" y="62" class="sub">đã dùng</text>
      </svg>
    </figure>
    <table class="legend">
      <tbody>
        {#each parts as p (p.key)}
          <tr><td><i class="sw {p.key}"></i>{p.label}</td><td class="num">{p.n.toLocaleString('vi-VN')}</td><td class="num muted">{p.pct}%</td></tr>
        {/each}
        <tr class="total"><td>Tổng</td><td class="num">{sum.total.toLocaleString('vi-VN')}</td><td></td></tr>
      </tbody>
    </table>
  </div>

  <div class="iplist">
    <table>
      <thead><tr><th>Địa chỉ</th><th>Dùng cho</th></tr></thead>
      <tbody>
        {#each rows as r, i (i)}
          {#if r.kind === 'free'}
            <tr class="free-row">
              <td class="mono">{r.count > 1 ? `${r.first} – ${r.last}` : r.first}</td>
              <td class="muted">{r.count.toLocaleString('vi-VN')} IP trống</td>
            </tr>
          {:else}
            <tr class:held={!r.ip || r.ip.status === 'Reserved'}>
              <td class="mono">{r.address}</td>
              <td>
                {#if r.ip?.serverId != null}<a href="#/server/{r.ip.serverId}">{rowText(r)}</a>{:else}{rowText(r)}{/if}
                {#if r.ip?.warning}<span class="badge warn" title={r.ip.warning}>⚠</span>{/if}
              </td>
            </tr>
          {/if}
        {/each}
      </tbody>
    </table>
  </div>
{/if}

<style>
  .stats {
    display: flex;
    align-items: center;
    gap: 20px;
    flex-wrap: wrap;
  }

  .donut {
    margin: 0;
  }

  .track {
    fill: none;
    stroke: var(--surface-2);
    stroke-width: 14;
  }

  .seg {
    fill: none;
    stroke-width: 14;
  }

  .seg.used,
  .sw.used {
    stroke: var(--accent);
    background: var(--accent);
  }

  .seg.reserved,
  .sw.reserved {
    stroke: var(--text-muted);
    background: var(--text-muted);
  }

  .seg.free {
    stroke: var(--border);
  }

  .sw.free {
    background: var(--border);
  }

  .big {
    font-size: 17px;
    font-weight: 700;
    fill: var(--text);
    text-anchor: middle;
  }

  .sub {
    font-size: 9px;
    fill: var(--text-muted);
    text-anchor: middle;
  }

  .legend {
    width: auto;
    min-width: 220px;
  }

  .legend td {
    padding: 3px 10px 3px 0;
    border: none;
  }

  .legend .total td {
    border-top: 1px solid var(--border);
    font-weight: 600;
  }

  .sw {
    display: inline-block;
    width: 10px;
    height: 10px;
    border-radius: 2px;
    margin-right: 6px;
  }

  .num {
    text-align: right;
    font-variant-numeric: tabular-nums;
  }

  .iplist {
    margin-top: 12px;
    max-height: 260px;
    overflow: auto;
    border: 1px solid var(--border);
    border-radius: var(--radius);
  }

  .iplist table {
    width: 100%;
  }

  .iplist th,
  .iplist td {
    padding: 3px 10px;
  }

  tr.free-row td {
    background: color-mix(in srgb, var(--ok) 6%, transparent);
  }

  tr.held td {
    color: var(--text-muted);
  }

  a {
    color: var(--accent);
    text-decoration: none;
  }
</style>
