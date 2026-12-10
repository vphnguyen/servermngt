<script>
  import { onMount, untrack } from 'svelte';
  import { SvelteSet } from 'svelte/reactivity';
  import { api } from '../lib/api.js';
  import { matches, naturalCompare } from '../lib/text.js';
  import { loc } from '../lib/settings.svelte.js';
  import { autoTick, SWITCH_PAIRS, toSwitchBulkRequest } from '../lib/bulk.js';
  import BulkPanel from '../lib/bulk/BulkPanel.svelte';
  import SwitchDialog from '../lib/SwitchDialog.svelte';
  import Clusters from '../lib/switches/Clusters.svelte';
  import PlaceFilter from '../lib/PlaceFilter.svelte';
  import MultiSelect from '../lib/MultiSelect.svelte';
  import { selectedRooms } from '../lib/location.svelte.js';
  import { groupByCluster, inRooms } from '../lib/location.js';

  // q (từ #/switch?q=...): link từ trang server → điền sẵn ô tìm; nonce đổi mỗi lần bấm link.
  let { user, q = null, nonce = 0 } = $props();
  const isAdmin = $derived(user?.role === 'Quản trị');
  // Chế độ chỉnh sửa: chỉ khi bật mới hiện ô chọn từng switch để sửa một / hàng loạt.
  let editing = $state(false);
  let adding = $state(false);
  let editId = $state(null); // switch đang mở form sửa tên / vị trí / xóa
  const canBulk = $derived(isAdmin && editing);

  const SEARCH_FIELDS = ['name', 'cluster', 'portType', 'model', 'location', 'locationShort'];

  let rows = $state([]);
  let loading = $state(true);
  let error = $state('');

  let query = $state('');
  let cluster = $state([]); // cụm đang chọn, rỗng = tất cả
  // Phân loại = loại của model switch (quang, đồng…, khai báo ở Settings → Model switch). '-' = chưa khai báo.
  let kindFilter = $state([]);
  const portTypes = $derived(
    [...new Map(rows.filter((r) => r.portType).map((r) => [r.portType.toLowerCase(), r.portType])).values()].sort(naturalCompare),
  );
  const typeOf = (r) => r.portType?.toLowerCase() ?? '-';
  let tab = $state('switch'); // switch | clusters

  $effect(() => {
    if (q == null || !nonce) return;
    const text = q;
    untrack(() => {
      tab = 'switch';
      cluster = [];
      kindFilter = [];
      query = text;
    });
  });

  const selected = new SvelteSet();
  let clusterList = $state([]);
  let models = $state([]);
  let notice = $state('');
  let bulkForm = $state(emptyBulkForm());

  // Chọn đúng 1 switch: sửa trực tiếp, ô điền sẵn, không tick.
  const singleRow = $derived(selected.size === 1 ? rows.find((r) => selected.has(r.id)) ?? null : null);
  let singleInit = $state.raw(null);
  function singleForm(r) {
    const c = clusterList.find((x) => x.name === r.cluster);
    const m = models.find((x) => x.name === r.model);
    return { ...emptyBulkForm(), clusterId: c ? String(c.id) : '', modelId: m ? String(m.id) : '' };
  }
  $effect(() => {
    const r = singleRow;
    void clusterList.length;
    void models.length;
    untrack(() => {
      if (r) {
        singleInit = singleForm(r);
        bulkForm = singleForm(r);
      } else if (singleInit) {
        singleInit = null;
        bulkForm = emptyBulkForm();
      }
    });
  });

  function emptyBulkForm() {
    return { setCluster: false, clusterId: '', setModel: false, modelId: '' };
  }

  async function load() {
    try {
      rows = await api('/api/switches');
      error = '';
    } catch (err) {
      error = err.message;
    } finally {
      loading = false;
    }
  }

  onMount(() => {
    load();
    if (isAdmin) {
      api('/api/clusters').then((c) => (clusterList = c)).catch(() => {});
      api('/api/models/switches')
        .then((m) => (models = m.sort((a, b) => naturalCompare(a.name, b.name))))
        .catch(() => {});
    }
  });

  const clusters = $derived([...new Set(rows.map((r) => r.cluster).filter(Boolean))].sort(naturalCompare));
  const clusterOptions = $derived([
    ...clusters.map((c) => ({ value: c, label: `Cụm ${c}` })),
    ...(rows.some((r) => !r.cluster) ? [{ value: '', label: 'Chưa có cụm' }] : []),
  ]);
  const kindOptions = $derived([
    ...portTypes.map((t) => ({ value: t.toLowerCase(), label: `${t} (${rows.filter((r) => typeOf(r) === t.toLowerCase()).length})` })),
    ...(rows.some((r) => !r.portType) ? [{ value: '-', label: `Chưa khai báo loại (${rows.filter((r) => !r.portType).length})` }] : []),
  ]);

  const roomSet = $derived(selectedRooms());
  const visible = $derived(
    rows
      .filter((r) => inRooms(roomSet, r.room))
      .filter((r) => cluster.length === 0 || cluster.includes(r.cluster ?? ''))
      .filter((r) => kindFilter.length === 0 || kindFilter.includes(typeOf(r)))
      .filter((r) => matches(r, query, SEARCH_FIELDS))
      .sort((a, b) => naturalCompare(a.cluster, b.cluster) || naturalCompare(a.name, b.name)),
  );

  // Gom switch theo cụm (chỉ hiển thị); bấm tiêu đề cụm để thu gọn.
  const sections = $derived(groupByCluster(visible, naturalCompare));
  const collapsed = new SvelteSet();
  function toggleSection(c) {
    if (collapsed.has(c)) collapsed.delete(c);
    else collapsed.add(c);
  }
  // 8 cột dữ liệu; chế độ Chỉnh sửa thêm cột chọn + cột Sửa / Xóa.
  const colspan = $derived(canBulk ? 10 : 8);

  const allVisibleSelected = $derived(visible.length > 0 && visible.every((s) => selected.has(s.id)));

  function toggleAll(on) {
    for (const s of visible) {
      if (on) selected.add(s.id);
      else selected.delete(s.id);
    }
  }

  function toggleOne(id) {
    if (selected.has(id)) selected.delete(id);
    else selected.add(id);
  }

  async function bulkDone(res) {
    notice = `Đã áp dụng cho ${res.changed} switch`;
    selected.clear();
    bulkForm = emptyBulkForm();
    await load();
  }

  function toggleEditing() {
    editing = !editing;
    if (!editing) selected.clear();
  }

  async function added(res) {
    adding = false;
    notice = `Đã thêm switch ${res.to}`;
    await load();
  }

  async function edited() {
    editId = null;
    notice = 'Đã lưu switch';
    await load();
  }

  async function deleted(name) {
    selected.delete(editId);
    editId = null;
    notice = `Đã xóa switch ${name}`;
    await load();
  }

  function usage(s) {
    const usable = s.portsTotal - s.portsUnusable;
    return usable > 0 ? s.portsUsed / usable : 0;
  }
</script>

<div class="tabs" role="tablist" aria-label="Switch / cụm">
  <button role="tab" aria-selected={tab === 'switch'} class:active={tab === 'switch'} onclick={() => (tab = 'switch')}>Switch</button>
  <button role="tab" aria-selected={tab === 'clusters'} class:active={tab === 'clusters'} onclick={() => (tab = 'clusters')}>Cụm switch</button>
</div>

{#if tab === 'clusters'}
  <Clusters canEdit={isAdmin} onShowSwitches={(name) => ((cluster = [name]), (tab = 'switch'), load())} />
{:else}
<div class="toolbar">
  <input class="search" type="search" placeholder="Tìm tên, cụm, vị trí…" aria-label="Tìm switch" bind:value={query} />
  <PlaceFilter />
  <MultiSelect
    options={clusterOptions}
    value={cluster}
    allLabel="Tất cả cụm"
    noun="cụm"
    ariaLabel="Lọc theo cụm"
    onchange={(v) => (cluster = v)}
  />
  <MultiSelect
    options={kindOptions}
    value={kindFilter}
    allLabel="Tất cả phân loại"
    noun="phân loại"
    ariaLabel="Lọc theo phân loại"
    onchange={(v) => (kindFilter = v)}
  />
  {#if isAdmin}
    <button class="primary" onclick={() => (adding = true)}>+ Thêm switch</button>
    <button class:active={editing} aria-pressed={editing} onclick={toggleEditing}>{editing ? 'Xong' : 'Chỉnh sửa'}</button>
  {/if}
  {#if notice}<span class="ok" role="status">{notice}</span>{/if}
  <span class="count">
    {#if selected.size > 0}<b>{selected.size} đã chọn</b> ·{/if}
    {visible.length} / {rows.length} switch
  </span>
</div>

{#snippet bulkFields()}
  <div class="bf">
    {#if singleRow}<span class="tick">Cụm</span>{:else}<label class="tick"><input type="checkbox" bind:checked={bulkForm.setCluster} /> Cụm</label>{/if}
    <select disabled={!singleRow && !bulkForm.setCluster} bind:value={bulkForm.clusterId} aria-label="Cụm mới">
      <option value="">(không thuộc cụm)</option>
      {#each clusterList as c (c.id)}<option value={String(c.id)}>{c.name}</option>{/each}
    </select>
    <span class="muted small">IP của server không còn hợp lệ sẽ bị gắn cờ</span>
  </div>
  <div class="bf">
    {#if singleRow}<span class="tick">Model</span>{:else}<label class="tick"><input type="checkbox" bind:checked={bulkForm.setModel} /> Model</label>{/if}
    <select disabled={!singleRow && !bulkForm.setModel} bind:value={bulkForm.modelId} aria-label="Model mới">
      <option value="">— chọn model —</option>
      {#each models as m (m.id)}
        <option value={String(m.id)}>{m.name} ({m.ports} port × {m.memberCount} member, {m.uHeight}U)</option>
      {/each}
    </select>
    <span class="muted small">Chặn nếu khác số member, bỏ port đang có dây hoặc chồng U</span>
  </div>
{/snippet}

{#if canBulk && selected.size > 0}
  <BulkPanel
    count={selected.size}
    noun="switch"
    endpoint="/api/switches/bulk"
    single={singleRow != null}
    title={singleRow?.name ?? ''}
    buildRequest={() => toSwitchBulkRequest(selected, singleRow ? autoTick(bulkForm, singleInit, SWITCH_PAIRS) : bulkForm)}
    onDone={bulkDone}
    onClear={() => selected.clear()}
    fields={bulkFields}
  />
{/if}

{#if adding}<SwitchDialog onClose={() => (adding = false)} onDone={added} />{/if}
{#if editId != null}
  <SwitchDialog switchId={editId} onClose={() => (editId = null)} onDone={edited} onDeleted={deleted} />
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
                aria-label="Chọn tất cả switch đang hiện"
                checked={allVisibleSelected}
                onchange={(e) => toggleAll(e.currentTarget.checked)}
              />
            </th>
          {/if}
          <th>Tên</th>
          <th>Cụm</th>
          <th title="Loại của model switch (quang, đồng…)">Phân loại</th>
          <th>Model</th>
          <th>Vị trí</th>
          <th>Port đã cắm</th>
          <th class="num">Còn trống</th>
          <th class="num">Không dùng</th>
          {#if canBulk}<th class="sel"></th>{/if}
        </tr>
      </thead>
      <tbody>
        {#if loading}
          <tr><td {colspan} class="empty">Đang tải…</td></tr>
        {:else if visible.length === 0}
          <tr><td {colspan} class="empty">Không có switch nào khớp bộ lọc</td></tr>
        {:else}
          {#each sections as sec (sec.cluster)}
            {@const used = sec.items.reduce((n, s) => n + s.portsUsed, 0)}
            {@const usable = sec.items.reduce((n, s) => n + s.portsTotal - s.portsUnusable, 0)}
            <tr class="section">
              <td {colspan}>
                <button class="sec-toggle" aria-expanded={!collapsed.has(sec.cluster)} onclick={() => toggleSection(sec.cluster)}>
                  <span class="caret">{collapsed.has(sec.cluster) ? '▸' : '▾'}</span>
                  <b>{sec.cluster ? `Cụm ${sec.cluster}` : 'Chưa có cụm'}</b>
                  <span class="muted">{sec.items.length} switch · {used} / {usable} port đã cắm</span>
                </button>
              </td>
            </tr>
            {#if !collapsed.has(sec.cluster)}
            {#each sec.items as s (s.id)}
            <tr class:picked={selected.has(s.id)}>
              {#if canBulk}
                <td class="sel">
                  <input type="checkbox" aria-label="Chọn switch {s.name}" checked={selected.has(s.id)} onchange={() => toggleOne(s.id)} />
                </td>
              {/if}
              <td>
                <a class="mono name" href="#/switch/{s.id}" title="Xem lỗ cắm">{s.name}</a>
                {#if s.nameIsTemp}<span class="badge warn" title="Tên tạm, cần cập nhật">Tên tạm</span>{/if}
              </td>
              <td>{s.cluster ?? ''}</td>
              <td>{#if s.portType}<span class="badge">{s.portType}</span>{:else}<span class="muted">—</span>{/if}</td>
              <td>{s.model}</td>
              <td class="mono">
                {loc(s)}
                {#if s.memberCount > 1}<span class="badge" title="Số member">{s.memberCount} member</span>{/if}
              </td>
              <td>
                <div class="usage">
                  <div class="bar" aria-hidden="true">
                    <div class="fill" class:full={usage(s) >= 0.9} style:width="{Math.round(usage(s) * 100)}%"></div>
                  </div>
                  <span class="num">{s.portsUsed} / {s.portsTotal - s.portsUnusable}</span>
                </div>
              </td>
              <td class="num"><a href="#/switch/{s.id}" class="free">{s.portsTotal - s.portsUsed - s.portsUnusable}</a></td>
              <td class="num">{s.portsUnusable || ''}</td>
              {#if canBulk}
                <td class="sel"><button class="row-edit" title="Sửa tên, vị trí hoặc xóa switch {s.name}" onclick={() => (editId = s.id)}>Sửa / Xóa</button></td>
              {/if}
            </tr>
          {/each}
            {/if}
          {/each}
        {/if}
      </tbody>
    </table>
  </div>
{/if}
{/if}

<style>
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

  .tabs button.active {
    color: var(--accent);
    border-bottom-color: var(--accent);
  }

  tr.section td {
    background: var(--surface-2);
    padding: 6px 10px;
  }

  .sec-toggle {
    display: inline-flex;
    gap: 8px;
    align-items: baseline;
    border: none;
    background: none;
    padding: 0;
    min-height: 0;
    color: var(--text);
    cursor: pointer;
  }

  .caret {
    width: 12px;
  }

  a.name,
  a.free {
    color: var(--accent);
    text-decoration: none;
  }

  a.name:hover,
  a.free:hover {
    text-decoration: underline;
  }

  .usage {
    display: flex;
    align-items: center;
    gap: 8px;
  }

  .bar {
    width: 90px;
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

  tr.picked td {
    background: var(--accent-soft);
  }

  th.sel,
  td.sel {
    width: 1%;
    padding-right: 0;
  }

  .sel input,
  .bf input[type='checkbox'] {
    min-height: auto;
    cursor: pointer;
  }

  .ok {
    color: var(--ok);
  }

  .row-edit {
    min-height: 0;
    padding: 2px 8px;
    font-size: 12px;
    white-space: nowrap;
  }

  .bf {
    display: flex;
    flex-direction: column;
    gap: 4px;
    min-width: 200px;
  }

  .bf .tick {
    font-weight: 600;
    display: flex;
    align-items: center;
    gap: 6px;
  }

  .small {
    font-size: 12px;
  }
</style>
