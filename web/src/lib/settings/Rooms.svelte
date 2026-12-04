<script>
  import { onMount } from 'svelte';
  import { api } from '../api.js';
  import { matches, naturalCompare } from '../text.js';
  import LocationPicker from '../LocationPicker.svelte';

  let { isAdmin } = $props();

  let rooms = $state([]);
  let sites = $state([]);
  let loading = $state(true);
  let error = $state('');
  let query = $state('');
  let siteFilter = $state('');
  let buildingFilter = $state('');
  let notice = $state('');

  // Dòng đang sửa: { id: number | 'new', code, kind, siteId, buildingId } — chọn Site rồi Building (phân bậc)
  let editing = $state(null);
  let confirming = $state(null); // id đang chờ xác nhận xóa
  let saving = $state(false);
  let editError = $state('');

  async function load() {
    try {
      [rooms, sites] = await Promise.all([api('/api/rooms'), api('/api/sites')]);
      error = '';
    } catch (err) {
      error = err.message;
    } finally {
      loading = false;
    }
  }
  onMount(load);

  const buildingCount = $derived(sites.reduce((n, s) => n + s.buildings.length, 0));

  const rows = $derived(
    rooms
      .filter((r) => (!siteFilter || String(r.siteId) === siteFilter) && (!buildingFilter || String(r.buildingId) === buildingFilter))
      .filter((r) => matches(r, query, ['code', 'kind', 'building', 'site']))
      .sort((a, b) => naturalCompare(a.site, b.site) || naturalCompare(a.building, b.building) || naturalCompare(a.code, b.code)),
  );

  function reset() {
    editError = '';
    notice = '';
  }
  function startNew() {
    // Theo bộ lọc đang chọn (Site → Building), không tự đoán building.
    editing = { id: 'new', code: '', kind: 'DC', siteId: siteFilter, buildingId: buildingFilter };
    reset();
  }
  function startEdit(r) {
    editing = { id: r.id, code: r.code, kind: r.kind, siteId: String(r.siteId), buildingId: String(r.buildingId) };
    reset();
  }
  function cancel() {
    editing = null;
    editError = '';
  }
  function onKey(e) {
    if (e.key === 'Escape') cancel();
    if (e.key === 'Enter') save();
  }

  async function save() {
    if (saving || !editing) return;
    saving = true;
    editError = '';
    if (!editing.buildingId) {
      editError = "Chọn Site rồi Building cho DC/Hall";
      saving = false;
      return;
    }
    const body = { code: editing.code, kind: editing.kind, buildingId: Number(editing.buildingId) };
    const isNew = editing.id === 'new';
    try {
      await api(isNew ? '/api/rooms' : `/api/rooms/${editing.id}`, { method: isNew ? 'POST' : 'PUT', body });
      await load();
      notice = `Đã ${isNew ? 'thêm' : 'lưu'} ${body.kind} ${body.code.trim()}`;
      editing = null;
    } catch (err) {
      editError = err.message;
    } finally {
      saving = false;
    }
  }

  async function doDelete(r) {
    saving = true;
    editError = '';
    try {
      await api(`/api/rooms/${r.id}`, { method: 'DELETE' });
      await load();
      notice = `Đã xóa ${r.kind} ${r.code}`;
      confirming = null;
    } catch (err) {
      editError = err.message;
    } finally {
      saving = false;
    }
  }
</script>

{#snippet editCells()}
  <td>
    <!-- svelte-ignore a11y_autofocus -->
    <input class="w-code" aria-label="Mã DC/Hall" maxlength="32" placeholder="VD: L03_01" bind:value={editing.code} onkeydown={onKey} autofocus />
  </td>
  <td>
    <select bind:value={editing.kind} aria-label="Loại">
      <option value="DC">DC</option>
      <option value="Hall">Hall</option>
    </select>
  </td>
  <td colspan="2">
    <LocationPicker {sites} rooms={[]} depth={2} bind:siteId={editing.siteId} bind:buildingId={editing.buildingId} />
  </td>
{/snippet}

{#snippet editActions(label)}
  <td class="actions">
    <button class="primary" disabled={saving} onclick={save}>{saving ? 'Đang lưu…' : label}</button>
    <button disabled={saving} onclick={cancel}>Hủy</button>
  </td>
{/snippet}

<div class="toolbar">
  <input class="search" type="search" placeholder="Tìm DC/Hall, building, site…" aria-label="Tìm" bind:value={query} />
  <LocationPicker {sites} rooms={[]} depth={2} allLabel="Tất cả" bind:siteId={siteFilter} bind:buildingId={buildingFilter} />
  {#if isAdmin}
    <button class="primary" disabled={editing != null || buildingCount === 0} onclick={startNew}>+ Thêm DC/Hall</button>
  {/if}
  {#if notice}<span class="ok" role="status">{notice}</span>{/if}
  <span class="count">
    {rows.length} / {rooms.length} DC/Hall
    {#if !isAdmin}<span class="badge" title="Chỉ role Quản trị được sửa">chỉ xem</span>{/if}
  </span>
</div>

{#if error}
  <div class="error-box" role="alert">{error}</div>
{:else}
  <div class="table-wrap">
    <table>
      <thead>
        <tr>
          <th>Mã</th>
          <th>Loại</th>
          <th>Site</th>
          <th>Building</th>
          <th class="num">Rack</th>
          <th class="num">Server</th>
          {#if isAdmin}<th></th>{/if}
        </tr>
      </thead>
      <tbody>
        {#if editing?.id === 'new'}
          <tr class="editing">
            {@render editCells()}
            <td colspan="2" class="muted">DC/Hall mới</td>
            {@render editActions('Thêm')}
          </tr>
          {#if editError}<tr><td colspan="7" class="err-row"><div role="alert">{editError}</div></td></tr>{/if}
        {/if}
        {#if loading}
          <tr><td colspan="7" class="empty">Đang tải…</td></tr>
        {:else if rows.length === 0}
          <tr><td colspan="7" class="empty">Không có DC/Hall nào khớp</td></tr>
        {:else}
          {#each rows as r (r.id)}
            {#if editing?.id === r.id}
              <tr class="editing">
                {@render editCells()}
                <td class="num">{r.rackCount}</td>
                <td class="num">{r.serverCount}</td>
                {@render editActions('Lưu')}
              </tr>
              {#if editError}<tr><td colspan="7" class="err-row"><div role="alert">{editError}</div></td></tr>{/if}
            {:else}
              <tr class:confirming={confirming === r.id}>
                <td><b>{r.code}</b></td>
                <td>{r.kind}</td>
                <td>{r.site}</td>
                <td>{r.building}</td>
                <td class="num"><a href="#/settings/racks" onclick={() => sessionStorage.setItem('rackRoom', String(r.id))}>{r.rackCount}</a></td>
                <td class="num">{r.serverCount}</td>
                {#if isAdmin}
                  <td class="actions">
                    {#if confirming === r.id}
                      <button class="danger" disabled={saving} onclick={() => doDelete(r)}>{saving ? 'Đang xóa…' : 'Xác nhận xóa'}</button>
                      <button disabled={saving} onclick={() => ((confirming = null), (editError = ''))}>Hủy</button>
                    {:else}
                      <button onclick={() => startEdit(r)} disabled={editing != null || confirming != null}>Sửa</button>
                      <button
                        onclick={() => ((confirming = r.id), reset())}
                        disabled={editing != null || confirming != null || r.rackCount > 0}
                        title={r.rackCount > 0 ? 'Còn rack — xóa hoặc chuyển rack trước' : undefined}>Xóa</button
                      >
                    {/if}
                  </td>
                {/if}
              </tr>
              {#if confirming === r.id && editError}
                <tr><td colspan="7" class="err-row"><div role="alert">{editError}</div></td></tr>
              {/if}
            {/if}
          {/each}
        {/if}
      </tbody>
    </table>
  </div>
  <p class="muted small hint">
    Mã DC/Hall (ví dụ <code>L03_01</code>) không trùng trong toàn hệ thống, không có khoảng trắng hay dấu chấm. Đổi building thì rack và
    server bên trong đi theo. Chỉ xóa được DC/Hall không còn rack. Mọi thay đổi được ghi lịch sử.
  </p>
{/if}

<style>
  td.actions {
    width: 1%;
    text-align: right;
  }
  td.actions button + button {
    margin-left: 6px;
  }
  tr.editing td {
    background: var(--accent-soft);
    padding-top: 5px;
    padding-bottom: 5px;
  }
  tr.confirming td {
    background: var(--danger-soft);
  }
  .w-code {
    width: 160px;
  }
  .count {
    display: inline-flex;
    gap: 8px;
    align-items: center;
  }
  .small {
    font-size: 12px;
  }
  .hint {
    margin: 8px 2px 0;
  }
  .ok {
    color: var(--ok);
  }
  .err-row {
    color: var(--danger);
    background: var(--danger-soft);
  }
  button.danger {
    background: var(--danger);
    border-color: var(--danger);
    color: #fff;
  }
</style>
