<script>
  import { onMount } from 'svelte';
  import { api } from '../api.js';
  import SaveResult from './SaveResult.svelte';
  import {
    editRows,
    EDIT_FIELDS,
    emptyEditForm,
    hasEdit,
    linkValue,
    LINK_ANYCAST,
    LINK_PARENT,
    LINK_UNLINKED,
    RANGE_STATUSES,
  } from './rangeForm.js';

  /**
   * Sửa một hoặc nhiều subnet đã chọn: tick trường cần đổi; tick mà để trống = xóa giá trị.
   * Chọn đúng 1 subnet thì ô được điền sẵn giá trị hiện tại. Luôn "Xem tác động" rồi mới lưu.
   */
  let { ranges, onDone, onClear } = $props();

  let clusters = $state([]);
  let zones = $state([]);
  let vlans = $state([]);
  let form = $state(emptyEditForm());
  let result = $state(null);
  let busy = $state(false);
  let error = $state('');

  onMount(() => {
    api('/api/clusters').then((c) => (clusters = c)).catch(() => {});
    api('/api/zones').then((z) => (zones = z.map((x) => x.name))).catch(() => {});
    api('/api/vlans').then((v) => (vlans = v)).catch(() => {});
  });

  // Một subnet: điền sẵn giá trị hiện tại vào các ô chưa tick.
  const single = $derived(ranges.length === 1 ? ranges[0] : null);
  $effect(() => {
    const r = single;
    if (!r) return;
    const cur = { link: linkValue(r), zone: r.zone, vlan: r.vlanNo ? String(r.vlanNo) : '', status: r.status, gateway: r.gateway, purpose: r.purpose, ticket: r.ticket, note: r.note };
    for (const [k] of EDIT_FIELDS) if (!form.set[k]) form[k] = cur[k] ?? '';
  });
  // Gateway riêng từng subnet: chọn nhiều thì không sửa gateway.
  $effect(() => {
    if (!single && form.set.gateway) form.set.gateway = false;
  });

  // Đổi danh sách chọn hoặc ô nào → kết quả xem trước không còn đúng.
  $effect(() => {
    void ranges.length;
    void JSON.stringify(form);
    result = null;
    error = '';
  });

  const canSave = $derived(result && result.ranges.errors === 0 && result.ranges.updated > 0);

  async function send(preview) {
    if (!hasEdit(form)) {
      error = 'Tick ít nhất một trường cần đổi';
      return;
    }
    busy = true;
    error = '';
    try {
      const res = await api(preview ? '/api/ranges/save/preview' : '/api/ranges/save', {
        method: 'POST',
        body: { rows: editRows(ranges, form) },
      });
      if (preview) result = res;
      else {
        form = emptyEditForm();
        onDone?.(res);
      }
    } catch (err) {
      error = err.message;
      if (err.data?.result) result = err.data.result;
    } finally {
      busy = false;
    }
  }
</script>

<section class="bulk" aria-label="Sửa subnet">
  <header>
    <strong>{single ? `Sửa subnet ${single.cidr}` : `Sửa hàng loạt ${ranges.length} subnet`}</strong>
    <span class="muted small">Tick trường cần đổi; tick mà để trống là xóa giá trị. Trường không tick giữ nguyên.</span>
    <button class="link" onclick={onClear}>Bỏ chọn</button>
  </header>
  <div class="fields">
    {#each EDIT_FIELDS as [k, label] (k)}
      <div class="bf">
        <label class="tick"><input type="checkbox" bind:checked={form.set[k]} /> {label}</label>
        {#if k === 'link'}
          <select disabled={!form.set.link} bind:value={form.link} aria-label="Gắn với mới">
            <option value="">— chọn —</option>
            <optgroup label="Cụm switch">{#each clusters as c (c.id)}<option value={c.name}>{c.name}</option>{/each}</optgroup>
            <option value={LINK_UNLINKED}>{LINK_UNLINKED}</option>
            <option value={LINK_ANYCAST}>{LINK_ANYCAST}</option>
            <option value={LINK_PARENT}>Master Subnet</option>
          </select>
        {:else if k === 'status'}
          <select disabled={!form.set.status} bind:value={form.status} aria-label="Trạng thái mới">
            <option value="">(bỏ trống)</option>
            {#each RANGE_STATUSES as s (s)}<option value={s}>{s}</option>{/each}
          </select>
        {:else if k === 'vlan'}
          <select disabled={!form.set.vlan} bind:value={form.vlan} aria-label="VLAN mới">
            <option value="">(bỏ VLAN — chỉ Anycast / Master Subnet)</option>
            {#each vlans as v (v.id)}<option value={String(v.no)}>{v.name}{v.zone ? ` · ${v.zone}` : ''}</option>{/each}
          </select>
        {:else if k === 'zone'}
          <input disabled={!form.set.zone} bind:value={form.zone} list="edit-zone-list" aria-label="Zone mới" title="Chỉ Master Subnet không có VLAN mới đặt zone riêng; subnet khác lấy zone theo VLAN" />
          <datalist id="edit-zone-list">{#each zones as z (z)}<option value={z}></option>{/each}</datalist>
        {:else if k === 'gateway' && !single}
          <span class="muted small">Chỉ sửa khi chọn đúng 1 subnet</span>
        {:else}
          <input disabled={!form.set[k]} bind:value={form[k]} aria-label="{label} mới" class:mono={k === 'gateway'} />
        {/if}
      </div>
    {/each}
    {#if form.set.link && form.link === LINK_ANYCAST}
      <p class="muted small">Anycast không có VLAN và zone: VLAN, zone của subnet sẽ được bỏ.</p>
    {/if}
    <p class="muted small">Zone của subnet lấy theo VLAN; chỉ Master Subnet không có VLAN mới đặt zone riêng.</p>
  </div>
  {#if result}<SaveResult {result} />{/if}
  {#if error}<div class="error-box" role="alert">{error}</div>{/if}
  <div class="actions">
    {#if canSave}
      <button class="primary" disabled={busy} onclick={() => send(false)}>
        {busy ? 'Đang lưu…' : `Xác nhận lưu (${result.ranges.updated} subnet)`}
      </button>
    {:else}
      <button class="primary" disabled={busy || ranges.length === 0} onclick={() => send(true)}>{busy ? 'Đang kiểm tra…' : 'Xem tác động'}</button>
    {/if}
  </div>
</section>

<style>
  .bulk {
    display: grid;
    gap: 10px;
    padding: 12px 14px;
    margin-bottom: 12px;
    border: 1px solid var(--accent);
    border-radius: var(--radius);
    background: var(--surface);
  }

  header {
    display: flex;
    flex-wrap: wrap;
    gap: 6px 12px;
    align-items: baseline;
  }

  header .link {
    margin-left: auto;
  }

  .fields {
    display: grid;
    grid-template-columns: repeat(auto-fill, minmax(280px, 1fr));
    gap: 8px 16px;
  }

  .bf {
    display: flex;
    align-items: center;
    gap: 8px;
  }

  .bf input:not([type='checkbox']),
  .bf select {
    flex: 1;
    min-width: 0;
  }

  .tick {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    min-width: 96px;
    cursor: pointer;
  }

  .tick input {
    min-height: auto;
  }

  .fields p {
    grid-column: 1 / -1;
    margin: 0;
  }

  .small {
    font-size: 12px;
  }

  .actions {
    display: flex;
    gap: 8px;
  }
</style>
