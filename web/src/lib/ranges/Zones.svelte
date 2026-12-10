<script>
  import { onMount } from 'svelte';
  import { api } from '../api.js';
  import { matches } from '../text.js';
  import SubnetLinks from './SubnetLinks.svelte';

  /**
   * Zone: danh sách zone kèm VLAN và số IP; đánh dấu DMZ (zone mới mặc định DMZ — sau firewall).
   * Thêm / sửa / xóa: Vận hành trở lên (API kiểm lại). `onFilter(name)` mở danh sách subnet lọc theo zone.
   * ▸ mở rộng danh sách subnet của zone (`ranges`); bấm một subnet → `onOpen(r)` tìm subnet đó ở tab subnet.
   */
  let { canEdit, onFilter, ranges = [], onOpen } = $props();

  let openIds = $state(new Set());
  function toggleOpen(id) {
    const next = new Set(openIds);
    if (!next.delete(id)) next.add(id);
    openIds = next;
  }

  let zones = $state([]);
  let loading = $state(true);
  let error = $state('');
  let notice = $state('');
  let query = $state('');
  let editing = $state(null); // { id|null, name, dmz, note }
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
      ? { id: z.id, name: z.name, dmz: z.dmz, note: z.note ?? '' }
      : { id: null, name: '', dmz: true, note: '' };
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
{/snippet}

{#snippet form()}
  <tr class="editing">
    <td>
      <!-- svelte-ignore a11y_autofocus -->
      <input bind:value={editing.name} maxlength="100" placeholder="Ví dụ: DMZ-Zone-7" aria-label="Tên zone" autofocus />
    </td>
    <td colspan="2">
      <label class="tick" title="Zone nằm sau firewall"><input type="checkbox" bind:checked={editing.dmz} /> DMZ</label>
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
  {#if canEdit}<button class="primary" disabled={editing != null} onclick={() => start(null)}>+ Thêm zone</button>{/if}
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
          <th class="num">Subnet</th>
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
                  <button class="twisty" aria-expanded={openIds.has(z.id)} title="Xem danh sách subnet của zone" onclick={() => toggleOpen(z.id)}>{openIds.has(z.id) ? '▾' : '▸'}</button>
                  <b>{z.name}</b>
                  {#if z.note}<div class="muted small">{z.note}</div>{/if}
                </td>
                <td>{@render flags(z)}</td>
                <td class="wrap">
                  {#each z.vlans.slice(0, 8) as v (v)}<span class="chip">{v}</span>{/each}
                  {#if z.vlans.length > 8}<span class="muted small" title={z.vlans.slice(8).join(', ')}>+{z.vlans.length - 8}</span>{/if}
                </td>
                <td class="num">
                  {#if z.ranges}<button class="link" onclick={() => onFilter?.(z.name)} title="Xem các subnet của zone">{z.ranges}</button>{:else}0{/if}
                </td>
                <td>
                  {#if z.usable}{z.used} / {z.usable} <span class="muted small">({pct(z.used, z.usable)}%)</span>{:else if z.used}{z.used}{:else}<span class="muted">—</span>{/if}
                </td>
                <td class="actions">
                  {#if canEdit}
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
              {#if openIds.has(z.id)}<tr class="subs"><td colspan="6"><SubnetLinks subnets={ranges.filter((r) => r.zone === z.name)} {onOpen} /></td></tr>{/if}
              {#if confirming === z.id && editError}<tr><td colspan="6" class="err-row"><div role="alert">{editError}</div></td></tr>{/if}
            {/if}
          {/each}
        {/if}
      </tbody>
    </table>
  </div>
  <p class="muted small hint">
    Zone mới mặc định DMZ (sau firewall). Subnet lấy zone theo VLAN: gán VLAN vào zone ở tab VLAN. Public là thuộc tính của VLAN, không phải của zone.
  </p>
{/if}

<style>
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

  .subs td {
    background: var(--surface-2);
  }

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
