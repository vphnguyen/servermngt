<script>
  import { onMount } from 'svelte';
  import { api } from '../lib/api.js';
  import { buildRangeTree, flattenTree, LINK_LABEL } from '../lib/ranges.js';
  import { matches, naturalCompare } from '../lib/text.js';

  const SEARCH_FIELDS = ['cidr', 'vlan', 'zone', 'cluster', 'purpose', 'note', 'ticket', 'status'];

  // raw: buildRangeTree gắn childCount vào từng range; dữ liệu chỉ đọc nên không cần proxy.
  let rows = $state.raw([]);
  let loading = $state(true);
  let error = $state('');

  let query = $state('');
  let zone = $state('');
  let kind = $state('Data'); // tab: Data | Mgmt
  let expanded = $state(new Set());

  onMount(async () => {
    try {
      rows = await api('/api/ranges');
    } catch (err) {
      error = err.message;
    } finally {
      loading = false;
    }
  });

  const counts = $derived({
    Data: rows.filter((r) => r.kind === 'Data').length,
    Mgmt: rows.filter((r) => r.kind === 'Mgmt').length,
  });
  const tabRows = $derived(rows.filter((r) => r.kind === kind));
  const zones = $derived([...new Set(tabRows.map((r) => r.zone).filter(Boolean))].sort(naturalCompare));
  const tree = $derived(buildRangeTree(tabRows));
  const filtering = $derived(Boolean(query.trim() || zone));

  const match = (r) => (!zone || r.zone === zone) && matches(r, query, SEARCH_FIELDS);

  // Khi đang lọc: hiện range khớp và mọi range mẹ của nó (tự mở). Không lọc: theo nút mở/đóng.
  const lines = $derived(flattenTree(tree, { match: filtering ? match : null, expanded }));
  const matchCount = $derived(filtering ? tabRows.filter(match).length : tabRows.length);

  function selectTab(k) {
    kind = k;
    if (zone && !rows.some((r) => r.kind === k && r.zone === zone)) zone = '';
  }

  function toggle(id) {
    const next = new Set(expanded);
    if (next.has(id)) next.delete(id);
    else next.add(id);
    expanded = next;
  }

  function expandAll() {
    expanded = new Set(tabRows.filter((r) => r.childCount > 0).map((r) => r.id));
  }

  function collapseAll() {
    expanded = new Set();
  }

  function pct(n, total) {
    return total > 0 ? Math.min(100, Math.round((n / total) * 100)) : 0;
  }

  /** Range có range con: % đã chia; range lá: % IP đã cấp. */
  function usage(r) {
    if (r.childCount > 0 || r.link === 'Parent') {
      return { n: r.allocated, total: r.size, label: 'đã chia' };
    }
    return { n: r.used, total: r.usable, label: 'IP đã cấp' };
  }

  function linkText(r) {
    return r.link === 'Cluster' ? `Cụm ${r.cluster ?? '?'}` : LINK_LABEL[r.link] ?? r.link;
  }
</script>

<div class="tabs" role="tablist" aria-label="Loại range">
  {#each [['Data', 'Range Data'], ['Mgmt', 'Range MGMT']] as [k, label] (k)}
    <button role="tab" aria-selected={kind === k} class:active={kind === k} onclick={() => selectTab(k)}>
      {label} <span class="badge">{counts[k]}</span>
    </button>
  {/each}
</div>

<div class="toolbar">
  <input
    class="search"
    type="search"
    placeholder="Tìm CIDR, VLAN, zone, mục đích, ghi chú…"
    aria-label="Tìm range"
    bind:value={query}
  />
  <select bind:value={zone} aria-label="Lọc theo zone">
    <option value="">Tất cả zone</option>
    {#each zones as z (z)}
      <option value={z}>{z}</option>
    {/each}
  </select>
  <button onclick={expandAll} disabled={filtering}>Mở hết</button>
  <button onclick={collapseAll} disabled={filtering}>Thu gọn</button>
  <span class="count">
    {#if filtering}{matchCount} / {tabRows.length} range khớp{:else}{tree.length} range gốc · {tabRows.length} range{/if}
  </span>
</div>

{#if error}
  <div class="error-box" role="alert">{error}</div>
{:else}
  <div class="table-wrap">
    <table>
      <thead>
        <tr>
          <th>Range</th>
          <th>VLAN</th>
          <th>Zone</th>
          <th>Gắn với</th>
          <th>Trạng thái</th>
          <th>Đã dùng</th>
          <th>Còn trống</th>
          <th>Mục đích / ghi chú</th>
        </tr>
      </thead>
      <tbody>
        {#if loading}
          <tr><td colspan="8" class="empty">Đang tải…</td></tr>
        {:else if lines.length === 0}
          <tr><td colspan="8" class="empty">Không có range nào khớp bộ lọc</td></tr>
        {:else}
          {#each lines as { r, depth, open, dim } (r.id)}
            {@const u = usage(r)}
            <tr class:root={depth === 0} class:dim>
              <td style:padding-left="{12 + depth * 22}px">
                <div class="cidr">
                {#if r.childCount > 0}
                  <button
                    class="twisty"
                    aria-expanded={open}
                    aria-label="{open ? 'Thu gọn' : 'Mở'} {r.cidr}"
                    disabled={filtering}
                    onclick={() => toggle(r.id)}>{open ? '▾' : '▸'}</button
                  >
                {:else}
                  <span class="twisty-space"></span>
                {/if}
                <span class="mono cidr-text">{r.cidr}</span>
                {#if r.childCount > 0}<span class="badge" title="Số range con">{r.childCount} con</span>{/if}
                </div>
              </td>
              <td>{r.vlan ?? ''}</td>
              <td>{r.zone ?? ''}</td>
              <td>
                {linkText(r)}
                {#if !r.assignable && r.link !== 'Parent' && r.childCount === 0}
                  <span class="badge" title="Range này chỉ xem, không cấp IP">không cấp IP</span>
                {/if}
              </td>
              <td>
                {#if r.status === 'Không còn dùng'}<span class="badge danger">{r.status}</span>
                {:else if r.status === 'Dự định'}<span class="badge warn">{r.status}</span>
                {:else}{r.status ?? ''}{/if}
              </td>
              <td>
                <div class="usage" title={u.total > 0 ? `${u.n} / ${u.total} ${u.label}` : undefined}>
                  {#if u.total > 0}
                    <div class="bar" aria-hidden="true">
                      <div class="fill" class:full={pct(u.n, u.total) >= 90} style:width="{pct(u.n, u.total)}%"></div>
                    </div>
                    <span class="num pct">{pct(u.n, u.total)}%</span>
                    <span class="muted small num ratio">{u.n}/{u.total}</span>
                  {/if}
                  {#if r.warnings > 0}<span class="badge warn" title="IP bị gắn cờ cảnh báo">⚠ {r.warnings}</span>{/if}
                </div>
              </td>
              <td class="free">
                {#if r.childCount > 0 || r.link === 'Parent'}
                  {#if r.free.length === 0}
                    <span class="muted">đã chia hết</span>
                  {:else}
                    {#each r.free.slice(0, 6) as f (f)}<span class="chip mono">{f}</span>{/each}
                    {#if r.free.length > 6}<span class="muted small" title={r.free.slice(6).join(', ')}>+{r.free.length - 6} khối</span>{/if}
                  {/if}
                {:else if u.total > 0}
                  <span class="num">{u.total - u.n}</span> <span class="muted small">IP</span>
                {/if}
              </td>
              <td class="wrap">
                {[r.purpose, r.note, r.ticket && `Ticket ${r.ticket}`].filter(Boolean).join(' · ')}
              </td>
            </tr>
          {/each}
        {/if}
      </tbody>
    </table>
  </div>
{/if}

<style>
  tr.root td {
    font-weight: 500;
  }

  tr.root .cidr .mono {
    font-weight: 700;
  }

  tr.dim td {
    opacity: 0.55;
  }

  .tabs {
    display: flex;
    gap: 4px;
    margin-bottom: 12px;
    border-bottom: 1px solid var(--border);
  }

  .tabs button {
    border: none;
    border-bottom: 2px solid transparent;
    border-radius: 0;
    background: none;
    padding: 8px 14px;
    color: var(--text-muted);
    font-weight: 500;
  }

  .tabs button:hover {
    color: var(--text);
    background: none;
  }

  .tabs button.active {
    color: var(--accent);
    border-bottom-color: var(--accent);
  }

  /* flex nằm trong div, không đặt trên <td> (td dạng flex làm lệch hàng của bảng) */
  .cidr {
    display: flex;
    align-items: center;
    gap: 6px;
  }

  .cidr-text {
    min-width: 9.5em;
  }

  td {
    vertical-align: middle;
  }

  .twisty {
    min-height: 22px;
    width: 22px;
    padding: 0;
    border: none;
    background: none;
    color: var(--text-muted);
    font-size: 13px;
  }

  .twisty:hover {
    color: var(--accent);
    background: var(--surface-2);
  }

  .twisty:disabled {
    opacity: 1;
  }

  .twisty-space {
    display: inline-block;
    width: 22px;
  }

  .usage {
    display: flex;
    align-items: center;
    gap: 6px;
  }

  /* độ rộng cố định để thanh và số thẳng cột giữa các dòng */
  .pct {
    width: 3.2em;
    text-align: right;
  }

  .ratio {
    width: 5.5em;
  }

  .bar {
    width: 70px;
    height: 6px;
    border-radius: 3px;
    background: var(--surface-2);
    border: 1px solid var(--border);
    overflow: hidden;
  }

  .fill {
    height: 100%;
    background: var(--accent);
  }

  .fill.full {
    background: var(--warn);
  }

  .num {
    font-variant-numeric: tabular-nums;
  }

  .small {
    font-size: 12px;
  }

  .free {
    white-space: normal;
    max-width: 380px;
  }

  .chip {
    display: inline-block;
    margin: 1px 4px 1px 0;
    padding: 0 6px;
    border-radius: 4px;
    background: var(--ok-soft, var(--surface-2));
    border: 1px dashed var(--border);
    font-size: 12px;
  }
</style>
