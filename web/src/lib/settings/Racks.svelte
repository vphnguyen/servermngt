<script>
  import { onMount } from 'svelte';
  import { api } from '../api.js';
  import { matches, naturalCompare } from '../text.js';
  import { parseRackNumbers } from '../racknumbers.js';
  import LocationPicker from '../LocationPicker.svelte';

  let { isAdmin } = $props();

  let racks = $state([]);
  let rooms = $state([]);
  let sites = $state([]);
  let loading = $state(true);
  let error = $state('');
  let query = $state('');
  // Bộ lọc theo phân bậc Site → Building → DC/Hall.
  let siteFilter = $state('');
  let buildingFilter = $state('');
  let roomFilter = $state(takeRoomHint());
  let notice = $state('');

  // Từ trang DC/Hall bấm số rack → lọc sẵn DC/Hall đó.
  function takeRoomHint() {
    try {
      const v = sessionStorage.getItem('rackRoom') ?? '';
      sessionStorage.removeItem('rackRoom');
      return v;
    } catch {
      return '';
    }
  }

  let editing = $state(null); // { id, code, roomId, uCount, powerLimitW }
  let confirming = $state(null);
  let saving = $state(false);
  let editError = $state('');

  // Tạo nhanh: dãy + số rack kiểu chọn trang in.
  let bulk = $state(null); // { roomId, prefix, numbers, uCount, powerLimitW }
  let bulkError = $state('');

  async function load() {
    try {
      [racks, rooms, sites] = await Promise.all([api('/api/rack-list'), api('/api/rooms'), api('/api/sites')]);
      // Lọc sẵn một DC/Hall (từ trang DC/Hall) → điền cả site, building của nó.
      const hint = rooms.find((r) => String(r.id) === roomFilter);
      if (hint) [siteFilter, buildingFilter] = [String(hint.siteId), String(hint.buildingId)];
      error = '';
    } catch (err) {
      error = err.message;
    } finally {
      loading = false;
    }
  }
  onMount(load);

  const roomById = $derived(new Map(rooms.map((r) => [r.id, r])));
  // Rack thuộc DC/Hall `room` có khớp bộ lọc Site → Building → DC/Hall không.
  function inFilter(room) {
    if (!room) return !siteFilter;
    return (
      (!siteFilter || String(room.siteId) === siteFilter) &&
      (!buildingFilter || String(room.buildingId) === buildingFilter) &&
      (!roomFilter || String(room.id) === roomFilter)
    );
  }
  // Điền Site, Building theo DC/Hall (form sửa rack / tạo nhanh).
  function placeOf(roomId) {
    const r = roomById.get(Number(roomId));
    return r ? { siteId: String(r.siteId), buildingId: String(r.buildingId), roomId: String(r.id) } : { siteId: '', buildingId: '', roomId: '' };
  }

  const rows = $derived(
    racks
      .filter((r) => inFilter(roomById.get(r.roomId)))
      .filter((r) => matches(r, query, ['code', 'room', 'building', 'site']))
      .sort((a, b) => naturalCompare(a.room, b.room) || naturalCompare(a.code, b.code)),
  );

  // Xem trước tạo nhanh.
  const preview = $derived.by(() => {
    if (!bulk) return null;
    if (!bulk.roomId) return { error: 'Chọn Site › Building › DC/Hall cho rack', items: [] };
    const { numbers, error } = parseRackNumbers(bulk.numbers);
    if (error) return { error, items: [] };
    const prefix = bulk.prefix.trim();
    if (/[\s.]/.test(prefix)) return { error: 'Dãy không được chứa khoảng trắng hoặc dấu chấm', items: [] };
    const existing = new Set(racks.filter((r) => String(r.roomId) === bulk.roomId).map((r) => r.code));
    const items = numbers.map((n) => ({ code: prefix + n, exists: existing.has(prefix + n) }));
    return { error: '', items, newCount: items.filter((i) => !i.exists).length };
  });

  function reset() {
    editError = '';
    bulkError = '';
    notice = '';
  }

  function openBulk() {
    // Theo bộ lọc đang chọn; chưa chọn đủ tới DC/Hall thì người dùng chọn tiếp (Site → Building → DC/Hall).
    bulk = {
      ...(roomFilter ? placeOf(roomFilter) : { siteId: siteFilter, buildingId: buildingFilter, roomId: '' }),
      prefix: '',
      numbers: '',
      uCount: 42,
      powerLimitW: 4500,
    };
    reset();
  }

  async function createBulk() {
    if (saving || !bulk || !preview || preview.error || preview.newCount === 0) return;
    saving = true;
    bulkError = '';
    try {
      const res = await api('/api/racks/bulk', {
        method: 'POST',
        body: {
          roomId: Number(bulk.roomId),
          prefix: bulk.prefix,
          numbers: bulk.numbers,
          uCount: Number(bulk.uCount) || 0,
          powerLimitW: Number(bulk.powerLimitW) || 0,
        },
      });
      await load();
      const room = rooms.find((r) => String(r.id) === bulk.roomId)?.code ?? '';
      notice =
        `Đã tạo ${res.created.length} rack ở ${room}` +
        (res.skipped.length ? ` — bỏ qua ${res.skipped.length} rack đã có (${res.skipped.join(', ')})` : '');
      [siteFilter, buildingFilter, roomFilter] = [bulk.siteId, bulk.buildingId, bulk.roomId];
      bulk = null;
    } catch (err) {
      bulkError = err.message;
    } finally {
      saving = false;
    }
  }

  function onBulkKey(e) {
    if (e.key === 'Escape') bulk = null;
    if (e.key === 'Enter') createBulk();
  }

  function startEdit(r) {
    editing = { id: r.id, code: r.code, ...placeOf(r.roomId), uCount: r.uCount, powerLimitW: r.powerLimitW };
    bulk = null;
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
    if (!editing.roomId) {
      editError = 'Chọn Site › Building › DC/Hall cho rack';
      return;
    }
    saving = true;
    editError = '';
    try {
      await api(`/api/racks/${editing.id}`, {
        method: 'PUT',
        body: {
          code: editing.code,
          roomId: Number(editing.roomId),
          uCount: Number(editing.uCount) || 0,
          powerLimitW: Number(editing.powerLimitW) || 0,
        },
      });
      await load();
      notice = `Đã lưu rack ${editing.code.trim()}`;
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
      await api(`/api/racks/${r.id}`, { method: 'DELETE' });
      await load();
      notice = `Đã xóa rack ${r.room}.${r.code}`;
      confirming = null;
    } catch (err) {
      editError = err.message;
    } finally {
      saving = false;
    }
  }

  const kw = (w) => (w / 1000).toLocaleString('vi-VN', { maximumFractionDigits: 2 });
</script>

<div class="toolbar">
  <input class="search" type="search" placeholder="Tìm rack, DC/Hall, building, site…" aria-label="Tìm" bind:value={query} />
  <LocationPicker {sites} {rooms} allLabel="Tất cả" bind:siteId={siteFilter} bind:buildingId={buildingFilter} bind:roomId={roomFilter} />
  {#if isAdmin}
    <button class="primary" disabled={editing != null || bulk != null || rooms.length === 0} onclick={openBulk}
      title={rooms.length === 0 ? 'Thêm DC/Hall trước' : undefined}>+ Tạo nhanh rack</button
    >
  {/if}
  {#if notice}<span class="ok" role="status">{notice}</span>{/if}
  <span class="count">
    {rows.length} / {racks.length} rack
    {#if !isAdmin}<span class="badge" title="Chỉ role Quản trị được sửa">chỉ xem</span>{/if}
  </span>
</div>

{#if bulk}
  <section class="card bulk" aria-label="Tạo nhanh rack">
    <h3>Tạo nhanh rack</h3>
    <div class="grid">
      <label>
        <span>Site › Building › DC/Hall</span>
        <LocationPicker {sites} {rooms} bind:siteId={bulk.siteId} bind:buildingId={bulk.buildingId} bind:roomId={bulk.roomId} />
      </label>
      <label>
        <span>Dãy</span>
        <!-- svelte-ignore a11y_autofocus -->
        <input class="w-prefix" maxlength="20" placeholder="VD: F" bind:value={bulk.prefix} onkeydown={onBulkKey} autofocus />
      </label>
      <label class="grow">
        <span>Số rack</span>
        <input placeholder="VD: 1,3,5 hoặc 3-10" bind:value={bulk.numbers} onkeydown={onBulkKey} />
      </label>
      <label>
        <span>Số U</span>
        <input class="w-num" type="number" min="1" max="60" bind:value={bulk.uCount} onkeydown={onBulkKey} />
      </label>
      <label>
        <span>Ngưỡng (W)</span>
        <input class="w-num" type="number" min="100" step="100" bind:value={bulk.powerLimitW} onkeydown={onBulkKey} />
      </label>
    </div>
    <p class="muted small">
      Giống chọn trang khi in: dùng dấu phẩy để liệt kê, dấu gạch cho khoảng. <code>1,3,5</code> → F1, F3, F5;
      <code>3-10</code> → F3 … F10; <code>01-05</code> giữ số 0 → F01 … F05.
    </p>
    {#if bulk.numbers.trim() && preview}
      {#if preview.error}
        <div class="err" role="alert">{preview.error}</div>
      {:else}
        <div class="preview" aria-live="polite">
          <span class="muted small">Sẽ tạo {preview.newCount} rack{#if preview.newCount < preview.items.length}, bỏ qua {preview.items.length - preview.newCount} rack đã có{/if}:</span>
          {#each preview.items as it (it.code)}
            <span class="chip" class:exists={it.exists} title={it.exists ? 'Đã có — sẽ bỏ qua' : undefined}>{it.code}</span>
          {/each}
        </div>
      {/if}
    {/if}
    {#if bulkError}<div class="err" role="alert">{bulkError}</div>{/if}
    <div class="buttons">
      <button class="primary" disabled={saving || !preview || !!preview.error || !preview.newCount} onclick={createBulk}>
        {saving ? 'Đang tạo…' : `Tạo ${preview?.newCount || ''} rack`}
      </button>
      <button disabled={saving} onclick={() => (bulk = null)}>Hủy</button>
    </div>
  </section>
{/if}

{#if error}
  <div class="error-box" role="alert">{error}</div>
{:else}
  <div class="table-wrap">
    <table>
      <thead>
        <tr>
          <th>Rack</th>
          <th>Site › Building</th>
          <th>DC/Hall</th>
          <th class="num">Số U</th>
          <th class="num" title="U cao nhất đang có thiết bị">Dùng tới U</th>
          <th class="num">Ngưỡng (kW)</th>
          <th class="num">Server</th>
          <th class="num">Switch</th>
          {#if isAdmin}<th></th>{/if}
        </tr>
      </thead>
      <tbody>
        {#if loading}
          <tr><td colspan="9" class="empty">Đang tải…</td></tr>
        {:else if rows.length === 0}
          <tr><td colspan="9" class="empty">Không có rack nào khớp</td></tr>
        {:else}
          {#each rows as r (r.id)}
            {#if editing?.id === r.id}
              <tr class="editing">
                <td>
                  <!-- svelte-ignore a11y_autofocus -->
                  <input class="w-code" aria-label="Mã rack" maxlength="32" bind:value={editing.code} onkeydown={onKey} autofocus />
                </td>
                <td colspan="2">
                  <LocationPicker {sites} {rooms} bind:siteId={editing.siteId} bind:buildingId={editing.buildingId} bind:roomId={editing.roomId} />
                </td>
                <td class="num">
                  <input class="w-num" type="number" min="1" max="60" aria-label="Số U" bind:value={editing.uCount} onkeydown={onKey} />
                </td>
                <td class="num">{r.maxUsedU || '—'}</td>
                <td class="num">
                  <input class="w-num" type="number" min="100" step="100" aria-label="Ngưỡng W" title="Ngưỡng công suất (W)"
                    bind:value={editing.powerLimitW} onkeydown={onKey} />
                </td>
                <td class="num">{r.serverCount}</td>
                <td class="num">{r.switchCount}</td>
                <td class="actions">
                  <button class="primary" disabled={saving} onclick={save}>{saving ? 'Đang lưu…' : 'Lưu'}</button>
                  <button disabled={saving} onclick={cancel}>Hủy</button>
                </td>
              </tr>
              {#if editError}<tr><td colspan="9" class="err-row"><div role="alert">{editError}</div></td></tr>{/if}
            {:else}
              {@const used = r.serverCount + r.switchCount > 0}
              <tr class:confirming={confirming === r.id}>
                <td><b>{r.code}</b></td>
                <td>{r.site} <span class="muted">›</span> {r.building}</td>
                <td>{r.room}</td>
                <td class="num">{r.uCount}</td>
                <td class="num">{r.maxUsedU || '—'}</td>
                <td class="num">{kw(r.powerLimitW)}</td>
                <td class="num">{r.serverCount}</td>
                <td class="num">{r.switchCount}</td>
                {#if isAdmin}
                  <td class="actions">
                    {#if confirming === r.id}
                      <button class="danger" disabled={saving} onclick={() => doDelete(r)}>{saving ? 'Đang xóa…' : 'Xác nhận xóa'}</button>
                      <button disabled={saving} onclick={() => ((confirming = null), (editError = ''))}>Hủy</button>
                    {:else}
                      <button onclick={() => startEdit(r)} disabled={editing != null || confirming != null}>Sửa</button>
                      <button
                        onclick={() => ((confirming = r.id), reset())}
                        disabled={editing != null || confirming != null || used}
                        title={used ? 'Rack còn thiết bị — chuyển thiết bị đi trước' : undefined}>Xóa</button
                      >
                    {/if}
                  </td>
                {/if}
              </tr>
              {#if confirming === r.id && editError}
                <tr><td colspan="9" class="err-row"><div role="alert">{editError}</div></td></tr>
              {/if}
            {/if}
          {/each}
        {/if}
      </tbody>
    </table>
  </div>
  <p class="muted small hint">
    Mã rack không trùng trong cùng DC/Hall. Chuyển rack sang DC/Hall khác thì thiết bị trong rack đi theo. Không giảm số U xuống dưới U
    đang có thiết bị; chỉ xóa được rack trống. Mọi thay đổi được ghi lịch sử.
  </p>
{/if}

<style>
  .card {
    background: var(--surface);
    border: 1px solid var(--border);
    border-radius: var(--radius);
    box-shadow: var(--shadow);
    padding: 14px 16px;
    margin-bottom: 14px;
    max-width: 900px;
  }
  h3 {
    margin: 0 0 10px;
    font-size: 15px;
  }
  .grid {
    display: flex;
    flex-wrap: wrap;
    gap: 10px 14px;
    align-items: end;
  }
  .grid label {
    display: flex;
    flex-direction: column;
    gap: 4px;
    font-size: 12px;
    color: var(--text-muted);
  }
  .grid label.grow {
    flex: 1 1 220px;
  }
  .bulk p {
    margin: 10px 0 6px;
  }
  .preview {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
    align-items: center;
    margin: 6px 0;
    max-height: 140px;
    overflow: auto;
  }
  .chip {
    padding: 2px 8px;
    border-radius: 999px;
    background: var(--accent-soft);
    color: var(--accent);
    font-size: 12px;
    font-weight: 600;
  }
  .chip.exists {
    background: var(--surface-2);
    color: var(--text-muted);
    text-decoration: line-through;
    font-weight: 400;
  }
  .buttons {
    display: flex;
    gap: 8px;
    margin-top: 10px;
  }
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
    width: 110px;
  }
  .w-prefix {
    width: 90px;
  }
  .w-num {
    width: 90px;
    text-align: right;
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
  .err {
    color: var(--danger);
    margin-top: 4px;
    font-weight: 600;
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
