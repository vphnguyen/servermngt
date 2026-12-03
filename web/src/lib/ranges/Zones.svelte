<script>
  import { onMount } from 'svelte';
  import { api } from '../api.js';
  import { matches } from '../text.js';

  /**
   * Zone / VLAN: danh sách zone kèm VLAN và số IP; đánh dấu DMZ / Public / Anycast.
   * Thêm / sửa / xóa chỉ Quản trị (API kiểm lại). `onFilter(name)` mở danh sách range lọc theo zone.
   */
  let { isAdmin, onFilter } = $props();

  let zones = $state([]);
  let loading = $state(true);
  let error = $state('');
  let notice = $state('');
  let query = $state('');
  let editing = $state(null); // { id|null, name, dmz, public, anycast, note }
  let editError = $state('');
  let confirming = $state(0);
  let busy = $state(false);

  async function load() {
    try {
      zones = await api('/api/zones');
      error = '';
    } catch (err) {
      error = err.message;
    } finally {
      loading = false;
    }
  }
  onMount(load);

  const shown = $derived(zones.filter((z) => matches({ ...z, vlanText: z.vlans.join(' ') }, query, ['name', 'note', 'vlanText'])));

  function start(z) {
    editing = z
      ? { id: z.id, name: z.name, dmz: z.dmz, public: z.public, anycast: z.anycast, note: z.note ?? '' }
      : { id: null, name: '', dmz: false, public: false, anycast: false, note: '' };
    editError = '';
    notice = '';
    confirming = 0;
  }

  async function save() {
    busy = true;
    editError = '';
    const { id, ...body } = editing;
    try {
      await api(id ? `/api/zones/${id}` : '/api/zones', { method: id ? 'PUT' : 'POST', body });
      notice = `Đã ${id ? 'lưu' : 'thêm'} zone ${body.name.trim()}`;
      editing = null;
      await load();
    } catch (err) {
      editError = err.message;
    } finally {
      busy = false;
    }
  }

  async function remove(z) {
    busy = true;
    editError = '';
    try {
      await api(`/api/zones/${z.id}`, { method: 'DELETE' });
      notice = `Đã xóa zone ${z.name}`;
      confirming = 0;
      await load();
    } catch (err) {
      editError = err.message;
    } finally {
      busy = false;
    }
  }

  const pct = (n, t) => (t > 0 ? Math.round((n / t) * 100) : 0);
</script>

{#snippet flags(z)}
  {#if z.dmz}<span class="badge danger" title="Vùng DMZ">DMZ</span>{/if}
  {#if z.public}<span class="badge accent" title="Zone public">Public</span>{/if}
  {#if z.anycast}<span class="badge warn" title="Zone anycast">Anycast</span>{/if}
{/snippet}

{#snippet form()}
  <tr class="editing">
    <td>
      <!-- svelte-ignore a11y_autofocus -->
      <input bind:value={editing.name} maxlength="100" placeholder="Ví dụ: DMZ-Zone-7" aria-label="Tên zone" autofocus />
    </td>
    <td colspan="2">
      <label class="tick"><input type="checkbox" bind:checked={editing.dmz} /> DMZ</label>
      <label class="tick"><input type="checkbox" bind:checked={editing.public} /> Public</label>
      <label class="tick"><input type="checkbox" bind:checked={editing.anycast} /> Anycast</label>
    </td>
    <td colspan="2"><input class="note" bind:value={editing.note} maxlength="500" placeholder="Ghi chú" aria-label="Ghi chú" /></td>
    <td class="actions">
      <button class="primary" disabled={busy} onclick={save}>{busy ? 'Đang lưu…' : editing.id ? 'Lưu' : 'Thêm'}</button>
      <button disabled={busy} onclick={() => (editing = null)}>Hủy</button>
    </td>
  </tr>
  {#if editError}<tr><td colspan="6" class="err-row"><div role="alert">{editError}</div></td></tr>{/if}
{/snippet}

<div class="toolbar">
  <input class="search" type="search" placeholder="Tìm zone, VLAN, ghi chú…" aria-label="Tìm zone" bind:value={query} />
  {#if isAdmin}<button class="primary" disabled={editing != null} onclick={() => start(null)}>+ Thêm zone</button>{/if}
  {#if notice}<span class="ok" role="status">{notice}</span>{/if}
  <span class="count">{shown.length} / {zones.length} zone</span>
</div>

{#if error}
  <div class="error-box" role="alert">{error}</div>
{:else}
  <div class="table-wrap">
    <table>
      <thead>
        <tr>
          <th>Zone</th>
          <th>Đánh dấu</th>
          <th>VLAN</th>
          <th class="num">Range</th>
          <th>IP đã cấp</th>
          <th></th>
        </tr>
      </thead>
      <tbody>
        {#if editing && !editing.id}{@render form()}{/if}
        {#if loading}
          <tr><td colspan="6" class="empty">Đang tải…</td></tr>
        {:else if shown.length === 0}
          <tr><td colspan="6" class="empty">Không có zone nào khớp</td></tr>
        {:else}
          {#each shown as z (z.id)}
            {#if editing?.id === z.id}
              {@render form()}
            {:else}
              <tr>
                <td>
                  <b>{z.name}</b>
                  {#if z.note}<div class="muted small">{z.note}</div>{/if}
                </td>
                <td>{@render flags(z)}</td>
                <td class="wrap">
                  {#each z.vlans.slice(0, 8) as v (v)}<span class="chip">{v}</span>{/each}
                  {#if z.vlans.length > 8}<span class="muted small" title={z.vlans.slice(8).join(', ')}>+{z.vlans.length - 8}</span>{/if}
                </td>
                <td class="num">
                  {#if z.ranges}<button class="link" onclick={() => onFilter?.(z.name)} title="Xem các range của zone">{z.ranges}</button>{:else}0{/if}
                </td>
                <td>
                  {#if z.usable}{z.used} / {z.usable} <span class="muted small">({pct(z.used, z.usable)}%)</span>{:else if z.used}{z.used}{:else}<span class="muted">—</span>{/if}
                </td>
                <td class="actions">
                  {#if isAdmin}
                    {#if confirming === z.id}
                      <button class="danger" disabled={busy} onclick={() => remove(z)}>Xác nhận xóa</button>
                      <button onclick={() => (confirming = 0)}>Hủy</button>
                    {:else}
                      <button disabled={editing != null} onclick={() => start(z)}>Sửa</button>
                      <button disabled={editing != null} onclick={() => ((confirming = z.id), (editError = ''))}>Xóa</button>
                    {/if}
                  {/if}
                </td>
              </tr>
              {#if confirming === z.id && editError}<tr><td colspan="6" class="err-row"><div role="alert">{editError}</div></td></tr>{/if}
            {/if}
          {/each}
        {/if}
      </tbody>
    </table>
  </div>
  <p class="muted small hint">
    DMZ, Public, Anycast đánh dấu độc lập (một zone có thể vừa DMZ vừa Public). VLAN lấy từ các range thuộc zone; gán range vào zone qua Nhập Excel (cột Zone).
  </p>
{/if}

<style>
  .tick {
    display: inline-flex;
    gap: 4px;
    align-items: center;
    margin-right: 12px;
  }

  .tick input {
    min-height: 0;
  }

  .note {
    width: 100%;
  }

  .chip {
    display: inline-block;
    padding: 0 6px;
    margin: 1px 3px 1px 0;
    border-radius: 4px;
    background: var(--surface-2);
    font-size: 12px;
  }

  .actions {
    text-align: right;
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
