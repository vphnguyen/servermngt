<script>
  import { netState } from './netstate.js';

  /** Chấm Network: xanh = ping OK, đỏ = ping not OK, xám = chưa ping / không có IP data. */
  let { result, hasDataIp, withText = false } = $props();
  const s = $derived(netState(result, hasDataIp));
</script>

<span class="net" title="{s.label}{s.detail ? `\n${s.detail}` : ''}">
  <span class="dot {s.state}" aria-hidden="true"></span>
  {#if withText}<span>{s.label}</span>{:else}<span class="sr-only">{s.label}</span>{/if}
</span>

<style>
  .net {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    cursor: help;
  }

  .dot {
    width: 10px;
    height: 10px;
    border-radius: 50%;
    flex: none;
    background: var(--border);
  }

  .dot.ok {
    background: var(--ok);
    box-shadow: 0 0 0 2px color-mix(in srgb, var(--ok) 25%, transparent);
  }

  .dot.down {
    background: var(--danger);
    box-shadow: 0 0 0 2px color-mix(in srgb, var(--danger) 25%, transparent);
  }

  .dot.pending {
    background: transparent;
    border: 1.5px solid var(--text-muted);
  }

  .sr-only {
    position: absolute;
    width: 1px;
    height: 1px;
    overflow: hidden;
    clip: rect(0 0 0 0);
    white-space: nowrap;
  }
</style>
