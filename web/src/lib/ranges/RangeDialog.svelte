<script>
  import { onMount, untrack } from 'svelte';
  import { api } from '../api.js';
  import Modal from '../Modal.svelte';
  import SaveResult from './SaveResult.svelte';
  import { createRow, LINK_ANYCAST, LINK_PARENT, LINK_UNLINKED, RANGE_STATUSES } from './rangeForm.js';
  import { firstHosts, freeBlocksByPrefix } from '../ranges.js';

  /**
   * Thêm một subnet. Kiểm tra giống import Excel (CIDR, Master Subnet, gateway, Anycast không có zone…).
   * `kind`: loại mặc định theo tab đang mở. `cidr`, `parent`: điền sẵn (bấm "+" ở dòng khoảng IP trống).
   */
  let { kind = 'Data', cidr = '', parent: parentCidr = '', link = '', vlan: vlanNo = '', ranges = [], onClose, onDone } = $props();

  // Hôm nay theo giờ máy người dùng, dạng YYYY-MM-DD.
  function today() {
    const d = new Date();
    return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
  }

  let clusters = $state([]);
  let zones = $state([]);
  let vlans = $state([]);
  let form = $state({
    cidr: untrack(() => cidr), parent: untrack(() => parentCidr), kind: untrack(() => kind), link: untrack(() => link), zone: '', vlan: untrack(() => vlanNo), gateway: '', status: 'Đang dùng', purpose: '', ticket: '', note: '', createdOn: today(),
  });
  let result = $state(null);
  let busy = $state(false);
  let error = $state('');

  onMount(async () => {
    try {
      const [c, z, v, g] = await Promise.all([
        api('/api/clusters'),
        api('/api/zones'),
        api('/api/vlans'),
        api('/api/settings/gateway-default').catch(() => ({ count: 0 })),
      ]);
      gwCount = g.count;
      clusters = c;
      zones = z.map((x) => x.name);
      vlans = v;
    } catch (err) {
      error = err.message;
    }
  });

  const anycast = $derived(form.link === LINK_ANYCAST);
  const parent = $derived(form.link === LINK_PARENT);
  const vlan = $derived(vlans.find((v) => String(v.no) === form.vlan) ?? null);
  // Zone: theo VLAN; chỉ Master Subnet không có VLAN mới chọn zone tự do.
  const zoneText = $derived(anycast ? 'Anycast không có zone' : vlan ? (vlan.zone ?? (vlan.public || vlan.local ? `(${vlan.public ? 'Public' : 'Local'}: không thuộc zone)` : '')) : parent ? '' : form.kind === 'Mgmt' ? '(MGMT: không bắt buộc)' : 'Theo VLAN');
  // Gateway mặc định: n IP đầu sau network (Settings → Chung), tự điền theo CIDR đến khi người dùng sửa ô Gateway.
  // Anycast (không giữ chỗ) và Master Subnet không có gateway.
  let gwCount = $state(0);
  let gwTouched = $state(false);
  $effect(() => {
    const gw = anycast || parent ? '' : firstHosts(form.cidr, gwCount).join(', ');
    if (!untrack(() => gwTouched)) form.gateway = gw;
  });

  // Anycast bỏ VLAN đã chọn.
  $effect(() => {
    if (anycast && form.vlan) form.vlan = '';
  });

  $effect(() => {
    void JSON.stringify(form);
    result = null;
    error = '';
  });

  // Gợi ý CIDR trong Master Subnet, chia theo prefix (giống phpIPAM). `ranges`: mọi subnet (dòng /api/ranges).
  const master = $derived(ranges.find((x) => x.cidr === form.parent.trim()) ?? null);
  const suggest = $derived(
    master ? freeBlocksByPrefix(master.cidr, ranges.filter((x) => x.parentId === master.id).map((x) => x.cidr)) : [],
  );
  let picked = $state('');
  function pickSuggest() {
    if (picked) form.cidr = picked;
    picked = '';
  }

  const ready = $derived(form.cidr.trim() && form.kind && form.link && (anycast || parent || form.kind === 'Mgmt' || form.vlan));
  const canSave = $derived(result && result.ranges.errors === 0 && result.ranges.created > 0);

  async function send(preview) {
    busy = true;
    error = '';
    try {
      const res = await api(preview ? '/api/ranges/save/preview' : '/api/ranges/save', { method: 'POST', body: { rows: [createRow(form)] } });
      if (preview) result = res;
      else onDone?.(res);
    } catch (err) {
      error = err.message;
      if (err.data?.result) result = err.data.result;
    } finally {
      busy = false;
    }
  }
</script>

<Modal title="Thêm subnet" width={820} {onClose}>
  <div class="form">
    <label>
      CIDR
      <!-- svelte-ignore a11y_autofocus -->
      <input bind:value={form.cidr} placeholder="10.0.12.0/24" class="mono" autofocus />
    </label>
    <label>
      Gợi ý CIDR trống
      {#if master}
        <select class="mono" bind:value={picked} onchange={pickSuggest} disabled={!suggest.length}>
          <option value="">{suggest.length ? `— chọn trong ${master.cidr} —` : `${master.cidr} đã hết chỗ trống`}</option>
          {#each suggest as s (s.bits)}
            <optgroup label="/{s.bits} · {s.total.toLocaleString('vi-VN')} khối trống">
              {#each s.blocks as b (b)}<option value={b}>{b}</option>{/each}
              {#if s.total > s.blocks.length}
                <option disabled value="">… còn {(s.total - s.blocks.length).toLocaleString('vi-VN')} khối /{s.bits} khác</option>
              {/if}
            </optgroup>
          {/each}
        </select>
      {:else}
        <span class="muted small">{form.parent.trim() ? `Không thấy Master Subnet ${form.parent.trim()}` : 'Nhập Master Subnet để có gợi ý'}</span>
      {/if}
    </label>
    <label>
      Loại
      <select bind:value={form.kind}>
        <option value="Data">Data</option>
        <option value="Mgmt">Mgmt</option>
      </select>
    </label>
    <label>
      Gắn với
      <select bind:value={form.link}>
        <option value="">— chọn —</option>
        <optgroup label="Cụm switch (cấp IP cho server)">
          {#each clusters as c (c.id)}<option value={c.name}>{c.name}</option>{/each}
        </optgroup>
        <option value={LINK_UNLINKED}>{LINK_UNLINKED}</option>
        <option value={LINK_ANYCAST}>{LINK_ANYCAST}</option>
        <option value={LINK_PARENT}>Master Subnet (chỉ chứa subnet con)</option>
      </select>
    </label>
    <label>
      Master Subnet
      <input bind:value={form.parent} placeholder="Để trống: tự chọn dải nhỏ nhất chứa nó" class="mono" />
    </label>
    <label>
      Zone
      {#if parent && !vlan}
        <input bind:value={form.zone} list="zone-list" placeholder="Chọn hoặc gõ zone mới (không bắt buộc)" />
      {:else}
        <input value={zoneText} disabled />
      {/if}
      <datalist id="zone-list">{#each zones as z (z)}<option value={z}></option>{/each}</datalist>
    </label>
    <label>
      VLAN
      <select bind:value={form.vlan} disabled={anycast}>
        <option value="">{anycast ? 'Anycast không có VLAN' : parent || form.kind === 'Mgmt' ? '(không bắt buộc)' : '— chọn VLAN —'}</option>
        {#each vlans as v (v.id)}<option value={String(v.no)}>{v.name}{v.zone ? ` · ${v.zone}` : ''}</option>{/each}
      </select>
      {#if !vlans.length}<span class="muted small">Chưa có VLAN: tạo ở tab VLAN trước</span>{/if}
    </label>
    <label
      >Gateway <input
        bind:value={form.gateway}
        oninput={() => (gwTouched = true)}
        disabled={anycast}
        placeholder={anycast ? 'Anycast không có gateway' : 'Nhiều gateway cách nhau dấu phẩy'}
        title="Nhiều gateway cách nhau dấu phẩy. Mặc định n IP đầu (Settings → Chung)"
        class="mono"
      /></label
    >
    <label>
      Trạng thái
      <select bind:value={form.status}>
        <option value="">(không ghi)</option>
        {#each RANGE_STATUSES as s (s)}<option value={s}>{s}</option>{/each}
      </select>
    </label>
    <label>Mục đích <input bind:value={form.purpose} maxlength="500" /></label>
    <label>Mã ticket <input bind:value={form.ticket} maxlength="100" placeholder="(để trống)" /></label>
    <label>Ngày tạo <input type="date" bind:value={form.createdOn} /></label>
    <label class="full">Ghi chú <input bind:value={form.note} maxlength="500" /></label>
  </div>

  {#if result}<SaveResult {result} />{/if}
  {#if error}<div class="error-box" role="alert">{error}</div>{/if}

  {#snippet footer()}
    <button onclick={onClose} disabled={busy}>Hủy</button>
    {#if canSave}
      <button class="primary" onclick={() => send(false)} disabled={busy}>{busy ? 'Đang lưu…' : 'Thêm subnet'}</button>
    {:else}
      <button class="primary" onclick={() => send(true)} disabled={busy || !ready}>{busy ? 'Đang kiểm tra…' : 'Xem tác động'}</button>
    {/if}
  {/snippet}
</Modal>

<style>
  .form {
    display: grid;
    grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
    gap: 12px 16px;
    margin: 8px 0 12px;
  }

  label {
    display: flex;
    flex-direction: column;
    gap: 4px;
    font-size: 13px;
    color: var(--text-muted);
  }

  label select,
  label input {
    width: 100%;
    min-width: 0;
    color: var(--text);
  }

  .full {
    grid-column: 1 / -1;
  }
</style>
