<script>
  import { onMount, untrack } from 'svelte';
  import { api } from '../lib/api.js';
  import {
    compareValues,
    ipKey,
    loadPref,
    mergeColumns,
    moveColumn,
    nextSort,
    savePref,
    shiftColumn,
  } from '../lib/columns.js';
  import { SvelteSet } from 'svelte/reactivity';
  import { canOperate, formatPower, matches, naturalCompare } from '../lib/text.js';
  import { loc } from '../lib/settings.svelte.js';
  import NetDot from '../lib/NetDot.svelte';
  import { netState } from '../lib/netstate.js';
  import { pingOf, watchPing } from '../lib/ping.svelte.js';
  import { autoTick, compareLocation, sectionByRack, SERVER_PAIRS, serverEditForm, toServerBulkRequest } from '../lib/bulk.js';
  import ServerEditFields from '../lib/bulk/ServerEditFields.svelte';
  import BulkPanel from '../lib/bulk/BulkPanel.svelte';
  import { csvFileName, downloadText, toCSV } from '../lib/csv.js';
  import { buildTable, downloadXlsx } from '../lib/xlsx.js';
  import MultiSelect from '../lib/MultiSelect.svelte';
  import DataMenu from '../lib/import/DataMenu.svelte';
  import PlaceFilter from '../lib/PlaceFilter.svelte';
  import { selectedRooms } from '../lib/location.svelte.js';
  import { inRooms } from '../lib/location.js';
  import ImportDialog from '../lib/import/ImportDialog.svelte';
  import { importNotice } from '../lib/import/notice.js';
  import PlaceDialog from '../lib/PlaceDialog.svelte';

  let { user } = $props();
  const canEdit = $derived(canOperate(user));
  // Chế độ chỉnh sửa: chỉ khi bật mới hiện ô chọn từng server để sửa một / hàng loạt.
  let editing = $state(false);
  const canBulk = $derived(canEdit && editing);

  const SEARCH_FIELDS = ['serial', 'group', 'function', 'model', 'building', 'location', 'locationShort', 'note', 'ipText', 'switchText'];
  const PREF_COLS = 'servermngt.servers.columns';
  const PREF_SORT = 'servermngt.servers.sort';

  /** Cột của bảng, theo thứ tự mặc định. `sort` trả về khóa sắp xếp; không có → không sắp xếp được. */
  const COLUMNS = [
    { id: 'stt', label: 'STT', num: true },
    { id: 'network', label: 'Network', sort: (s) => NET_RANK[netOf(s).state] },
    { id: 'group', label: 'Nhóm', sort: (s) => s.group },
    { id: 'function', label: 'Function', sort: (s) => s.function },
    { id: 'location', label: 'Vị trí', sort: (s) => s.location, compare: compareLocation },
    { id: 'serial', label: 'Serial', sort: (s) => s.serial },
    { id: 'model', label: 'Model', sort: (s) => s.model },
    { id: 'dataPorts', label: 'Port data', sort: (s) => portKey(s.dataPorts) },
    { id: 'mgmtPorts', label: 'Port MGMT', sort: (s) => portKey(s.mgmtPorts) },
    { id: 'ip', label: 'IP', sort: (s) => ipKey(s.dataIPs[0]?.address) },
    { id: 'ipMgmt', label: 'IP MGMT', sort: (s) => ipKey(s.mgmtIPs[0]?.address) },
    { id: 'power', label: 'Công suất', num: true, sort: (s) => s.powerW },
    { id: 'note', label: 'Ghi chú', sort: (s) => s.note },
  ];
  const COL_BY_ID = new Map(COLUMNS.map((c) => [c.id, c]));

  let rows = $state([]);
  let loading = $state(true);
  let error = $state('');

  let query = $state('');
  let groupSel = $state([]); // nhóm đang chọn, rỗng = tất cả
  let status = $state('active'); // active | retired | all

  let cols = $state(mergeColumns(COLUMNS, loadPref(PREF_COLS, null)));
  let sort = $state(validSort(loadPref(PREF_SORT, null)));
  let menuOpen = $state(false);
  let dragId = $state(null);
  let dropId = $state(null);

  $effect(() => savePref(PREF_COLS, $state.snapshot(cols)));
  $effect(() => savePref(PREF_SORT, $state.snapshot(sort)));

  function validSort(s) {
    return s && COL_BY_ID.get(s.id)?.sort && (s.dir === 'asc' || s.dir === 'desc') ? s : null;
  }

  /** Vị trí switch của port đã cắm (theo cài đặt tọa độ rút gọn / kèm Building), chưa có vị trí thì tên switch. Tên switch hiện ở tooltip. */
  function switchLoc(p) {
    return loc({ location: p.switchLocation, locationShort: p.switchLocationShort, buildingName: p.switchBuildingName }) || p.switch;
  }

  /** Port đầu tiên đã cắm dây: "tên switch + port", để sắp xếp. */
  function portKey(ports) {
    const p = ports.find((x) => x.switchPort);
    return p ? `${p.switch} ${p.switchPort}` : null;
  }

  // Chọn server để đổi hàng loạt.
  const selected = new SvelteSet();
  let models = $state([]);
  let notice = $state('');
  let bulkForm = $state(emptyBulkForm());
  // Chọn đúng 1 server: sửa trực tiếp, ô điền sẵn, không tick. Nhiều server: tick trường cần đổi.
  const singleRow = $derived(selected.size === 1 ? rows.find((r) => selected.has(r.id)) ?? null : null);
  let singleInit = $state.raw(null);
  $effect(() => {
    const r = singleRow;
    untrack(() => {
      if (r) {
        singleInit = serverEditForm(r);
        bulkForm = serverEditForm(r);
      } else if (singleInit) {
        singleInit = null;
        bulkForm = emptyBulkForm();
      }
    });
  });

  function emptyBulkForm() {
    return {
      setGroup: false,
      group: '',
      setFunction: false,
      function: '',
      setNote: false,
      note: '',
      noteMode: 'replace',
      setStatus: false,
      status: 'Đang chạy',
      setModel: false,
      modelId: '',
      unplugData: false,
      unplugMgmt: false,
      deleteDataIps: false,
      deleteMgmtIps: false,
    };
  }

  onMount(() => watchPing());

  // Network: xanh ping OK, đỏ ping not OK; sắp xếp đỏ lên trước.
  const NET_RANK = { down: 0, pending: 1, ok: 2, none: 3 };
  const netOf = (s) => netState(pingOf(s.id), s.dataIPs.length > 0);

  onMount(() => {
    load();
    if (canEdit) {
      api('/api/models/servers')
        .then((m) => (models = m.sort((a, b) => naturalCompare(a.name, b.name))))
        .catch(() => {});
    }
  });

  async function load() {
    try {
      const data = await api('/api/servers');
      rows = data.map((r) => ({
        ...r,
        dataPorts: r.ports.filter((p) => p.kind !== 'Mgmt'),
        mgmtPorts: r.ports.filter((p) => p.kind === 'Mgmt'),
        dataIPs: r.ips.filter((i) => i.kind === 'Data'),
        mgmtIPs: r.ips.filter((i) => i.kind === 'Mgmt'),
        ipText: r.ips.map((i) => i.address).join(' '),
        switchText: r.ports.map((p) => `${p.switch} ${p.switchLocation} ${p.switchPort}`).join(' '),
      }));
    } catch (err) {
      error = err.message;
    } finally {
      loading = false;
    }
  }

  const groups = $derived([...new Set(rows.map((r) => r.group).filter(Boolean))].sort(naturalCompare));
  const groupOptions = $derived([
    ...groups.map((g) => ({ value: g, label: g })),
    ...(rows.some((r) => !r.group) ? [{ value: '', label: '(Chưa có nhóm)' }] : []),
  ]);
  const functions = $derived([...new Set(rows.map((r) => r.function).filter(Boolean))].sort(naturalCompare));
  const retiredCount = $derived(rows.filter((r) => r.retired).length);

  // Mặc định (và khi sắp theo Vị trí): rack theo bảng chữ cái, U từ dưới lên; tách section theo rack.
  const roomSet = $derived(selectedRooms());
  const visible = $derived.by(() => {
    const list = rows
      .filter((r) => inRooms(roomSet, r.room))
      .filter((r) => status === 'all' || (status === 'retired') === r.retired)
      .filter((r) => groupSel.length === 0 || groupSel.includes(r.group ?? ''))
      .filter((r) => matches(r, query, SEARCH_FIELDS));
    const col = sort && COL_BY_ID.get(sort.id);
    let cmp = null;
    if (col?.compare) cmp = (a, b) => (sort.dir === 'desc' ? -1 : 1) * col.compare(a, b);
    else if (col?.sort) cmp = (a, b) => compareValues(col.sort(a), col.sort(b), sort.dir);
    return list.sort((a, b) => (cmp ? cmp(a, b) : 0) || compareLocation(a, b));
  });

  const sectioned = $derived(!sort || sort.id === 'location');
  const sections = $derived(sectioned ? sectionByRack(visible) : [{ key: null, items: visible }]);
  const indexOf = $derived(new Map(visible.map((s, i) => [s.id, i])));
  const colspan = $derived(shown.length + (canBulk ? 1 : 0));

  const allVisibleSelected = $derived(visible.length > 0 && visible.every((s) => selected.has(s.id)));

  function toggleMany(list, on) {
    for (const s of list) {
      if (on) selected.add(s.id);
      else selected.delete(s.id);
    }
  }

  function toggleOne(id) {
    if (selected.has(id)) selected.delete(id);
    else selected.add(id);
  }

  function toggleEditing() {
    editing = !editing;
    if (!editing) selected.clear();
  }

  // Đang chỉnh sửa: bấm dòng để chọn / bỏ chọn; không thì mở trang chi tiết.
  function rowClick(id) {
    if (canBulk) toggleOne(id);
    else open(id);
  }

  async function bulkDone(res) {
    notice = `Đã áp dụng cho ${res.changed} server`;
    selected.clear();
    bulkForm = emptyBulkForm();
    await load();
  }

  // Xuất CSV: các server đang hiện (theo bộ lọc + thứ tự sắp xếp), đủ cột kể cả cột đang ẩn.
  const portText = (ports) =>
    ports.map((p) => (p.switchPort ? `${p.name} → ${p.switch} ${p.switchPort}` : `${p.name} (chưa cắm)`)).join(' | ');
  const CSV_COLUMNS = [
    { label: 'STT', value: (s) => indexOf.get(s.id) + 1 },
    { label: 'Serial', value: (s) => s.serial },
    { label: 'Serial tạm', value: (s) => (s.serialIsTemp ? 'Có' : '') },
    { label: 'Nhóm', value: (s) => s.group },
    { label: 'Function', value: (s) => s.function },
    { label: 'Model', value: (s) => s.model },
    { label: 'Trạng thái', value: (s) => (s.retired ? 'Thu hồi' : 'Đang lắp đặt') },
    { label: 'Building', value: (s) => s.building },
    { label: 'Network', value: (s) => netOf(s).label },
    { label: 'Vị trí', value: (s) => loc(s) },
    { label: 'DC/Hall', value: (s) => s.room },
    { label: 'Rack', value: (s) => s.rack },
    { label: 'U bắt đầu', value: (s) => s.uStart },
    { label: 'Số U', value: (s) => s.uHeight },
    { label: 'Port data', value: (s) => portText(s.dataPorts) },
    { label: 'Port MGMT', value: (s) => portText(s.mgmtPorts) },
    { label: 'IP', value: (s) => s.dataIPs.map((i) => i.address).join(' ') },
    { label: 'IP MGMT', value: (s) => s.mgmtIPs.map((i) => i.address).join(' ') },
    { label: 'IP cảnh báo', value: (s) => s.ips.filter((i) => i.warning).map((i) => i.address).join(' ') },
    { label: 'Công suất (W)', value: (s) => (s.powerW == null ? '' : Math.round(s.powerW)) },
    { label: 'Ghi chú', value: (s) => s.note },
  ];

  function exportCsv(sep) {
    downloadText(csvFileName('server'), toCSV(CSV_COLUMNS, visible, sep));
  }

  // Xuất Excel đúng như bảng đang hiện: chỉ cột đang tick, đúng thứ tự cột, đúng thứ tự dòng và dòng nhóm rack.
  const portLines = (ports, showName) =>
    ports
      .map((p) => {
        const target = p.switchPort ? `${switchLoc(p)} ${p.switchPort}` : '—';
        return showName ? `${p.name} — ${target}` : target;
      })
      .join('\n');
  const ipLines = (list) => list.map((ip) => (ip.warning ? `${ip.address} ⚠` : ip.address)).join('\n');
  const XLSX_CELL = {
    stt: (s) => indexOf.get(s.id) + 1,
    network: (s) => netOf(s).label,
    group: (s) => s.group,
    function: (s) => s.function,
    location: (s) => (s.retired ? 'Thu hồi' : loc(s)),
    serial: (s) => (s.serialIsTemp ? `${s.serial} (tạm)` : s.serial),
    model: (s) => s.model,
    dataPorts: (s) => portLines(s.dataPorts, true),
    mgmtPorts: (s) => portLines(s.mgmtPorts, false),
    ip: (s) => ipLines(s.dataIPs),
    ipMgmt: (s) => ipLines(s.mgmtIPs),
    power: (s) => (s.powerW != null ? formatPower(s.powerW) : 'chưa có'),
    note: (s) => s.note,
  };
  async function exportXlsx() {
    const secs = sections.map((sec) => ({
      key: sec.key === null ? null : sec.key ? `Rack ${sec.key} · ${sec.items.length} server` : `Chưa có vị trí (thu hồi) · ${sec.items.length} server`,
      items: sec.items,
    }));
    const table = buildTable('Server', shown, secs, (s, i) => (XLSX_CELL[shown[i].id] ?? ((x) => x[shown[i].id]))(s));
    exportError = '';
    try {
      await downloadXlsx('server', table);
    } catch (err) {
      exportError = `Xuất Excel lỗi: ${err.message}`;
    }
  }
  let exportError = $state('');

  let importing = $state(false);
  let placing = $state(null); // { mode: create | restore, server }
  async function placed(imp) {
    const p = placing;
    placing = null;
    if (p.mode === 'create') {
      location.hash = `#/server/${imp.serverId}`;
      return;
    }
    notice = `Đã khôi phục ${p.server.serial} về ${imp.to}`;
    await load();
  }
  async function imported(res) {
    notice = importNotice(res);
    await load();
  }

  const shown = $derived(cols.filter((c) => c.visible).map((c) => COL_BY_ID.get(c.id)));

  const totalPower = $derived(visible.reduce((sum, r) => sum + (r.powerW ?? 0), 0));
  const missingPower = $derived(visible.filter((r) => !r.retired && r.powerW == null).length);

  function open(id) {
    location.hash = `#/server/${id}`;
  }

  function toggleSort(col) {
    if (col.sort) sort = nextSort(sort, col.id);
  }

  function toggleVisible(id) {
    const c = cols.find((x) => x.id === id);
    if (c.visible && cols.filter((x) => x.visible).length === 1) return; // giữ ít nhất 1 cột
    c.visible = !c.visible;
  }

  function resetColumns() {
    cols = mergeColumns(COLUMNS, null);
    sort = null;
  }

  function ariaSort(col) {
    if (!sort || sort.id !== col.id) return col.sort ? 'none' : undefined;
    return sort.dir === 'asc' ? 'ascending' : 'descending';
  }

  // Kéo thả tiêu đề cột để đổi thứ tự.
  function onDragStart(e, id) {
    dragId = id;
    e.dataTransfer.effectAllowed = 'move';
    e.dataTransfer.setData('text/plain', id);
  }
  function onDragOver(e, id) {
    if (!dragId) return;
    e.preventDefault();
    dropId = id;
  }
  function onDrop(e, id) {
    e.preventDefault();
    if (dragId) cols = moveColumn(cols, dragId, id);
    dragId = dropId = null;
  }
  function onDragEnd() {
    dragId = dropId = null;
  }

  function onWindowClick(e) {
    if (menuOpen && !e.target.closest('.col-menu')) menuOpen = false;
  }
  function onWindowKey(e) {
    if (e.key === 'Escape') menuOpen = false;
  }
</script>

<svelte:window onclick={onWindowClick} onkeydown={onWindowKey} />

<div class="toolbar">
  <input
    class="search"
    type="search"
    placeholder="Tìm serial, nhóm, function, vị trí, IP, switch, ghi chú…"
    aria-label="Tìm server"
    bind:value={query}
  />
  <PlaceFilter />
  <MultiSelect
    options={groupOptions}
    value={groupSel}
    allLabel="Tất cả nhóm"
    noun="nhóm"
    ariaLabel="Lọc theo nhóm"
    onchange={(v) => (groupSel = v)}
  />
  <select bind:value={status} aria-label="Lọc theo trạng thái">
    <option value="active">Đang lắp đặt</option>
    <option value="retired">Server thu hồi ({retiredCount})</option>
    <option value="all">Tất cả</option>
  </select>

  <div class="col-menu">
    <button aria-expanded={menuOpen} aria-haspopup="true" onclick={() => (menuOpen = !menuOpen)}>
      Cột ({shown.length}/{COLUMNS.length}) ▾
    </button>
    {#if menuOpen}
      <div class="panel" role="group" aria-label="Chọn và sắp xếp cột">
        <div class="panel-hint">Tick để hiện/ẩn, dùng ↑ ↓ (hoặc kéo tiêu đề cột) để đổi thứ tự.</div>
        <ul>
          {#each cols as c, i (c.id)}
            <li>
              <label>
                <input type="checkbox" checked={c.visible} onchange={() => toggleVisible(c.id)} />
                {COL_BY_ID.get(c.id).label}
              </label>
              <span class="moves">
                <button
                  class="icon"
                  title="Lên"
                  aria-label="Đưa cột {COL_BY_ID.get(c.id).label} lên"
                  disabled={i === 0}
                  onclick={() => (cols = shiftColumn(cols, c.id, -1))}>↑</button
                >
                <button
                  class="icon"
                  title="Xuống"
                  aria-label="Đưa cột {COL_BY_ID.get(c.id).label} xuống"
                  disabled={i === cols.length - 1}
                  onclick={() => (cols = shiftColumn(cols, c.id, 1))}>↓</button
                >
              </span>
            </li>
          {/each}
        </ul>
        <button class="reset" onclick={resetColumns}>Về mặc định</button>
      </div>
    {/if}
  </div>

  {#if canEdit}
    <button class="primary" onclick={() => (placing = { mode: 'create', server: null })}>+ Thêm server</button>
    <button aria-pressed={editing} onclick={toggleEditing}>{editing ? 'Xong' : 'Chỉnh sửa'}</button>
  {/if}
  <DataMenu count={visible.length} noun="server" onCsv={exportCsv} onXlsx={exportXlsx} onImport={canEdit ? () => (importing = true) : null} />

  {#if notice}<span class="ok" role="status">{notice}</span>{/if}
  {#if exportError}<span class="err" role="alert">{exportError}</span>{/if}
  <span class="count">
    {#if selected.size > 0}<b>{selected.size} đã chọn</b> ·{/if}
    {visible.length} / {rows.length} server
    {#if totalPower > 0}
      · {formatPower(totalPower)}{missingPower > 0 ? ` (${missingPower} chưa có thông số)` : ''}
    {/if}
  </span>
</div>

{#snippet ipList(list)}
  {#each list as ip (ip.id)}
    <div class="ip">
      <span class="mono">{ip.address}</span>
      {#if ip.warning}<span class="badge warn" title={ip.warning}>⚠</span>{/if}
    </div>
  {/each}
{/snippet}

{#snippet portList(list, showName)}
  {#each list as p (p.modelPortId)}
    <div class="port-line">
      {#if showName}<span class="pname">{p.name}</span><span class="sep">—</span>{/if}
      {#if p.switchPort}
        <span class="sub" title={p.switch}>{switchLoc(p)}</span>
        <span class="mono">{p.switchPort}</span>
      {:else}
        <span class="muted" title="Chưa cắm dây">—</span>
      {/if}
    </div>
  {/each}
{/snippet}

{#snippet cell(col, s, i)}
  {#if col.id === 'stt'}
    <td class="num muted">{i + 1}</td>
  {:else if col.id === 'network'}
    <td class="net-cell"><NetDot result={pingOf(s.id)} hasDataIp={s.dataIPs.length > 0} /></td>
  {:else if col.id === 'group'}
    <td>{s.group ?? ''}</td>
  {:else if col.id === 'function'}
    <td>{s.function ?? ''}</td>
  {:else if col.id === 'location'}
    <td class="mono">
      {#if s.retired}
        <span class="badge danger">Thu hồi</span>
        {#if canEdit}<button class="mini" onclick={(e) => { e.stopPropagation(); placing = { mode: 'restore', server: s }; }}>Khôi phục…</button>{/if}
      {:else}{loc(s)}{/if}
    </td>
  {:else if col.id === 'serial'}
    <td>
      <a class="mono" href="#/server/{s.id}" onclick={(e) => e.stopPropagation()}>{s.serial}</a>
      {#if s.serialIsTemp}<span class="badge warn" title="Serial tạm, cần cập nhật serial thật">tạm</span>{/if}
    </td>
  {:else if col.id === 'model'}
    <td>{s.model}</td>
  {:else if col.id === 'dataPorts'}
    <td class="ports">{@render portList(s.dataPorts, true)}</td>
  {:else if col.id === 'mgmtPorts'}
    <td class="ports">{@render portList(s.mgmtPorts, false)}</td>
  {:else if col.id === 'ip'}
    <td>{@render ipList(s.dataIPs)}</td>
  {:else if col.id === 'ipMgmt'}
    <td>{@render ipList(s.mgmtIPs)}</td>
  {:else if col.id === 'power'}
    <td class="num">
      {#if s.powerW != null}{formatPower(s.powerW)}{:else}<span class="muted" title="Model chưa có số PSU / W / hệ số tải">chưa có</span>{/if}
    </td>
  {:else if col.id === 'note'}
    <td class="wrap">{s.note ?? ''}</td>
  {/if}
{/snippet}

{#snippet bulkFields()}
  <ServerEditFields bind:form={bulkForm} single={singleRow != null} {groups} {functions} {models} />
{/snippet}

{#if canBulk && selected.size > 0}
  <BulkPanel
    count={selected.size}
    noun="server"
    endpoint="/api/servers/bulk"
    single={singleRow != null}
    title={singleRow?.serial ?? ''}
    buildRequest={() => toServerBulkRequest(selected, singleRow ? autoTick(bulkForm, singleInit, SERVER_PAIRS) : bulkForm)}
    onDone={bulkDone}
    onClear={() => selected.clear()}
    fields={bulkFields}
  />
{/if}

{#if importing}
  <ImportDialog isAdmin={user?.role === 'Quản trị'} onClose={() => (importing = false)} onSaved={imported} />
{/if}

{#if placing}
  <PlaceDialog mode={placing.mode} server={placing.server} onClose={() => (placing = null)} onDone={placed} />
{/if}

{#if error}
  <div class="error-box" role="alert">{error}</div>
{:else}
  <div class="table-wrap">
    <table>
      <thead>
        <tr>
          {#if canBulk}
            <th class="sel">
              <input
                type="checkbox"
                aria-label="Chọn tất cả server đang hiện"
                checked={allVisibleSelected}
                onchange={(e) => toggleMany(visible, e.currentTarget.checked)}
              />
            </th>
          {/if}
          {#each shown as col (col.id)}
            <th
              class:num={col.num}
              class:sortable={col.sort}
              class:dragging={dragId === col.id}
              class:drop={dropId === col.id && dragId !== col.id}
              aria-sort={ariaSort(col)}
              draggable="true"
              ondragstart={(e) => onDragStart(e, col.id)}
              ondragover={(e) => onDragOver(e, col.id)}
              ondrop={(e) => onDrop(e, col.id)}
              ondragend={onDragEnd}
            >
              {#if col.sort}
                <button class="th-btn" onclick={() => toggleSort(col)} title="Bấm để sắp xếp">
                  {col.label}
                  <span class="arrow" class:on={sort?.id === col.id}>
                    {sort?.id === col.id ? (sort.dir === 'asc' ? '▲' : '▼') : '↕'}
                  </span>
                </button>
              {:else}
                {col.label}
              {/if}
            </th>
          {/each}
        </tr>
      </thead>
      <tbody>
        {#if loading}
          <tr><td {colspan} class="empty">Đang tải…</td></tr>
        {:else if visible.length === 0}
          <tr><td {colspan} class="empty">Không có server nào khớp bộ lọc</td></tr>
        {:else}
          {#each sections as sec (sec.key)}
            {#if sec.key !== null}
              {@const allSel = sec.items.every((s) => selected.has(s.id))}
              <tr class="section">
                <td {colspan}>
                  {#if canBulk}
                    <input
                      type="checkbox"
                      aria-label="Chọn mọi server của {sec.key || 'nhóm chưa có vị trí'}"
                      checked={allSel}
                      onchange={(e) => toggleMany(sec.items, e.currentTarget.checked)}
                    />
                  {/if}
                  <span class="sec-title mono">{sec.key ? `Rack ${sec.key}` : 'Chưa có vị trí (thu hồi)'}</span>
                  <span class="muted">· {sec.items.length} server</span>
                </td>
              </tr>
            {/if}
            {#each sec.items as s (s.id)}
              <tr class="clickable" class:picked={selected.has(s.id)} onclick={() => rowClick(s.id)}>
                {#if canBulk}
                  <td class="sel">
                    <input
                      type="checkbox"
                      aria-label="Chọn server {s.serial}"
                      checked={selected.has(s.id)}
                      onclick={(e) => e.stopPropagation()}
                      onchange={() => toggleOne(s.id)}
                    />
                  </td>
                {/if}
                {#each shown as col (col.id)}
                  {@render cell(col, s, indexOf.get(s.id))}
                {/each}
              </tr>
            {/each}
          {/each}
        {/if}
      </tbody>
    </table>
  </div>
{/if}

<style>
  button.mini {
    min-height: 24px;
    padding: 1px 8px;
    margin-left: 6px;
    font-size: 12px;
    font-family: system-ui, sans-serif;
  }

  tr.clickable {
    cursor: pointer;
  }

  tr.picked td {
    background: var(--accent-soft);
  }

  th.sel,
  td.sel {
    width: 1%;
    padding-right: 0;
  }

  td.sel input,
  th.sel input,
  tr.section input {
    min-height: auto;
    cursor: pointer;
  }

  tr.section td {
    background: var(--surface-2);
    border-top: 2px solid var(--border);
    font-weight: 600;
    padding-top: 6px;
    padding-bottom: 6px;
  }

  tr.section input {
    margin-right: 8px;
    vertical-align: middle;
  }

  .sec-title {
    color: var(--accent);
  }

  .ok {
    color: var(--ok);
  }

  .err {
    color: var(--danger);
  }

  a {
    color: var(--accent);
    text-decoration: none;
  }

  a:hover {
    text-decoration: underline;
  }

  th[draggable='true'] {
    cursor: grab;
  }

  th.dragging {
    opacity: 0.5;
  }

  th.drop {
    box-shadow: inset 3px 0 0 var(--accent);
  }

  .th-btn {
    all: unset;
    cursor: pointer;
    display: inline-flex;
    align-items: center;
    gap: 4px;
    font: inherit;
    color: inherit;
  }

  .th-btn:hover {
    color: var(--text);
  }

  .th-btn:focus-visible {
    outline: 2px solid var(--accent);
    outline-offset: 2px;
    border-radius: 3px;
  }

  .arrow {
    font-size: 10px;
    opacity: 0.45;
  }

  .arrow.on {
    opacity: 1;
    color: var(--accent);
  }

  .col-menu {
    position: relative;
  }

  .panel {
    position: absolute;
    top: calc(100% + 4px);
    left: 0;
    z-index: 10;
    width: 280px;
    background: var(--surface);
    border: 1px solid var(--border);
    border-radius: var(--radius);
    box-shadow: 0 8px 24px rgb(0 0 0 / 18%);
    padding: 10px;
  }

  .panel-hint {
    font-size: 12px;
    color: var(--text-muted);
    margin-bottom: 6px;
  }

  .panel ul {
    list-style: none;
    margin: 0;
    padding: 0;
  }

  .panel li {
    display: flex;
    align-items: center;
    justify-content: space-between;
    padding: 2px 0;
  }

  .panel label {
    display: flex;
    align-items: center;
    gap: 8px;
    cursor: pointer;
  }

  .panel input[type='checkbox'] {
    min-height: auto;
  }

  .moves {
    display: flex;
    gap: 2px;
  }

  button.icon {
    min-height: 26px;
    padding: 0 8px;
  }

  .reset {
    margin-top: 8px;
    width: 100%;
  }

  .port-line {
    display: flex;
    align-items: baseline;
    gap: 6px;
    line-height: 1.5;
  }

  .pname {
    min-width: 42px;
    font-weight: 600;
    font-size: 12px;
  }

  .sep {
    color: var(--text-muted);
  }

  td.net-cell {
    text-align: center;
    width: 1%;
  }

  .sub {
    font-size: 12px;
    color: var(--text-muted);
  }

  .sub[title] {
    cursor: help;
    font-family: ui-monospace, Consolas, monospace;
  }

  .ip {
    display: flex;
    align-items: center;
    gap: 4px;
    line-height: 1.5;
  }
</style>
