<script>
  import Modal from '../Modal.svelte';
  import RangeEditPanel from './RangeEditPanel.svelte';
  import SubnetOps from './SubnetOps.svelte';
  import SubnetStats from './SubnetStats.svelte';
  import VlanTag from './VlanTag.svelte';
  import { deviceText, vlanText } from './subnetView.js';

  /**
   * Popup xem thông tin một subnet (bấm vào CIDR ở bảng Subnet) và sửa ngay trong đó (Vận hành).
   * `master`: CIDR subnet mẹ, `switches`: switch của cụm subnet gắn (tên + tọa độ).
   * Có thống kê IP (subnet lá) và thao tác Chia / Đổi mask / Xóa; `onChanged(thông báo)` sau khi thao tác xong.
   */
  let { r, master = '', switches = [], canEdit = false, isAdmin = false, onClose, onSaved, onChanged, onAddChild } = $props();

  const fmtDate = (d) => d.split('-').reverse().join('/'); // YYYY-MM-DD → DD/MM/YYYY
  const pct = (n, t) => (t > 0 ? Math.round((n / t) * 100) : 0);
  const leaf = $derived(r.childCount === 0 && r.link !== 'Parent');
</script>

<Modal title="Subnet {r.cidr}" wide {onClose}>
  <dl class="info">
    <dt>Loại</dt><dd>{r.kind}</dd>
    <dt>VLAN</dt><dd>{#if vlanText(r)}<VlanTag {r} />{:else}—{/if}</dd>
    <dt>Zone</dt><dd>{r.zone ?? '—'}</dd>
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
    {#if r.purpose}<dt>Mục đích</dt><dd>{r.purpose}</dd>{/if}
    <dt>Mã ticket</dt><dd>{r.ticket || '—'}</dd>
    <dt>Ngày tạo</dt><dd>{r.createdOn ? fmtDate(r.createdOn) : '—'}</dd>
    {#if r.note}<dt>Ghi chú</dt><dd class="wrap">{r.note}</dd>{/if}
    {#if switches.length}
      <dt>Switch</dt>
      <dd>{#each switches as s (s.id)}<div><a href="#/switch/{s.id}" class="mono">{s.name}</a> <span class="muted mono">{s.location}</span></div>{/each}</dd>
    {/if}
  </dl>

  {#if leaf}
    <h3>IP trong subnet</h3>
    <SubnetStats rangeId={r.id} />
  {/if}

  {#if canEdit || isAdmin}
    <h3>Thao tác</h3>
    <!-- Cây range chỉ 1 cấp: subnet con không có subnet con. -->
    {#if canEdit && onAddChild && r.parentId == null && !r.cidr.endsWith('/32')}
      <p class="add-child">
        <button onclick={onAddChild}>+ Subnet con</button>
        <span class="muted small">Thêm subnet nằm trong {r.cidr}: điền sẵn Master Subnet, loại, Gắn với và VLAN của subnet này.</span>
      </p>
    {/if}
    <SubnetOps {r} {canEdit} {isAdmin} onDone={onChanged} />
  {/if}

  {#if canEdit}
    <h3>Sửa thông tin</h3>
    <RangeEditPanel ranges={[r]} onClear={onClose} onDone={onSaved} />
  {/if}
</Modal>

<style>
  .add-child {
    display: flex;
    gap: 10px;
    align-items: center;
    margin: 0 0 10px;
  }

  h3 {
    margin: 16px 0 8px;
    font-size: 14px;
  }

  .info {
    display: grid;
    grid-template-columns: max-content 1fr;
    gap: 6px 16px;
    margin: 4px 0 14px;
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

  .warn {
    color: var(--warn);
  }

  a {
    color: var(--accent);
    text-decoration: none;
  }
</style>
