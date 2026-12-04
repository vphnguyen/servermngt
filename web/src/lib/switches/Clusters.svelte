<script>
  import { onMount } from 'svelte';
  import { api } from '../api.js';
  import { matches } from '../text.js';
  import LocationPicker from '../LocationPicker.svelte';

  /**
   * Cụm switch: tên, ghi chú, vị trí (Site › Building › DC/Hall), số switch, nơi switch đang đặt, subnet, server, IP.
   * Thêm / sửa / xóa (chỉ khi không còn switch và subnet): Quản trị.
   * Vị trí chọn theo phân bậc, chỉ lưu cấp thấp nhất; switch của cụm phải nằm trong vị trí này (server kiểm).
   * `onShowSwitches(tên)` mở danh sách switch lọc theo cụm.
   */
  let { canEdit = false, onShowSwitches } = $props();

  let rows = $state([]);
  let sites = $state([]);
  let rooms = $state([]);
  let loading = $state(true);
  let error = $state('');
  let notice = $state('');
  let query = $state('');
  let editing = $state(null); // { id|null, name, note, siteId, buildingId, roomId }
  let editError = $state('');
  let confirming = $state(0);
  let busy = $state(false);

  async function load() {
    try {
      [rows, sites, rooms] = await Promise.all([api('/api/clusters'), api('/api/sites'), api('/api/locations')]);
      error = '';
    } catch (err) {
      error = err.message;
    } finally {
      loading = false;
    }
  }
  onMount(load);

  const locText = (c) => [c.site, c.building, c.room].filter(Boolean).join(' › ');
  const shown = $derived(
    rows.filter((c) => matches({ ...c, roomText: c.rooms.join(' '), locText: locText(c) }, query, ['name', 'note', 'roomText', 'locText'])),
  );

  const str = (v) => (v == null ? '' : String(v));
  function start(c) {
    editing = c
      ? { id: c.id, name: c.name, note: c.note ?? '', siteId: str(c.siteId), buildingId: str(c.buildingId), roomId: str(c.roomId) }
      : { id: null, name: '', note: '', siteId: '', buildingId: '', roomId: '' };
    editError = '';
    notice = '';
    confirming = 0;
  }

  async function save() {
    busy = true;
    editError = '';
    const { id, name, note, siteId, buildingId, roomId } = editing;
    const num = (v) => (v ? Number(v) : null);
    try {
      await api(id ? `/api/clusters/${id}` : '/api/clusters', {
        method: id ? 'PUT' : 'POST',
        body: { name, note, siteId: num(siteId), buildingId: num(buildingId), roomId: num(roomId) },
      });
      notice = `Đã ${id ? 'lưu' : 'thêm'} cụm ${name.trim()}`;
      editing = null;
      await load();
    } catch (err) {
      editError = err.message;
    } finally {
      busy = false;
    }
  }

  async function remove(c) {
    busy = true;
    editError = '';
    try {
      await api(`/api/clusters/${c.id}`, { method: 'DELETE' });
      notice = `Đã xóa cụm ${c.name}`;
      confirming = 0;
      await load();
    } catch (err) {
      editError = err.message;
    } finally {
      busy = false;
    }
  }
</script>

{#snippet form()}
  <tr class="editing">
    <td>
      <!-- svelte-ignore a11y_autofocus -->
      <input class="name mono" bind:value={editing.name} maxlength="100" placeholder="VD: L05" aria-label="Tên cụm" autofocus />
    </td>
    <td><input class="note" bind:value={editing.note} maxlength="500" placeholder="Ghi chú: cụm dùng cho gì…" aria-label="Ghi chú" /></td>
    <td colspan="5">
      <LocationPicker {sites} {rooms} bind:siteId={editing.siteId} bind:buildingId={editing.buildingId} bind:roomId={editing.roomId} />
      <div class="muted small">Chọn tới cấp cần thiết (VD cụm MGMT trải nhiều DC/Hall thì chỉ chọn site / building). Switch của cụm phải nằm trong vị trí này.</div>
    </td>
    <td class="actions">
      <button class="primary" disabled={busy} onclick={save}>{busy ? 'Đang lưu…' : editing.id ? 'Lưu' : 'Thêm'}</button>
      <button disabled={busy} onclick={() => (editing = null)}>Hủy</button>
    </td>
  </tr>
  {#if editError}<tr><td colspan="8" class="err-row"><div role="alert">{editError}</div></td></tr>{/if}
{/snippet}

<div class="toolbar">
  <input class="search" type="search" placeholder="Tìm cụm, ghi chú, site, building, DC/Hall…" aria-label="Tìm cụm" bind:value={query} />
  {#if canEdit}<button class="primary" disabled={editing != null} onclick={() => start(null)}>+ Thêm cụm</button>{/if}
  {#if notice}<span class="ok" role="status">{notice}</span>{/if}
  <span class="count">{shown.length} / {rows.length} cụm</span>
</div>

{#if error}
  <div class="error-box" role="alert">{error}</div>
{:else}
  <div class="table-wrap">
    <table>
      <thead>
        <tr>
          <th>Cụm</th>
          <th>Ghi chú</th>
          <th>Vị trí (Site › Building › DC/Hall)</th>
          <th class="num">Switch</th>
          <th title="DC/Hall đang có switch của cụm">Switch đặt ở</th>
          <th class="num">Subnet</th>
          <th class="num">Server cắm · IP đã cấp</th>
          <th></th>
        </tr>
      </thead>
      <tbody>
        {#if editing && !editing.id}{@render form()}{/if}
        {#if loading}
          <tr><td colspan="8" class="empty">Đang tải…</td></tr>
        {:else if shown.length === 0}
          <tr><td colspan="8" class="empty">{rows.length ? 'Không có cụm nào khớp' : 'Chưa có cụm nào'}</td></tr>
        {:else}
          {#each shown as c (c.id)}
            {#if editing?.id === c.id}
              {@render form()}
            {:else}
              <tr>
                <td class="mono"><b>{c.name}</b></td>
                <td class="wrap">{c.note ?? ''}</td>
                <td>{locText(c) || '—'}</td>
                <td class="num">
                  {#if c.switchCount}<button class="link" onclick={() => onShowSwitches?.(c.name)} title="Xem switch của cụm">{c.switchCount}</button>{:else}0{/if}
                </td>
                <td class="mono">{c.rooms.join(', ') || '—'}</td>
                <td class="num">{c.subnets}</td>
                <td class="num">{c.servers} · {c.ipsUsed}</td>
                <td class="actions">
                  {#if canEdit}
                    {#if confirming === c.id}
                      <button class="danger" disabled={busy} onclick={() => remove(c)}>Xác nhận xóa</button>
                      <button onclick={() => (confirming = 0)}>Hủy</button>
                    {:else}
                      <button disabled={editing != null} onclick={() => start(c)}>Sửa</button>
                      <button
                        disabled={editing != null || c.switchCount > 0 || c.subnets > 0}
                        title={c.switchCount || c.subnets ? 'Còn switch hoặc subnet: chuyển sang cụm khác trước' : 'Xóa cụm'}
                        onclick={() => ((confirming = c.id), (editError = ''))}>Xóa</button
                      >
                    {/if}
                  {/if}
                </td>
              </tr>
              {#if confirming === c.id && editError}<tr><td colspan="8" class="err-row"><div role="alert">{editError}</div></td></tr>{/if}
            {/if}
          {/each}
        {/if}
      </tbody>
    </table>
  </div>
  <p class="muted small hint">
    Đổi tên cụm thì mọi switch và subnet của cụm theo tên mới. Đổi cụm của một switch: tab Switch → Chỉnh sửa. Đổi cụm của subnet: bấm vào subnet ở tab Subnet / Zone.
  </p>
{/if}

<style>
  .name {
    width: 140px;
  }

  .note {
    width: 100%;
  }

  .actions {
    text-align: right;
    white-space: nowrap;
  }

  .link {
    border: none;
    background: none;
    color: var(--accent);
    padding: 0;
    min-height: 0;
    text-decoration: underline;
  }

  .editing {
    background: var(--accent-soft);
  }

  .err-row {
    background: var(--danger-soft);
    color: var(--danger);
  }

  .ok {
    color: var(--ok);
  }

  .small {
    font-size: 12px;
  }

  .hint {
    margin-top: 10px;
  }

  button.danger {
    background: var(--danger);
    border-color: var(--danger);
    color: #fff;
  }
</style>
