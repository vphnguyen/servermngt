<script>
  import { splitVlan } from './subnetView.js';

  /**
   * Cột VLAN: "vlan-202" + nhãn dạng badge có viền và màu (Public / Local / DMZ / Anycast / nhãn tự đặt).
   * Truyền `r` (subnet: dùng r.vlan, r.link) hoặc `no` + `tag` (tab VLAN).
   */
  let { r = null, no = null, tag = '' } = $props();
  const v = $derived(r ? splitVlan(r) : { name: no != null ? `vlan-${no}` : '', tag });
</script>

<span class="vlan">
  {#if v.name}<span class="mono">{v.name}</span>{/if}
  {#if v.tag}<span class="vtag {v.tag.toLowerCase()}" class:custom={!['public', 'local', 'dmz', 'anycast'].includes(v.tag.toLowerCase())}>{v.tag}</span>{/if}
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
