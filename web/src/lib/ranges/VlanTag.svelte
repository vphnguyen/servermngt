<script>
  import { splitVlan, vlanLabel } from './subnetView.js';

  /**
   * Cột VLAN: nhãn dạng badge có viền và màu (Public / Local / Anycast / nhãn tự đặt) rồi "202 ( Tên )".
   * Truyền `r` (subnet / IP: dùng r.vlan, r.link) hoặc `no` + `tag` (tab VLAN, ô Zone).
   * Với `r`: nhãn DMZ không hiện (DMZ luôn nằm ở cột Zone).
   */
  let { r = null, no = null, tag = '' } = $props();
  const v = $derived.by(() => {
    if (!r) return { name: no != null ? String(no) : '', tag };
    const s = splitVlan(r);
    return s.tag.toUpperCase() === 'DMZ' ? { ...s, tag: '' } : s;
  });
</script>

<span class="vlan">
  {#if v.tag}<span class="vtag {v.tag.toLowerCase()}" class:custom={!['public', 'local', 'dmz', 'anycast'].includes(v.tag.toLowerCase())}>{v.tag}</span>{/if}
  {#if v.name}<span class="mono">{vlanLabel(v.name)}</span>{/if}
</span>

<style>
  .vlan {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    white-space: nowrap;
  }

  .vtag {
    display: inline-block;
    padding: 0 7px;
    border: 1px solid currentColor;
    border-radius: 999px;
    font-size: 11px;
    font-weight: 600;
    line-height: 18px;
  }

  .public {
    color: var(--accent);
    background: var(--accent-soft);
  }

  .local {
    color: var(--ok);
    background: color-mix(in srgb, var(--ok) 12%, transparent);
  }

  .dmz {
    color: var(--danger);
    background: var(--danger-soft);
  }

  .anycast {
    color: var(--warn);
    background: var(--warn-soft);
  }

  .custom {
    color: var(--text-muted);
    background: var(--surface-2);
  }
</style>
