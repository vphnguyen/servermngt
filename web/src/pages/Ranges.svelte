<script>
  import { onMount, untrack } from 'svelte';
  import { SvelteSet } from 'svelte/reactivity';
  import { api } from '../lib/api.js';
  import { buildRangeTree, childGaps, childPreset, flattenTree } from '../lib/ranges.js';
  import PlaceFilter from '../lib/PlaceFilter.svelte';
  import MultiSelect from '../lib/MultiSelect.svelte';
  import { selectedRooms } from '../lib/location.svelte.js';
  import { clusterRooms, rangeInRooms } from '../lib/location.js';
  import { canOperate, matches, naturalCompare } from '../lib/text.js';
  import { csvFileName, downloadText, toCSV } from '../lib/csv.js';
  import DataMenu from '../lib/import/DataMenu.svelte';
  import ImportDialog from '../lib/import/ImportDialog.svelte';
  import { importNotice } from '../lib/import/notice.js';
  import Zones from '../lib/ranges/Zones.svelte';
  import Vlans from '../lib/ranges/Vlans.svelte';
  import RangeDialog from '../lib/ranges/RangeDialog.svelte';
  import RangeEditPanel from '../lib/ranges/RangeEditPanel.svelte';
  import SubnetPanel from '../lib/ranges/SubnetPanel.svelte';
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
  let adding = $state(null); // {} hoặc { cidr, parent } điền sẵn
  let viewingId = $state(0); // subnet đang mở ở panel bên phải
  let finding = $state(false); // hộp Tìm subnet trống
  // Vận hành luôn thấy ô chọn; chọn ≥ 1 subnet thì hiện khung sửa hàng loạt.
  const selected = new SvelteSet();
  const canBulk = $derived(canEdit);
  const selectedRanges = $derived(rows.filter((r) => selected.has(r.id)));
  const colspan = $derived(8 + (canBulk ? 1 : 0));

  function toggleOne(id) {
    if (selected.has(id)) selected.delete(id);
    else selected.add(id);
  }

  // Sau Chia / Đổi mask / Xóa trong panel: subnet cũ có thể không còn → đóng panel.
  async function changed(msg) {
    viewingId = 0;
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
  let kind = $state('Data'); // tab: Data | Mgmt | VLAN | Zone
  const TABS = [
    ['Data', 'Subnet Data'],
    ['Mgmt', 'Subnet MGMT'],
    ['VLAN', 'VLAN'],
    ['Zone', 'Block (Zone)'],
  ];
  let expanded = $state(new Set());
  let gapOpen = $state(new Set()); // range mẹ đang hiện các dòng khoảng trống (bấm chip "còn trống")
  // Nhóm theo Site / Building / DC-Hall của switch trong cụm; mặc định bật ở MGMT, tắt ở Data.
  let groupBy = $state({ Data: false, Mgmt: true });
  const grouped = $derived(Boolean(groupBy[kind]));

  // Lọc theo loại: [giá trị, nhãn, điều kiện].
  const ZONE_TYPES = [
    ['public', 'Public', (r) => r.vlanPublic],
    ['local', 'Local', (r) => (r.vlan ?? '').endsWith('| Local')],
    ['dmz', 'DMZ', (r) => r.zoneDmz],
    ['anycast', 'Anycast', (r) => r.link === 'Anycast'],
    ['novlan', 'Thiếu VLAN', (r) => !r.vlanId && r.kind === 'Data' && (r.link === 'Cluster' || r.link === 'Unlinked')],
  ];
  const zoneTypeTest = (t) => ZONE_TYPES.find((x) => x[0] === t)?.[2] ?? (() => true);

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

  // Từ cột VLAN của tab subnet: bấm VLAN → tab VLAN, mở và tô sáng VLAN đó.
  let vlanFocus = $state(0);
  function openVlan(no) {
    selectTab('VLAN');
    vlanFocus = no;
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
  // Dòng khoảng trống chỉ hiện dưới range mẹ đã bấm chip "còn trống".
  const lines = $derived(flattenTree(tree, { match: filtering ? match : null, expanded, gaps: (r) => gapOpen.has(r.id) }));
  // Dòng con (depth 1, kể cả dòng khoảng trống): "last" nếu dòng sau không còn là con của cùng range mẹ.
  const branches = $derived(lines.map((l, i) => (l.depth > 0 ? (lines[i + 1]?.depth > 0 ? 'mid' : 'last') : null)));

  // Chế độ nhóm theo vị trí: danh sách phẳng, mỗi nhóm là một DC/Hall có switch của cụm.
  const groups = $derived(
    grouped ? groupMgmt(tabRows.filter((r) => !filtering || match(r)), switches, place.rooms, naturalCompare) : [],
  );

  const byId = $derived(new Map(rows.map((r) => [r.id, r])));
  const viewing = $derived(viewingId ? byId.get(viewingId) ?? null : null);
  const masterOf = (r) => byId.get(r.parentId)?.cidr ?? '';
  const switchesOf = (r) => (r.link === 'Cluster' && r.cluster ? switches.filter((s) => s.cluster === r.cluster) : []);
  const matchCount = $derived(filtering ? tabRows.filter(match).length : tabRows.length);

  // Số khoảng IP trống giữa các subnet con của mỗi range mẹ (chip "còn trống N khối").
  const holes = $derived.by(() => {
    const kids = new Map();
    for (const r of tabRows) {
      if (r.parentId == null) continue;
      if (!kids.has(r.parentId)) kids.set(r.parentId, []);
      kids.get(r.parentId).push(r.cidr);
    }
    const out = new Map();
    for (const [id, cidrs] of kids) {
      const p = byId.get(id);
      if (p) out.set(id, childGaps(p.cidr, cidrs).length);
    }
    return out;
  });

  // Subnet đang hiện trên bảng (để ô chọn ở tiêu đề chọn / bỏ chọn tất cả). Bỏ dòng mờ (range mẹ không khớp bộ lọc,
  // chỉ hiện để giữ cây) để "chọn tất cả" khi đang lọc không kéo theo range mẹ vào sửa hàng loạt.
  const visibleIds = $derived(
    grouped ? [...new Set(groups.flatMap((g) => g.items.map((x) => x.r.id)))] : lines.filter((l) => !l.gap && !l.dim).map((l) => l.r.id),
  );
  const allChecked = $derived(visibleIds.length > 0 && visibleIds.every((id) => selected.has(id)));

  function toggleAllSelected() {
    if (allChecked) for (const id of visibleIds) selected.delete(id);
    else for (const id of visibleIds) selected.add(id);
  }

  function selectTab(k) {
    kind = k;
    vlanFocus = 0;
    selected.clear();
    viewingId = 0;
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

  const anyOpen = $derived(tabRows.some((r) => expanded.has(r.id)));
  function toggleAllOpen() {
    expanded = anyOpen ? new Set() : new Set(tabRows.filter((r) => r.childCount > 0).map((r) => r.id));
  }

  function toggleGaps(r) {
    const next = new Set(gapOpen);
    if (next.has(r.id)) next.delete(r.id);
    else {
      next.add(r.id);
      if (!expanded.has(r.id)) expanded = new Set([...expanded, r.id]);
    }
    gapOpen = next;
  }

  function pct(n, total) {
    return total > 0 ? Math.min(100, Math.round((n / total) * 100)) : 0;
  }

  /** Range có range con: % đã chia; range lá: % IP đã cấp. */
  function usage(r) {
    if (r.childCount > 0 || r.link === 'Parent') {
      return { n: r.allocated, total: r.size, label: 'đã chia', short: 'chia' };
    }
    return { n: r.used, total: r.usable, label: 'IP đã cấp', short: 'IP' };
  }

  const noteText = (r) => [r.purpose, r.note].filter(Boolean).join(' · ');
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
  <Vlans {canEdit} onFilter={showVlan} ranges={rows} onOpen={openSubnet} focus={vlanFocus} />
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
  <div class="actions">
    {#if canEdit}<button class="primary" onclick={() => (adding = {})}>+ Thêm subnet</button>{/if}
    <DataMenu label="⋯" right count={matchCount} noun="subnet" onCsv={exportCsv} onImport={isAdmin ? () => (importing = true) : null}>
      {#snippet extra(close)}
        <button role="menuitem" class="menu-item" onclick={() => { close(); finding = true; }}>
          <b>Tìm subnet trống…</b>
          <span class="muted">khối còn trống theo mask trong Master Subnet</span>
        </button>
      {/snippet}
    </DataMenu>
  </div>
</div>

<div class="meta">
  <span class="muted">
    {#if filtering}{matchCount} / {tabRows.length} subnet khớp{:else}{tree.length} subnet gốc · {tabRows.length} subnet{/if}
  </span>
  <label class="tick" title="Nhóm subnet theo Site / Building / DC-Hall của switch trong cụm">
    <input type="checkbox" checked={grouped} onchange={(e) => (groupBy = { ...groupBy, [kind]: e.currentTarget.checked })} /> Nhóm theo vị trí
  </label>
  {#if notice}<span class="ok" role="status">{notice}</span>{/if}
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
  <SubnetPanel
    r={viewing}
    master={masterOf(viewing)}
    switches={switchesOf(viewing)}
    children={rows.filter((c) => c.parentId === viewing.id)}
    {canEdit}
    {isAdmin}
    onClose={() => (viewingId = 0)}
    onSaved={(res) => saved(res, 'lưu')}
    onChanged={changed}
    onAddChild={() => (adding = childPreset(viewing, rows))}
    onOpen={(c) => (viewingId = c.id)}
    onAddBlock={(cidr) => (adding = { ...childPreset(viewing, rows), cidr })}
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
      <span class="ukind muted small">{u.short}</span>
      <div class="bar" aria-hidden="true">
        <div class="fill" class:full={pct(u.n, u.total) >= 90} style:width="{pct(u.n, u.total)}%"></div>
      </div>
      <span class="num pct">{pct(u.n, u.total)}%</span>
    {/if}
    {#if r.warnings > 0}<span class="badge warn" title="IP bị gắn cờ cảnh báo">⚠ {r.warnings}</span>{/if}
  </div>
{/snippet}

{#snippet statusCell(r)}
  {#if r.status === 'Không còn dùng'}<span class="badge danger">{r.status}</span>
  {:else if r.status === 'Dự định'}<span class="badge warn">{r.status}</span>
  {:else}{r.status ?? ''}{/if}
{/snippet}

{#snippet deviceCell(r, sws)}
  {#if r.kind === 'Mgmt' && sws.length}
    {#each sws as s (s.id)}
      <div class="sw"><a class="mono" href="#/switch/{s.id}">{s.name}</a> <span class="muted mono small">{locText(s)}</span></div>
    {/each}
  {:else}{deviceText(r)}{/if}
{/snippet}

<!-- Một dòng subnet (cây hoặc nhóm theo vị trí). depth: độ thụt; open: đang mở con; sws: switch hiện ở cột Device (MGMT);
     branch: "mid" / "last" = dòng con trong cây, vẽ ├─ / └─ như lệnh tree của Linux. -->
{#snippet rangeRow(r, depth, open, dim, sws, branch)}
  <tr class:root={!grouped && depth === 0} class:dim class:picked={selected.has(r.id)} class:viewing={viewingId === r.id}>
    {#if canBulk}
      <td class="sel">
        <input type="checkbox" aria-label="Chọn subnet {r.cidr}" checked={selected.has(r.id)} onchange={() => toggleOne(r.id)} />
      </td>
    {/if}
    <td class="subnet" style:padding-left="{12 + depth * 22}px">
      {#if branch}<span class="tree {branch}" aria-hidden="true"></span>{/if}
      <div class="cidr">
        {#if !grouped && r.childCount > 0}
          <button
            class="twisty"
            aria-expanded={open}
            aria-label="{open ? 'Thu gọn' : 'Mở'} {r.cidr}"
            disabled={filtering}
            onclick={() => toggle(r.id)}>{open ? '▾' : '▸'}</button
          >
        {:else if !grouped}
          <span class="twisty-space"></span>
        {/if}
        <button class="cidr-link mono" title="Xem / sửa subnet {r.cidr}" onclick={() => (viewingId = r.id)}>{r.cidr}</button>
        {#if r.childCount > 0}<span class="badge" title="Số subnet con">{r.childCount} con</span>{/if}
        {#if !grouped && holes.get(r.id) > 0}
          <button
            class="gapchip"
            class:on={gapOpen.has(r.id)}
            aria-pressed={gapOpen.has(r.id)}
            title="Hiện / ẩn các khoảng IP còn trống giữa các subnet con"
            onclick={() => toggleGaps(r)}>còn trống {holes.get(r.id)} khối</button
          >
        {/if}
        {#if grouped && r.parentId != null}<span class="muted small mono" title="Master Subnet">⊂ {masterOf(r)}</span>{/if}
      </div>
    </td>
    <!-- VLAN: nhãn (Public / Local / Anycast…) rồi "204 ( Tên )"; Anycast không VLAN chỉ có nhãn. DMZ ở cột Zone. -->
    <!-- Bấm VLAN → tab VLAN, mở và tô sáng dòng VLAN đó. -->
    <td class="nowrap">
      {#if r.vlanNo}<button class="vlan-link" title="Xem VLAN {r.vlanNo} ở tab VLAN" onclick={() => openVlan(r.vlanNo)}><VlanTag {r} /></button
        >{:else if vlanText(r)}<VlanTag {r} />{/if}
    </td>
    <td><span class="vz">{#if r.zoneDmz}<VlanTag tag="DMZ" />{/if}{#if r.zone}<span>{r.zone}</span>{/if}</span></td>
    <td>{@render deviceCell(r, sws)}</td>
    <td>{@render statusCell(r)}</td>
    <td>{@render usageCell(r)}</td>
    <td class="ticket mono" title={r.ticket || undefined}>{r.ticket ?? ''}</td>
    <td class="note" title={noteText(r) || undefined}>{noteText(r)}</td>
  </tr>
{/snippet}

{#if error}
  <div class="error-box" role="alert">{error}</div>
{:else}
  <div class="table-wrap">
    <table>
      <thead>
        <tr>
          {#if canBulk}
            <th class="sel">
              <input type="checkbox" aria-label="Chọn tất cả subnet đang hiện" title="Chọn / bỏ chọn tất cả subnet đang hiện" checked={allChecked} onchange={toggleAllSelected} />
            </th>
          {/if}
          <th>
            <div class="cidr">
              {#if !grouped}
                <button class="twisty" disabled={filtering} title={anyOpen ? 'Thu gọn hết' : 'Mở hết'} aria-label={anyOpen ? 'Thu gọn hết' : 'Mở hết'} onclick={toggleAllOpen}>{anyOpen ? '▾' : '▸'}</button>
              {/if}
              Subnet
            </div>
          </th>
          <th>VLAN</th>
          <th>Zone</th>
          <th>{kind === 'Mgmt' ? 'Switch MGMT' : 'Device'}</th>
          <th>Trạng thái</th>
          <th>Đã dùng</th>
          <th>Mã ticket</th>
          <th>Mục đích / ghi chú</th>
        </tr>
      </thead>
      <tbody>
        {#if loading}
          <tr><td {colspan} class="empty">Đang tải…</td></tr>
        {:else if grouped}
          {#each groups as g (g.key)}
            <tr class="group-row">
              <td {colspan}>
                {#if g.key === '~'}<b>Không gắn switch</b>
                {:else}<span class="muted">{g.site}{g.building ? ` / ${g.building}` : ''} /</span> <b>{g.room}</b>{/if}
                <span class="muted small">· {g.items.length} subnet</span>
              </td>
            </tr>
            {#each g.items as { r, switches: sws } (r.id)}
              {@render rangeRow(r, 0, false, false, sws, null)}
            {/each}
          {:else}
            <tr><td {colspan} class="empty">Không có subnet nào khớp bộ lọc</td></tr>
          {/each}
        {:else}
          {#each lines as line, i (line.gap ? `gap:${line.parent.id}:${line.gap.start}` : line.r.id)}
            {#if line.gap}
              <!-- Khoảng IP trống giữa các subnet con: liệt kê sẵn các subnet con thêm được, bấm để thêm. -->
              <tr class="gap-row">
                {#if canBulk}<td></td>{/if}
                <td class="subnet" style:padding-left="{12 + line.depth * 22}px" colspan={colspan - (canBulk ? 1 : 0)}>
                  {#if branches[i]}<span class="tree {branches[i]}" aria-hidden="true"></span>{/if}
                  <div class="cidr">
                    <span class="twisty-space"></span>
                    <span class="mono gap-text">{line.gap.first} – {line.gap.last}</span>
                    <span class="muted small">trống {line.gap.count.toLocaleString('vi-VN')} địa chỉ</span>
                    <GapBlocks gap={line.gap} {canEdit} onAdd={(cidr) => (adding = { cidr, parent: line.parent.cidr })} />
                  </div>
                </td>
              </tr>
            {:else}
              {@render rangeRow(line.r, line.depth, line.open, line.dim, switchesOf(line.r), branches[i])}
            {/if}
          {:else}
            <tr><td {colspan} class="empty">Không có subnet nào khớp bộ lọc</td></tr>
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
  .actions {
    display: flex;
    gap: 8px;
    align-items: center;
    margin-left: auto;
  }

  .meta {
    display: flex;
    gap: 16px;
    align-items: center;
    margin: -4px 0 10px;
    font-size: 13px;
  }

  .tick {
    display: inline-flex;
    gap: 6px;
    align-items: center;
    cursor: pointer;
  }

  .tick input {
    min-height: 0;
  }

  /* mục thêm trong menu ⋯ (snippet render ở trang này nên style ở đây) */
  .menu-item {
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: 2px;
    width: 100%;
    padding: 8px 10px;
    border: none;
    border-radius: 6px;
    background: none;
    color: var(--text);
    text-align: left;
    font: inherit;
    cursor: pointer;
  }

  .menu-item:hover {
    background: var(--surface-2);
  }

  .menu-item .muted {
    font-size: 12px;
  }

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

  .vlan-link {
    border: none;
    background: none;
    padding: 2px 4px;
    margin: -2px -4px;
    min-height: 0;
    border-radius: var(--radius);
    color: inherit;
    cursor: pointer;
  }

  .vlan-link:hover {
    background: var(--surface-2);
    text-decoration: underline;
  }

  tr.root .cidr-link {
    font-weight: 700;
  }

  .gapchip {
    min-height: 20px;
    padding: 0 8px;
    border: 1px dashed var(--ok);
    border-radius: 999px;
    background: none;
    color: var(--ok);
    font-size: 11px;
    font-family: system-ui, sans-serif;
    white-space: nowrap;
  }

  .gapchip:hover,
  .gapchip.on {
    background: color-mix(in srgb, var(--ok) 12%, transparent);
  }

  /* Cây subnet kiểu lệnh tree của Linux (1 cấp): kẻ dọc từ giữa nút ▸ của range mẹ, ├─ / └─ vào CIDR con. */
  td.subnet {
    position: relative;
  }

  .tree {
    position: absolute;
    left: 22px;
    top: 0;
    bottom: 0;
    pointer-events: none;
  }

  .tree::before {
    content: '';
    position: absolute;
    left: 0;
    top: 0;
    bottom: 0;
    border-left: 2px solid var(--tree-line);
  }

  .tree.last::before {
    bottom: 50%;
  }

  .tree::after {
    content: '';
    position: absolute;
    left: 0;
    top: 50%;
    width: 26px;
    border-top: 2px solid var(--tree-line);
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

  td.nowrap {
    white-space: nowrap;
  }

  .vz {
    display: inline-flex;
    gap: 6px;
    align-items: center;
    white-space: nowrap;
  }

  /* mã ticket: một dòng, dài thì cắt, rê chuột xem đủ */
  td.ticket {
    max-width: 12em;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  /* ghi chú dài: một dòng, rê chuột xem đủ */
  td.note {
    max-width: 26em;
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }

  tr.picked td {
    background: var(--accent-soft);
  }

  tr.viewing td {
    background: color-mix(in srgb, var(--accent) 14%, transparent);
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

  .ok {
    color: var(--ok);
  }

  tr.root td {
    font-weight: 500;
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

  .ukind {
    width: 2.4em;
    text-align: right;
  }

  /* độ rộng cố định để thanh và số thẳng cột giữa các dòng */
  .pct {
    width: 3.2em;
    text-align: right;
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
