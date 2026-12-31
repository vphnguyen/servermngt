<script>
  import { onMount, tick, untrack } from 'svelte';
  import { api } from '../api.js';
  import { matches, naturalCompare } from '../text.js';
  import VlanTag from './VlanTag.svelte';
  import SubnetLinks from './SubnetLinks.svelte';

  /**
   * Danh mục VLAN: số 1–4094 duy nhất; Public / Local (zone tùy chọn, Public không dùng zone DMZ), hoặc thuộc một zone.
   * Subnet thuộc VLAN lấy zone theo VLAN. Thêm / sửa / xóa: Vận hành trở lên.
   * `onFilter(no)` mở danh sách subnet lọc theo VLAN.
   * ▸ mở rộng danh sách subnet của VLAN (`ranges`); bấm một subnet → `onOpen(r)` tìm subnet đó ở tab subnet.
   * `focus`: số VLAN (bấm từ cột VLAN của tab subnet) → mở rộng, cuộn tới và tô sáng dòng đó.
   */
  let { canEdit, onFilter, ranges = [], onOpen, focus = 0 } = $props();

  let focusId = $state(0);
  $effect(() => {
    if (!focus || loading) return;
    const v = vlans.find((x) => x.no === focus);
    if (!v) return;
    untrack(() => {
      query = '';
      focusId = v.id;
      openIds = new Set([...openIds, v.id]);
    });
    tick().then(() => document.getElementById(`vlan-row-${v.id}`)?.scrollIntoView({ block: 'center' }));
  });

  let openIds = $state(new Set());
  function toggleOpen(id) {
    const next = new Set(openIds);
    if (!next.delete(id)) next.add(id);
    openIds = next;
  }

  let vlans = $state([]);
  let zones = $state([]);
  let loading = $state(true);
  let error = $state('');
  let notice = $state('');
  let query = $state('');
  let editing = $state(null); // { id|null, no, public, zoneId, note }
  let editError = $state('');
  let confirming = $state(0);
  let busy = $state(false);

  async function load() {
    try {
      const [v, z] = await Promise.all([api('/api/vlans'), api('/api/zones')]);
      vlans = v;
      zones = z.sort((a, b) => naturalCompare(a.name, b.name));
      error = '';
    } catch (err) {
      error = err.message;
    } finally {
      loading = false;
    }
  }
  onMount(load);

  const shown = $derived(vlans.filter((v) => matches({ ...v, noText: String(v.no) }, query, ['name', 'title', 'zone', 'tag', 'note', 'noText'])));

  function start(v) {
    editing = v
      ? { id: v.id, no: String(v.no), title: v.title ?? '', type: v.public ? 'public' : v.local ? 'local' : 'zone', zoneId: v.zoneId ? String(v.zoneId) : '', label: v.label ?? '', note: v.note ?? '' }
      : { id: null, no: '', title: '', type: 'public', zoneId: '', label: '', note: '' };
    editError = '';
    notice = '';
    confirming = 0;
  }

  async function save() {
    busy = true;
    editError = '';
    const { id } = editing;
    const body = {
      no: Number(editing.no),
      title: editing.title,
      public: editing.type === 'public',
      local: editing.type === 'local',
      zoneId: editing.zoneId ? Number(editing.zoneId) : null,
      label: labelFree ? editing.label : '',
      note: editing.note,
    };
    try {
      await api(id ? `/api/vlans/${id}` : '/api/vlans', { method: id ? 'PUT' : 'POST', body });
      notice = `Đã ${id ? 'lưu' : 'thêm'} VLAN ${body.no}(${body.title.trim()})`;
      editing = null;
      await load();
    } catch (err) {
      editError = err.message;
    } finally {
      busy = false;
    }
  }

  async function remove(v) {
    busy = true;
    editError = '';
    try {
      await api(`/api/vlans/${v.id}`, { method: 'DELETE' });
      notice = `Đã xóa VLAN ${v.no}(${v.title})`;
      confirming = 0;
      await load();
    } catch (err) {
      editError = err.message;
    } finally {
      busy = false;
    }
  }

  const pct = (n, t) => (t > 0 ? Math.round((n / t) * 100) : 0);

  // Public không thuộc zone DMZ được: ẩn zone DMZ khỏi danh sách, đang chọn zone DMZ thì bỏ chọn.
  const zoneChoices = $derived(editing?.type === 'public' ? zones.filter((z) => !z.dmz) : zones);
  function setType(type) {
    editing.type = type;
    if (type === 'public' && zones.find((z) => String(z.id) === editing.zoneId)?.dmz) editing.zoneId = '';
  }

  // Nhãn tự suy ra: Public (tick Public), Local, DMZ (zone DMZ). Chỉ VLAN thường thuộc zone không DMZ mới đặt nhãn tay.
  const editZone = $derived(editing?.type === 'zone' ? zones.find((z) => String(z.id) === editing.zoneId) : null);
  const autoTag = $derived(!editing ? '' : editing.type === 'public' ? 'Public' : editing.type === 'local' ? 'Local' : editZone?.dmz ? 'DMZ' : '');
  const labelFree = $derived(editing?.type === 'zone' && editZone != null && !editZone.dmz);
</script>

{#snippet form()}
  <tr class="editing">
    <td>
      <!-- svelte-ignore a11y_autofocus -->
      <input class="no mono" type="number" min="1" max="4094" bind:value={editing.no} placeholder="1–4094" aria-label="Số VLAN" autofocus />
      <input class="title-in" bind:value={editing.title} maxlength="60" placeholder="Tên VLAN (bắt buộc)" aria-label="Tên VLAN" />
    </td>
    <td>
      {#if labelFree}
        <input class="label-in" bind:value={editing.label} maxlength="50" placeholder="Nhãn tự đặt" aria-label="Nhãn VLAN" />
      {:else}
        <span class="muted" title="Nhãn tự suy ra">{autoTag || '— chọn zone —'}</span>
      {/if}
    </td>
    <td>
      <!-- Public hoặc Local: chỉ chọn 1 trong 2, zone tùy chọn (Public không chọn được zone DMZ).
           Bỏ chọn cả hai: bắt buộc chọn zone. -->
      <label class="tick" title="Public: zone tùy chọn, không dùng zone DMZ">
        <input type="checkbox" checked={editing.type === 'public'} onchange={(e) => setType(e.currentTarget.checked ? 'public' : 'zone')} /> Public
      </label>
      <label class="tick" title="Local (mạng nội bộ): zone tùy chọn">
        <input type="checkbox" checked={editing.type === 'local'} onchange={(e) => setType(e.currentTarget.checked ? 'local' : 'zone')} /> Local
      </label>
      <select bind:value={editing.zoneId} aria-label="Zone">
        <option value="">{editing.type === 'zone' ? '— chọn zone —' : '(không thuộc zone)'}</option>
        {#each zoneChoices as z (z.id)}<option value={String(z.id)}>{z.name}{z.dmz ? ' · DMZ' : ''}</option>{/each}
      </select>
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
  <input class="search" type="search" placeholder="Tìm số / tên VLAN, zone, ghi chú…" aria-label="Tìm VLAN" bind:value={query} />
  {#if canEdit}<button class="primary" disabled={editing != null} onclick={() => start(null)}>+ Thêm VLAN</button>{/if}
  {#if notice}<span class="ok" role="status">{notice}</span>{/if}
  <span class="count">{shown.length} / {vlans.length} VLAN</span>
</div>

{#if error}
  <div class="error-box" role="alert">{error}</div>
{:else}
  <div class="table-wrap">
    <table>
      <thead>
        <tr>
          <th>VLAN</th>
          <th>Nhãn</th>
          <th>Zone</th>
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
          <tr><td colspan="6" class="empty">{vlans.length ? 'Không có VLAN nào khớp' : 'Chưa có VLAN nào'}</td></tr>
        {:else}
          {#each shown as v (v.id)}
            {#if editing?.id === v.id}
              {@render form()}
            {:else}
              <tr id="vlan-row-{v.id}" class:focused={focusId === v.id}>
                <td class="mono">
                  <button class="twisty" aria-expanded={openIds.has(v.id)} title="Xem danh sách subnet của VLAN" onclick={() => toggleOpen(v.id)}>{openIds.has(v.id) ? '▾' : '▸'}</button>
                  <!-- VLAN luôn hiện dạng <số>(<tên>) (quyết định 2026-12-29). -->
                  <b>{v.no}({v.title})</b>
                </td>
                <td>
                  {#if v.tag}<VlanTag tag={v.tag} />{:else}<span class="muted">—</span>{/if}
                  {#if v.note}<div class="muted small">{v.note}</div>{/if}
                </td>
                <td>{#if v.zone}{v.zone}{:else}<span class="muted">—</span>{/if}</td>
                <td class="num">
                  {#if v.subnets}<button class="link" onclick={() => onFilter?.(v.no)} title="Xem các subnet của VLAN">{v.subnets}</button>{:else}0{/if}
                </td>
                <td>
                  {#if v.usable}{v.used} / {v.usable} <span class="muted small">({pct(v.used, v.usable)}%)</span>{:else if v.used}{v.used}{:else}<span class="muted">—</span>{/if}
                </td>
                <td class="actions">
                  {#if canEdit}
                    {#if confirming === v.id}
                      <button class="danger" disabled={busy} onclick={() => remove(v)}>Xác nhận xóa</button>
                      <button onclick={() => (confirming = 0)}>Hủy</button>
                    {:else}
                      <button disabled={editing != null} onclick={() => start(v)}>Sửa</button>
                      <button disabled={editing != null} onclick={() => ((confirming = v.id), (editError = ''))}>Xóa</button>
                    {/if}
                  {/if}
                </td>
              </tr>
              {#if openIds.has(v.id)}<tr class="subs"><td colspan="6"><SubnetLinks subnets={ranges.filter((r) => r.vlanId === v.id)} {onOpen} /></td></tr>{/if}
              {#if confirming === v.id && editError}<tr><td colspan="6" class="err-row"><div role="alert">{editError}</div></td></tr>{/if}
            {/if}
          {/each}
        {/if}
      </tbody>
    </table>
  </div>
  <p class="muted small hint">
    VLAN là Public, Local hoặc thuộc một zone. Public / Local được chọn zone (không bắt buộc); Public không chọn được zone DMZ. Subnet chọn VLAN thì zone của subnet lấy theo VLAN; đổi zone của VLAN thì mọi subnet của nó đổi theo.
    Anycast không có VLAN; Master Subnet không bắt buộc VLAN.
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

  tr.focused td {
    background: var(--accent-soft);
  }

  .tick {
    display: inline-flex;
    gap: 4px;
    align-items: center;
    margin-right: 10px;
    cursor: pointer;
  }

  .tick input {
    min-height: 0;
  }

  .no {
    width: 90px;
  }

  .title-in {
    width: 180px;
    margin-left: 6px;
  }

  .label-in {
    width: 130px;
  }

  .note {
    width: 100%;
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
