<script>
  import Modal from '../Modal.svelte';
  import RangeEditPanel from './RangeEditPanel.svelte';
  import { deviceText, vlanText } from './subnetView.js';

  /**
   * Popup xem thông tin một subnet (bấm vào CIDR ở bảng Subnet) và sửa ngay trong đó (Vận hành).
   * `master`: CIDR subnet mẹ, `switches`: switch của cụm subnet gắn (tên + tọa độ).
   */
  let { r, master = '', switches = [], canEdit = false, onClose, onSaved } = $props();

  const pct = (n, t) => (t > 0 ? Math.round((n / t) * 100) : 0);
  const leaf = $derived(r.childCount === 0 && r.link !== 'Parent');
</script>

<Modal title="Subnet {r.cidr}" wide {onClose}>
  <dl class="info">
    <dt>Loại</dt><dd>{r.kind}</dd>
    <dt>VLAN</dt><dd>{vlanText(r) || '—'}</dd>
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
    {#if r.ticket}<dt>Ticket</dt><dd>{r.ticket}</dd>{/if}
    {#if r.note}<dt>Ghi chú</dt><dd class="wrap">{r.note}</dd>{/if}
    {#if switches.length}
      <dt>Switch</dt>
      <dd>{#each switches as s (s.id)}<div><a href="#/switch/{s.id}" class="mono">{s.name}</a> <span class="muted mono">{s.location}</span></div>{/each}</dd>
    {/if}
  </dl>

  {#if canEdit}
    <RangeEditPanel ranges={[r]} onClear={onClose} onDone={onSaved} />
  {/if}
</Modal>

<style>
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
