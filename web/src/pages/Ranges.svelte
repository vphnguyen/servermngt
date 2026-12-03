<script>
  import { onMount } from 'svelte';
  import { SvelteSet } from 'svelte/reactivity';
  import { api } from '../lib/api.js';
  import { buildRangeTree, flattenTree, LINK_LABEL } from '../lib/ranges.js';
  import PlaceFilter from '../lib/PlaceFilter.svelte';
  import { selectedRooms } from '../lib/location.svelte.js';
  import { clusterRooms, rangeInRooms } from '../lib/location.js';
  import { canOperate, matches, naturalCompare } from '../lib/text.js';
  import { csvFileName, downloadText, toCSV } from '../lib/csv.js';
  import DataMenu from '../lib/import/DataMenu.svelte';
  import ImportDialog from '../lib/import/ImportDialog.svelte';
  import IPGrid from '../lib/ranges/IPGrid.svelte';
  import Zones from '../lib/ranges/Zones.svelte';
  import Vlans from '../lib/ranges/Vlans.svelte';
  import RangeDialog from '../lib/ranges/RangeDialog.svelte';
  import RangeEditPanel from '../lib/ranges/RangeEditPanel.svelte';

  let { user } = $props();
  const isAdmin = $derived(user?.role === 'Quản trị');
  const canEdit = $derived(canOperate(user));
  // Chế độ chỉnh sửa: chỉ khi bật mới hiện ô chọn từng subnet để sửa một / hàng loạt.
  let editing = $state(false);
  let adding = $state(false);
  const selected = new SvelteSet();
  const canBulk = $derived(canEdit && editing);
  const selectedRanges = $derived(rows.filter((r) => selected.has(r.id)));
  const colspan = $derived(canBulk ? 9 : 8);

  function toggleEditing() {
    editing = !editing;
    if (!editing) selected.clear();
  }

  function toggleOne(id) {
    if (selected.has(id)) selected.delete(id);
    else selected.add(id);
  }

  async function saved(res, what) {
    notice = `Đã ${what}: thêm ${res.ranges.created}, sửa ${res.ranges.updated} subnet`;
    await load();
  }

  const SEARCH_FIELDS = ['cidr', 'vlan', 'zone', 'cluster', 'purpose', 'note', 'ticket', 'status'];

  // raw: buildRangeTree gắn childCount vào từng range; dữ liệu chỉ đọc nên không cần proxy.
  let rows = $state.raw([]);
  let loading = $state(true);
  let error = $state('');

  let query = $state('');
  let zone = $state('');
  let zoneType = $state(''); // '' | dmz | public | novlan
  let vlanNo = $state(0); // lọc theo VLAN (từ tab VLAN), 0 = không lọc
  let kind = $state('Data'); // tab: Data | Mgmt | Zone
  let expanded = $state(new Set());
  let ipOpen = $state(0); // range đang mở lưới IP

  // Lọc theo loại: [giá trị, nhãn, điều kiện].
  const ZONE_TYPES = [
    ['dmz', 'Zone DMZ', (r) => r.zoneDmz],
    ['public', 'VLAN Public', (r) => r.vlanPublic],
    ['novlan', 'Thiếu VLAN', (r) => !r.vlanId && (r.link === 'Cluster' || r.link === 'Unlinked')],
  ];
  const zoneTypeTest = (t) => ZONE_TYPES.find((x) => x[0] === t)?.[2] ?? (() => true);

  /** Range lá (không có con, không phải dải mẹ) mới có lưới IP. */
  const isLeaf = (r) => r.childCount === 0 && r.link !== 'Parent';

  // Từ tab Zone: bấm số range của một zone → mở danh sách range lọc theo zone đó.
  function showZone(name) {
    const r = rows.find((x) => x.zone === name);
    kind = r?.kind ?? 'Data';
    zone = name;
    zoneType = '';
  }

  // Từ tab VLAN: bấm số subnet của một VLAN → mở danh sách subnet lọc theo VLAN đó.
  function showVlan(no) {
    const r = rows.find((x) => x.vlanNo === no);
    kind = r?.kind ?? 'Data';
    zone = '';
    zoneType = '';
    vlanNo = no;
  }

  // Cụm switch → DC/Hall có switch của cụm, để lọc subnet theo vị trí.
  let byCluster = $state.raw(new Map());

  async function load() {
    try {
      rows = await api('/api/ranges');
      api('/api/switches').then((s) => (byCluster = clusterRooms(s))).catch(() => {});
      error = '';
    } catch (err) {
      error = err.message;
    } finally {
      loading = false;
    }
  }
  onMount(load);

  // Xuất CSV: range của tab đang chọn, theo bộ lọc, xếp theo địa chỉ.
  const CSV_COLUMNS = [
    { label: 'CIDR', value: (r) => r.cidr },
    { label: 'Master Subnet', value: (r) => rows.find((x) => x.id === r.parentId)?.cidr },
    { label: 'VLAN', value: (r) => r.vlan },
    { label: 'Loại', value: (r) => r.kind },
    { label: 'Zone', value: (r) => r.zone },
    { label: 'Gắn với', value: (r) => (r.link === 'Cluster' ? r.cluster : LINK_LABEL[r.link] ?? r.link) },
    { label: 'Gateway', value: (r) => r.gateway },
    { label: 'Trạng thái', value: (r) => r.status },
    { label: 'Tổng địa chỉ', value: (r) => r.size },
    { label: 'Cấp được', value: (r) => (r.assignable ? r.usable : '') },
    { label: 'Đã cấp', value: (r) => r.used },
    { label: '% đã cấp', value: (r) => (r.assignable && r.usable ? Math.round((r.used / r.usable) * 100) : '') },
    { label: 'IP cảnh báo', value: (r) => r.warnings || '' },
    { label: 'Khối còn trống để chia', value: (r) => r.free.join(' ') },
    { label: 'Mục đích', value: (r) => r.purpose },
    { label: 'Ticket', value: (r) => r.ticket },
    { label: 'Ghi chú', value: (r) => r.note },
  ];

  function exportCsv(sep) {
    const list = tabRows.filter((r) => !filtering || match(r));
    downloadText(csvFileName(`range-${kind.toLowerCase()}`), toCSV(CSV_COLUMNS, list, sep));
  }

  let importing = $state(false);
  let notice = $state('');
  async function imported(res) {
    notice = `Đã nhập Excel: thêm ${res.ranges.created}, cập nhật ${res.ranges.updated} range`;
    await load();
  }

  const counts = $derived({
    Data: rows.filter((r) => r.kind === 'Data').length,
    Mgmt: rows.filter((r) => r.kind === 'Mgmt').length,
  });
  const tabRows = $derived(rows.filter((r) => r.kind === kind));
  const zones = $derived([...new Set(tabRows.map((r) => r.zone).filter(Boolean))].sort(naturalCompare));
  const tree = $derived(buildRangeTree(tabRows));
  const roomSet = $derived(selectedRooms());
  const filtering = $derived(Boolean(query.trim() || zone || zoneType || vlanNo || roomSet));

  const match = (r) =>
    rangeInRooms(roomSet, r, byCluster) &&
    (!zone || r.zone === zone) && (!zoneType || zoneTypeTest(zoneType)(r)) && (!vlanNo || r.vlanNo === vlanNo) && matches(r, query, SEARCH_FIELDS);

  // Khi đang lọc: hiện range khớp và mọi range mẹ của nó (tự mở). Không lọc: theo nút mở/đóng.
  const lines = $derived(flattenTree(tree, { match: filtering ? match : null, expanded }));
  const matchCount = $derived(filtering ? tabRows.filter(match).length : tabRows.length);

  function selectTab(k) {
    kind = k;
    selected.clear();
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
  {#each [['Data', 'Subnet Data'], ['Mgmt', 'Subnet MGMT']] as [k, label] (k)}
    <button role="tab" aria-selected={kind === k} class:active={kind === k} onclick={() => selectTab(k)}>
      {label} <span class="badge">{counts[k]}</span>
    </button>
  {/each}
  <button role="tab" aria-selected={kind === 'Zone'} class:active={kind === 'Zone'} onclick={() => (kind = 'Zone')}>Zone</button>
  <button role="tab" aria-selected={kind === 'VLAN'} class:active={kind === 'VLAN'} onclick={() => (kind = 'VLAN')}>VLAN</button>
</div>

{#if kind === 'Zone'}
  <Zones {canEdit} onFilter={showZone} />
{:else if kind === 'VLAN'}
  <Vlans {canEdit} onFilter={showVlan} />
{:else}
<div class="toolbar">
  <input
    class="search"
    type="search"
    placeholder="Tìm CIDR, VLAN, zone, mục đích, ghi chú…"
    aria-label="Tìm range"
    bind:value={query}
  />
  <PlaceFilter />
  <select bind:value={zone} aria-label="Lọc theo zone">
    <option value="">Tất cả zone</option>
    {#each zones as z (z)}
      <option value={z}>{z}</option>
    {/each}
  </select>
  <select bind:value={zoneType} aria-label="Lọc theo loại zone">
    <option value="">Mọi loại</option>
    {#each ZONE_TYPES as [v, label] (v)}<option value={v}>{label}</option>{/each}
  </select>
  {#if vlanNo}<button class="chip-btn" onclick={() => (vlanNo = 0)} title="Bỏ lọc VLAN">VLAN {vlanNo} ✕</button>{/if}
  <button onclick={expandAll} disabled={filtering}>Mở hết</button>
  <button onclick={collapseAll} disabled={filtering}>Thu gọn</button>
  <DataMenu count={matchCount} noun="range" onCsv={exportCsv} onImport={isAdmin ? () => (importing = true) : null} />
  {#if canEdit}
    <button class="primary" onclick={() => (adding = true)}>+ Thêm subnet</button>
    <button aria-pressed={editing} onclick={toggleEditing}>{editing ? 'Xong' : 'Chỉnh sửa'}</button>
  {/if}
  {#if notice}<span class="ok" role="status">{notice}</span>{/if}
  <span class="count">
    {#if filtering}{matchCount} / {tabRows.length} range khớp{:else}{tree.length} range gốc · {tabRows.length} range{/if}
  </span>
</div>

{#if adding}
  <RangeDialog
    kind={kind === 'Mgmt' ? 'Mgmt' : 'Data'}
    onClose={() => (adding = false)}
    onDone={(res) => { adding = false; saved(res, 'thêm subnet'); }}
  />
{/if}

{#if canBulk && selected.size > 0}
  <RangeEditPanel ranges={selectedRanges} onClear={() => selected.clear()} onDone={(res) => { selected.clear(); saved(res, 'lưu'); }} />
{/if}

{#if error}
  <div class="error-box" role="alert">{error}</div>
{:else}
  <div class="table-wrap">
    <table>
      <thead>
        <tr>
          {#if canBulk}<th class="sel" aria-label="Chọn"></th>{/if}
          <th>Subnet</th>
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
          <tr><td {colspan} class="empty">Đang tải…</td></tr>
        {:else if lines.length === 0}
          <tr><td {colspan} class="empty">Không có range nào khớp bộ lọc</td></tr>
        {:else}
          {#each lines as { r, depth, open, dim } (r.id)}
            {@const u = usage(r)}
            <tr class:root={depth === 0} class:dim class:picked={selected.has(r.id)}>
              {#if canBulk}
                <td class="sel">
                  <input type="checkbox" aria-label="Chọn subnet {r.cidr}" checked={selected.has(r.id)} onchange={() => toggleOne(r.id)} />
                </td>
              {/if}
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
                {#if isLeaf(r)}
                  <button
                    class="ipbtn"
                    class:on={ipOpen === r.id}
                    aria-expanded={ipOpen === r.id}
                    title="Xem lưới ô IP"
                    onclick={() => (ipOpen = ipOpen === r.id ? 0 : r.id)}>IP {ipOpen === r.id ? '▴' : '▾'}</button
                  >
                {/if}
                </div>
              </td>
              <td>{r.vlan ?? ''}</td>
              <td>
                {#if r.zone}{r.zone}{#if r.zoneDmz} <span class="badge danger">DMZ</span>{/if}{:else}<span class="muted" title={r.vlanPublic ? 'VLAN Public: không thuộc zone' : 'Chưa có zone'}>—</span>{/if}
              </td>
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
            {#if ipOpen === r.id}
              <tr class="grid-row">
                <td {colspan} style:padding-left="{34 + depth * 22}px">
                  {#key r.id}<IPGrid rangeId={r.id} {canEdit} />{/key}
                </td>
              </tr>
            {/if}
          {/each}
        {/if}
      </tbody>
    </table>
  </div>
{/if}
{/if}

{#if importing}
  <ImportDialog {isAdmin} onClose={() => (importing = false)} onSaved={imported} />
{/if}

<style>
  tr.picked td {
    background: var(--accent-soft);
  }

  th.sel,
  td.sel {
    width: 1%;
    padding-right: 0;
  }

  .sel input {
    min-height: auto;
    cursor: pointer;
  }

  .ipbtn {
    min-height: 22px;
    padding: 0 6px;
    margin-left: 6px;
    font-size: 11px;
    font-family: system-ui, sans-serif;
  }

  .ipbtn.on {
    background: var(--accent-soft);
    color: var(--accent);
    border-color: var(--accent);
  }

  tr.grid-row:hover {
    background: none;
  }

  .ok {
    color: var(--ok);
  }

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
