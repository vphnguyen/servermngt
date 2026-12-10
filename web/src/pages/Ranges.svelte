<script>
  import { onMount, untrack } from 'svelte';
  import { SvelteSet } from 'svelte/reactivity';
  import { api } from '../lib/api.js';
  import { buildRangeTree, childPreset, flattenTree } from '../lib/ranges.js';
  import PlaceFilter from '../lib/PlaceFilter.svelte';
  import MultiSelect from '../lib/MultiSelect.svelte';
  import { selectedRooms } from '../lib/location.svelte.js';
  import { clusterRooms, rangeInRooms } from '../lib/location.js';
  import { canOperate, matches, naturalCompare } from '../lib/text.js';
  import { csvFileName, downloadText, toCSV } from '../lib/csv.js';
  import DataMenu from '../lib/import/DataMenu.svelte';
  import ImportDialog from '../lib/import/ImportDialog.svelte';
  import { importNotice } from '../lib/import/notice.js';
  import IPGrid from '../lib/ranges/IPGrid.svelte';
  import Zones from '../lib/ranges/Zones.svelte';
  import Vlans from '../lib/ranges/Vlans.svelte';
  import RangeDialog from '../lib/ranges/RangeDialog.svelte';
  import RangeEditPanel from '../lib/ranges/RangeEditPanel.svelte';
  import SubnetDialog from '../lib/ranges/SubnetDialog.svelte';
  import VlanTag from '../lib/ranges/VlanTag.svelte';
  import GapBlocks from '../lib/ranges/GapBlocks.svelte';
  import FindSubnetDialog from '../lib/ranges/FindSubnetDialog.svelte';
  import { deviceText, groupMgmt, vlanText } from '../lib/ranges/subnetView.js';
  import { loadLocations, place } from '../lib/location.svelte.js';
  import { loc as locText } from '../lib/settings.svelte.js';

  // q / tab (từ #/range?tab=Mgmt&q=...): link từ trang server → mở tab subnet, điền sẵn ô tìm;
  // nonce đổi mỗi lần bấm link (bấm lại cùng link vẫn áp dụng).
  let { user, q = null, tab = '', nonce = 0 } = $props();
  const isAdmin = $derived(user?.role === 'Quản trị');
  const canEdit = $derived(canOperate(user));
  // Chế độ chỉnh sửa: chỉ khi bật mới hiện ô chọn từng subnet để sửa một / hàng loạt.
  let editing = $state(false);
  let adding = $state(null); // {} hoặc { cidr, parent } điền sẵn
  let viewing = $state(null); // subnet đang xem trong popup
  let finding = $state(false); // hộp Tìm subnet trống
  const selected = new SvelteSet();
  const canBulk = $derived(canEdit && editing);
  const selectedRanges = $derived(rows.filter((r) => selected.has(r.id)));
  const colspan = $derived((kind === 'Mgmt' ? 7 : 8) + (canBulk ? 1 : 0));

  function toggleEditing() {
    editing = !editing;
    if (!editing) selected.clear();
  }

  function toggleOne(id) {
    if (selected.has(id)) selected.delete(id);
    else selected.add(id);
  }

  // Sau Chia / Đổi mask / Xóa trong popup.
  async function changed(msg) {
    viewing = null;
    ipOpen = 0;
    notice = msg;
    await load();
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
  let zone = $state([]); // zone đang chọn, rỗng = tất cả
  let zoneType = $state([]); // nhãn đang chọn (khớp một trong các nhãn), rỗng = mọi nhãn
  let vlanNo = $state(0); // lọc theo VLAN (từ tab VLAN), 0 = không lọc
  let kind = $state('Data'); // tab: Data | VLAN | Zone | Mgmt
  const TABS = [
    ['Data', 'Subnet Data'],
    ['VLAN', 'VLAN'],
    ['Zone', 'Zone'],
    ['Mgmt', 'Subnet MGMT'],
  ];
  let expanded = $state(new Set());
  let ipOpen = $state(0); // range đang mở lưới IP

  // Lọc theo loại: [giá trị, nhãn, điều kiện].
  const ZONE_TYPES = [
    ['public', 'Public', (r) => r.vlanPublic],
    ['local', 'Local', (r) => (r.vlan ?? '').endsWith('| Local')],
    ['dmz', 'DMZ', (r) => r.zoneDmz],
    ['anycast', 'Anycast', (r) => r.link === 'Anycast'],
    ['novlan', 'Thiếu VLAN', (r) => !r.vlanId && r.kind === 'Data' && (r.link === 'Cluster' || r.link === 'Unlinked')],
  ];
  const zoneTypeTest = (t) => ZONE_TYPES.find((x) => x[0] === t)?.[2] ?? (() => true);

  /** Range lá (không có con, không phải dải mẹ) mới có lưới IP. */
  const isLeaf = (r) => r.childCount === 0 && r.link !== 'Parent';

  // Từ tab Zone: bấm số range của một zone → mở danh sách range lọc theo zone đó.
  function showZone(name) {
    const r = rows.find((x) => x.zone === name);
    kind = r?.kind ?? 'Data';
    zone = [name];
    zoneType = [];
  }

  $effect(() => {
    if (q == null || !nonce) return;
    const text = q;
    const t = tab === 'Mgmt' ? 'Mgmt' : 'Data';
    untrack(() => {
      kind = t;
      zone = [];
      zoneType = [];
      vlanNo = 0;
      query = text;
    });
  });

  // Từ tab Zone / VLAN (danh sách subnet mở rộng): bấm một subnet → tab subnet của nó,
  // tìm "CIDR" trong ngoặc kép = khớp chính xác (không ra subnet khác có ghi chú nhắc CIDR đó).
  function openSubnet(r) {
    kind = r.kind === 'Mgmt' ? 'Mgmt' : 'Data';
    zone = [];
    zoneType = [];
    vlanNo = 0;
    query = `"${r.cidr}"`;
  }

  // Từ tab VLAN: bấm số subnet của một VLAN → mở danh sách subnet lọc theo VLAN đó.
  function showVlan(no) {
    const r = rows.find((x) => x.vlanNo === no);
    kind = r?.kind ?? 'Data';
    zone = [];
    zoneType = [];
    vlanNo = no;
  }

  // Switch (để lọc subnet theo vị trí cụm và hiện switch MGMT).
  let switches = $state.raw([]);
  const byCluster = $derived(clusterRooms(switches));

  async function load() {
    try {
      rows = await api('/api/ranges');
      api('/api/switches').then((s) => (switches = s)).catch(() => {});
      loadLocations();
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
    { label: 'VLAN', value: (r) => vlanText(r) },
    { label: 'Loại', value: (r) => r.kind },
    { label: 'Zone', value: (r) => r.zone },
    { label: 'Device', value: (r) => deviceText(r) },
    { label: 'Gateway', value: (r) => r.gateway },
    { label: 'Trạng thái', value: (r) => r.status },
    { label: 'Tổng địa chỉ', value: (r) => r.size },
    { label: 'Cấp được', value: (r) => (r.assignable ? r.usable : '') },
    { label: 'Đã cấp', value: (r) => r.used },
    { label: '% đã cấp', value: (r) => (r.assignable && r.usable ? Math.round((r.used / r.usable) * 100) : '') },
    { label: 'IP cảnh báo', value: (r) => r.warnings || '' },
    { label: 'Khối còn trống để chia', value: (r) => r.free.join(' ') },
    { label: 'Mục đích', value: (r) => r.purpose },
    { label: 'Mã ticket', value: (r) => r.ticket },
    { label: 'Ngày tạo', value: (r) => r.createdOn },
    { label: 'Ghi chú', value: (r) => r.note },
  ];

  function exportCsv(sep) {
    const list = tabRows.filter((r) => !filtering || match(r));
    downloadText(csvFileName(`range-${kind.toLowerCase()}`), toCSV(CSV_COLUMNS, list, sep));
  }

  let importing = $state(false);
  let notice = $state('');
  async function imported(res) {
    notice = importNotice(res);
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
  const filtering = $derived(Boolean(query.trim() || zone.length || zoneType.length || vlanNo || roomSet));

  const match = (r) =>
    rangeInRooms(roomSet, r, byCluster) &&
    (zone.length === 0 || zone.includes(r.zone)) && (zoneType.length === 0 || zoneType.some((t) => zoneTypeTest(t)(r))) && (!vlanNo || r.vlanNo === vlanNo) && matches(r, query, SEARCH_FIELDS);

  // Khi đang lọc: hiện range khớp và mọi range mẹ của nó (tự mở). Không lọc: theo nút mở/đóng.
  const lines = $derived(flattenTree(tree, { match: filtering ? match : null, expanded, gaps: true }));

  // Subnet MGMT: luôn hiện hết (không thu gọn), nhóm theo Site / Building / DC-Hall của switch trong cụm.
  const mgmtGroups = $derived(
    kind === 'Mgmt' ? groupMgmt(tabRows.filter((r) => !filtering || match(r)), switches, place.rooms, naturalCompare) : [],
  );

  const byId = $derived(new Map(rows.map((r) => [r.id, r])));
  const masterOf = (r) => byId.get(r.parentId)?.cidr ?? '';
  const switchesOf = (r) => (r.link === 'Cluster' && r.cluster ? switches.filter((s) => s.cluster === r.cluster) : []);
  const matchCount = $derived(filtering ? tabRows.filter(match).length : tabRows.length);

  function selectTab(k) {
    kind = k;
    selected.clear();
    ipOpen = 0;
    zone = zone.filter((z) => rows.some((r) => r.kind === k && r.zone === z));
    // Lọc nhãn chỉ có ở tab Subnet Data (ô lọc ẩn ở tab khác) nên bỏ khi rời tab đó.
    if (k !== 'Data') zoneType = [];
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

</script>

<div class="tabs" role="tablist" aria-label="Loại subnet">
  {#each TABS as [k, label] (k)}
    <button role="tab" aria-selected={kind === k} class:active={kind === k} onclick={() => selectTab(k)}>
      {label}{#if counts[k] != null} <span class="badge">{counts[k]}</span>{/if}
    </button>
  {/each}
</div>

{#if kind === 'Zone'}
  <Zones {canEdit} onFilter={showZone} ranges={rows} onOpen={openSubnet} />
{:else if kind === 'VLAN'}
  <Vlans {canEdit} onFilter={showVlan} ranges={rows} onOpen={openSubnet} />
{:else}
<div class="toolbar">
  <input
    class="search"
    type="search"
    placeholder="Tìm CIDR, VLAN, zone, mục đích, ghi chú…"
    aria-label="Tìm subnet"
    bind:value={query}
  />
  <PlaceFilter />
  {#if kind === 'Data'}
    <MultiSelect
      options={zones.map((z) => ({ value: z, label: z }))}
      value={zone}
      allLabel="Tất cả zone"
      noun="zone"
      ariaLabel="Lọc theo zone"
      onchange={(v) => (zone = v)}
    />
    <MultiSelect
      options={ZONE_TYPES.map(([v, label]) => ({ value: v, label }))}
      value={zoneType}
      allLabel="Mọi nhãn"
      noun="nhãn"
      ariaLabel="Lọc theo nhãn"
      onchange={(v) => (zoneType = v)}
    />
  {/if}
  {#if vlanNo}<button class="chip-btn" onclick={() => (vlanNo = 0)} title="Bỏ lọc VLAN">VLAN {vlanNo} ✕</button>{/if}
  {#if kind === 'Data'}
    <button onclick={expandAll} disabled={filtering}>Mở hết</button>
    <button onclick={collapseAll} disabled={filtering}>Thu gọn</button>
  {/if}
  <button onclick={() => (finding = true)} title="Tìm khối subnet còn trống theo mask">Tìm subnet trống</button>
  <DataMenu count={matchCount} noun="subnet" onCsv={exportCsv} onImport={isAdmin ? () => (importing = true) : null} />
  {#if canEdit}
    <button class="primary" onclick={() => (adding = {})}>+ Thêm subnet</button>
    <button aria-pressed={editing} onclick={toggleEditing}>{editing ? 'Xong' : 'Chỉnh sửa'}</button>
  {/if}
  {#if notice}<span class="ok" role="status">{notice}</span>{/if}
  <span class="count">
    {#if filtering}{matchCount} / {tabRows.length} subnet khớp{:else}{tree.length} subnet gốc · {tabRows.length} subnet{/if}
  </span>
</div>

{#if adding}
  <RangeDialog
    kind={adding.kind ?? (kind === 'Mgmt' ? 'Mgmt' : 'Data')}
    cidr={adding.cidr ?? ''}
    parent={adding.parent ?? ''}
    link={adding.link ?? ''}
    vlan={adding.vlan ?? ''}
    ranges={rows}
    onClose={() => (adding = null)}
    onDone={(res) => { adding = null; saved(res, 'thêm subnet'); }}
  />
{/if}

{#if viewing}
  <SubnetDialog
    r={viewing}
    master={masterOf(viewing)}
    switches={switchesOf(viewing)}
    {canEdit}
    {isAdmin}
    onClose={() => (viewing = null)}
    onSaved={(res) => { viewing = null; saved(res, 'lưu'); }}
    onChanged={changed}
    onAddChild={() => { adding = childPreset(viewing, rows); viewing = null; }}
  />
{/if}

{#if finding}
  <FindSubnetDialog
    masters={tabRows.filter((r) => r.link === 'Parent' || r.childCount > 0)}
    {canEdit}
    onClose={() => (finding = false)}
    onAdd={(pre) => { finding = false; adding = pre; }}
  />
{/if}

{#if canBulk && selected.size > 0}
  <RangeEditPanel ranges={selectedRanges} onClear={() => selected.clear()} onDone={(res) => { selected.clear(); saved(res, 'lưu'); }} />
{/if}

{#snippet usageCell(r)}
  {@const u = usage(r)}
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
{/snippet}

{#snippet statusCell(r)}
  {#if r.status === 'Không còn dùng'}<span class="badge danger">{r.status}</span>
  {:else if r.status === 'Dự định'}<span class="badge warn">{r.status}</span>
  {:else}{r.status ?? ''}{/if}
{/snippet}

{#snippet cidrCell(r)}
  <button class="cidr-link mono" title="Xem / sửa subnet {r.cidr}" onclick={() => (viewing = r)}>{r.cidr}</button>
  {#if r.childCount > 0}<span class="badge" title="Số subnet con">{r.childCount} con</span>{/if}
  {#if isLeaf(r)}
    <button
      class="ipbtn"
      class:on={ipOpen === r.id}
      aria-expanded={ipOpen === r.id}
      title="Xem lưới ô IP"
      onclick={() => (ipOpen = ipOpen === r.id ? 0 : r.id)}>IP {ipOpen === r.id ? '▴' : '▾'}</button
    >
  {/if}
{/snippet}

{#snippet selCell(r)}
  {#if canBulk}
    <td class="sel">
      <input type="checkbox" aria-label="Chọn subnet {r.cidr}" checked={selected.has(r.id)} onchange={() => toggleOne(r.id)} />
    </td>
  {/if}
{/snippet}

{#snippet noteCell(r)}
  <td class="wrap">{[r.purpose, r.note, r.ticket && `Mã ticket ${r.ticket}`].filter(Boolean).join(' · ')}</td>
{/snippet}

{#snippet gridRow(r, pad)}
  {#if ipOpen === r.id}
    <tr class="grid-row">
      <td {colspan} style:padding-left="{pad}px">
        {#key r.id}<IPGrid rangeId={r.id} {canEdit} />{/key}
      </td>
    </tr>
  {/if}
{/snippet}

{#if error}
  <div class="error-box" role="alert">{error}</div>
{:else if kind === 'Mgmt'}
  <!-- Subnet MGMT: không zone, không cột Gắn với; luôn mở hết; nhóm theo vị trí switch của cụm. -->
  <div class="table-wrap">
    <table>
      <thead>
        <tr>
          {#if canBulk}<th class="sel" aria-label="Chọn"></th>{/if}
          <th>Subnet</th>
          <th>VLAN</th>
          <th>Master Subnet</th>
          <th>Switch MGMT</th>
          <th>Trạng thái</th>
          <th>Đã dùng</th>
          <th>Mục đích / ghi chú</th>
        </tr>
      </thead>
      <tbody>
        {#if loading}
          <tr><td {colspan} class="empty">Đang tải…</td></tr>
        {:else if mgmtGroups.length === 0}
          <tr><td {colspan} class="empty">Không có subnet nào khớp bộ lọc</td></tr>
        {:else}
          {#each mgmtGroups as g (g.key)}
            <tr class="group-row">
              <td {colspan}>
                {#if g.key === '~'}<b>Không gắn switch</b>
                {:else}<span class="muted">{g.site}{g.building ? ` / ${g.building}` : ''} /</span> <b>{g.room}</b>{/if}
                <span class="muted small">· {g.items.length} subnet</span>
              </td>
            </tr>
            {#each g.items as { r, switches: sws } (r.id)}
              <tr class:picked={selected.has(r.id)}>
                {@render selCell(r)}
                <td><div class="cidr">{@render cidrCell(r)}</div></td>
                <td><VlanTag {r} /></td>
                <td class="mono">{masterOf(r)}</td>
                <td>
                  {#each sws as s (s.id)}
                    <div class="sw"><a class="mono" href="#/switch/{s.id}">{s.name}</a> <span class="muted mono small">{locText(s)}</span></div>
                  {:else}<span class="muted">{deviceText(r)}</span>{/each}
                </td>
                <td>{@render statusCell(r)}</td>
                <td>{@render usageCell(r)}</td>
                {@render noteCell(r)}
              </tr>
              {@render gridRow(r, 34)}
            {/each}
          {/each}
        {/if}
      </tbody>
    </table>
  </div>
{:else}
  <div class="table-wrap">
    <table>
      <thead>
        <tr>
          {#if canBulk}<th class="sel" aria-label="Chọn"></th>{/if}
          <th>Subnet</th>
          <th>VLAN</th>
          <th>Zone</th>
          <th>Master Subnet</th>
          <th>Device</th>
          <th>Trạng thái</th>
          <th>Đã dùng</th>
          <th>Mục đích / ghi chú</th>
        </tr>
      </thead>
      <tbody>
        {#if loading}
          <tr><td {colspan} class="empty">Đang tải…</td></tr>
        {:else if lines.length === 0}
          <tr><td {colspan} class="empty">Không có subnet nào khớp bộ lọc</td></tr>
        {:else}
          {#each lines as line (line.gap ? `gap:${line.parent.id}:${line.gap.start}` : line.r.id)}
            {#if line.gap}
              <!-- Khoảng IP trống giữa các subnet con: liệt kê sẵn các subnet con thêm được, bấm để thêm. -->
              <tr class="gap-row">
                {#if canBulk}<td></td>{/if}
                <td style:padding-left="{12 + line.depth * 22}px" colspan={colspan - (canBulk ? 1 : 0)}>
                  <div class="cidr">
                    <span class="twisty-space"></span>
                    <span class="mono gap-text">{line.gap.first} – {line.gap.last}</span>
                    <span class="muted small">trống {line.gap.count.toLocaleString('vi-VN')} địa chỉ</span>
                    <GapBlocks gap={line.gap} {canEdit} onAdd={(cidr) => (adding = { cidr, parent: line.parent.cidr })} />
                  </div>
                </td>
              </tr>
            {:else}
              {@const { r, depth, open, dim } = line}
              <tr class:root={depth === 0} class:dim class:picked={selected.has(r.id)}>
                {@render selCell(r)}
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
                    {@render cidrCell(r)}
                  </div>
                </td>
                <td><VlanTag {r} /></td>
                <td>{r.zone ?? ''}</td>
                <td class="mono">{masterOf(r)}</td>
                <td>{deviceText(r)}</td>
                <td>{@render statusCell(r)}</td>
                <td>{@render usageCell(r)}</td>
                {@render noteCell(r)}
              </tr>
              {@render gridRow(r, 34 + depth * 22)}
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
  .cidr-link {
    border: none;
    background: none;
    padding: 0;
    min-height: 0;
    min-width: 9.5em;
    text-align: left;
    color: var(--accent);
    cursor: pointer;
  }

  .cidr-link:hover {
    text-decoration: underline;
  }

  tr.root .cidr-link {
    font-weight: 700;
  }

  tr.gap-row td {
    background: color-mix(in srgb, var(--ok) 6%, transparent);
    border-top: 1px dashed var(--border);
    border-bottom: 1px dashed var(--border);
    padding-top: 3px;
    padding-bottom: 3px;
  }

  .gap-text {
    color: var(--text-muted);
    min-width: 9.5em;
  }

  tr.group-row td {
    background: var(--surface-2);
    padding: 6px 10px;
  }

  .sw + .sw {
    margin-top: 2px;
  }

  .sw a {
    color: var(--accent);
    text-decoration: none;
  }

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

</style>
