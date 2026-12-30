<script>
  import IPGrid from './IPGrid.svelte';
  import RangeEditPanel from './RangeEditPanel.svelte';
  import SpaceMap from './SpaceMap.svelte';
  import SubnetOps from './SubnetOps.svelte';
  import SubnetStats from './SubnetStats.svelte';
  import VlanTag from './VlanTag.svelte';
  import { deviceText, vlanText } from './subnetView.js';

  /**
   * Panel bên phải xem / thao tác một subnet (bấm CIDR ở bảng Subnet); bảng vẫn hiện bên trái.
   * Tab: Thông tin │ IP (lưới ô IP + thống kê, chỉ subnet lá) │ Space map (subnet mẹ: `children`, bấm con → `onOpen`, bấm ô trống → `onAddBlock(cidr)`) │ Thao tác (Subnet con, Chia, Đổi mask, Xóa) │ Sửa.
   * `master`: CIDR subnet mẹ, `switches`: switch của cụm subnet gắn. `onChanged(thông báo)` sau Chia / Đổi mask / Xóa.
   */
  let { r, master = '', switches = [], children = [], canEdit = false, isAdmin = false, onClose, onSaved, onChanged, onAddChild, onOpen, onAddBlock } = $props();

  const fmtDate = (d) => d.split('-').reverse().join('/'); // YYYY-MM-DD → DD/MM/YYYY
  const pct = (n, t) => (t > 0 ? Math.round((n / t) * 100) : 0);
  const leaf = $derived(r.childCount === 0 && r.link !== 'Parent');

  const tabs = $derived(
    [
      ['info', 'Thông tin', true],
      ['ip', 'IP', leaf],
      ['map', 'Space map', !leaf],
      ['ops', 'Thao tác', canEdit || isAdmin],
      ['edit', 'Sửa', canEdit],
    ].filter((t) => t[2]),
  );
  let tab = $state('info');
  // Đổi sang subnet khác mà tab đang mở không có (VD subnet mẹ không có tab IP) → về Thông tin.
  const current = $derived(tabs.some((t) => t[0] === tab) ? tab : 'info');

  function onKey(e) {
    // Esc trong hộp thoại (thêm subnet…) hoặc khi menu thả xuống đang mở (lọc, ⋯) chỉ đóng hộp thoại / menu đó.
    if (e.key !== 'Escape' || document.querySelector('dialog[open], [aria-haspopup][aria-expanded="true"]')) return;
    onClose?.();
  }
</script>

<!-- capture: kiểm tra trước khi menu / hộp thoại tự đóng bằng Esc -->
<svelte:window onkeydowncapture={onKey} />

<aside class="drawer" aria-label="Subnet {r.cidr}">
  <header>
    <h2 class="mono">{r.cidr}</h2>
    {#if vlanText(r)}<VlanTag {r} />{/if}
    <button class="close" aria-label="Đóng" title="Đóng (Esc)" onclick={() => onClose?.()}>✕</button>
  </header>

  <div class="tabs" role="tablist" aria-label="Mục của subnet">
    {#each tabs as [k, label] (k)}
      <button role="tab" aria-selected={current === k} class:active={current === k} onclick={() => (tab = k)}>{label}</button>
    {/each}
  </div>

  <div class="body">
    {#key r.id}
      {#if current === 'info'}
        <dl class="info">
          <dt>Loại</dt><dd>{r.kind}</dd>
          <dt>VLAN</dt><dd>{#if vlanText(r)}<VlanTag {r} />{:else}—{/if}</dd>
          <dt>Zone</dt><dd><span style:display="inline-flex" style:gap="6px" style:align-items="center">{#if r.zoneDmz}<VlanTag tag="DMZ" />{/if}{r.zone ?? '—'}</span></dd>
          <dt>Master Subnet</dt><dd class="mono">{master || '—'}</dd>
          <dt>Device</dt><dd>{deviceText(r)}</dd>
          <dt>Gateway</dt><dd class="mono">{r.gateway ?? '—'}</dd>
          <dt>Trạng thái</dt><dd>{r.status ?? '—'}</dd>
          {#if leaf}
            <dt>IP đã cấp</dt>
            <dd>{r.used} / {r.usable} ({pct(r.used, r.usable)}%){#if r.warnings} · <span class="warn">⚠ {r.warnings} IP cảnh báo</span>{/if}</dd>
          {:else}
            <dt>Đã chia</dt><dd>{r.allocated} / {r.size} địa chỉ ({pct(r.allocated, r.size)}%), {r.childCount} subnet con</dd>
          {/if}
          {#if r.free?.length}<dt>Còn trống</dt><dd class="mono small">{r.free.join(' ')}</dd>{/if}
          {#if r.purpose}<dt>Mục đích</dt><dd>{r.purpose}</dd>{/if}
          <dt>Mã ticket</dt><dd>{r.ticket || '—'}</dd>
          <dt>Ngày tạo</dt><dd>{r.createdOn ? fmtDate(r.createdOn) : '—'}</dd>
          {#if r.note}<dt>Ghi chú</dt><dd class="wrap">{r.note}</dd>{/if}
          {#if switches.length}
            <dt>Switch</dt>
            <dd>{#each switches as s (s.id)}<div><a href="#/switch/{s.id}" class="mono">{s.name}</a> <span class="muted mono">{s.location}</span></div>{/each}</dd>
          {/if}
        </dl>
      {:else if current === 'ip'}
        <IPGrid rangeId={r.id} {canEdit} />
        <h3>Thống kê</h3>
        <SubnetStats rangeId={r.id} />
      {:else if current === 'map'}
        <SpaceMap {r} {children} {canEdit} {onOpen} onAdd={onAddBlock} />
      {:else if current === 'ops'}
        <!-- Cây range chỉ 1 cấp: subnet con không có subnet con. -->
        {#if canEdit && onAddChild && r.parentId == null && !r.cidr.endsWith('/32')}
          <p class="add-child">
            <button onclick={onAddChild}>+ Subnet con</button>
            <span class="muted small">Thêm subnet nằm trong {r.cidr}: điền sẵn Master Subnet, loại, Gắn với và VLAN của subnet này.</span>
          </p>
        {/if}
        <SubnetOps {r} {canEdit} {isAdmin} onDone={onChanged} />
      {:else if current === 'edit'}
        <RangeEditPanel ranges={[r]} onClear={onClose} onDone={onSaved} />
      {/if}
    {/key}
  </div>
</aside>

<style>
  .drawer {
    position: fixed;
    top: 0;
    right: 0;
    bottom: 0;
    z-index: 40;
    width: min(720px, 55vw);
    display: flex;
    flex-direction: column;
    background: var(--surface);
    color: var(--text);
    border-left: 1px solid var(--border);
    box-shadow: -12px 0 32px rgb(0 0 0 / 18%);
  }

  header {
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 14px 18px 8px;
  }

  h2 {
    margin: 0;
    font-size: 17px;
  }

  .close {
    margin-left: auto;
    border: none;
    background: none;
    font-size: 16px;
    color: var(--text-muted);
  }

  .tabs {
    display: flex;
    gap: 4px;
    padding: 0 12px;
    border-bottom: 1px solid var(--border);
  }

  .tabs button {
    border: none;
    border-bottom: 2px solid transparent;
    border-radius: 0;
    background: none;
    padding: 8px 12px;
    color: var(--text-muted);
    font-weight: 500;
  }

  .tabs button:hover {
    color: var(--text);
    background: none;
  }

  .tabs button.active {
    color: var(--accent);
    border-bottom-color: var(--accent);
  }

  .body {
    flex: 1;
    overflow: auto;
    padding: 14px 18px 24px;
  }

  .add-child {
    display: flex;
    gap: 10px;
    align-items: center;
    margin: 0 0 12px;
  }

  h3 {
    margin: 16px 0 8px;
    font-size: 14px;
  }

  .info {
    display: grid;
    grid-template-columns: max-content 1fr;
    gap: 8px 16px;
    margin: 4px 0;
  }

  dt {
    color: var(--text-muted);
    font-size: 13px;
  }

  dd {
    margin: 0;
  }

  .wrap {
    white-space: pre-wrap;
  }

  .small {
    font-size: 12px;
  }

  .warn {
    color: var(--warn);
  }

  a {
    color: var(--accent);
    text-decoration: none;
  }
</style>
