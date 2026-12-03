<script>
  import { blocksOfSize } from '../ranges.js';

  /**
   * Danh sách subnet con thêm được trong một khoảng IP trống.
   * Mặc định: ít khối nhất phủ hết khoảng; chọn "/N" để liệt kê các khối cùng cỡ. Bấm một khối → thêm subnet đó.
   */
  let { gap, canEdit = false, onAdd } = $props();

  let bits = $state(0); // 0 = phủ ít khối nhất
  const minBits = $derived(Math.min(...gap.blocks.map((b) => Number(b.split('/')[1]))));
  const MAX = 64;
  const list = $derived(bits ? blocksOfSize(gap.start, gap.end, bits, MAX) : gap.blocks);
  const total = $derived(bits ? Math.floor(gap.count / 2 ** (32 - bits)) : gap.blocks.length);
</script>

<span class="gap-blocks">
  {#each list as b (b)}
    {#if canEdit}
      <button class="blk mono" title="Thêm subnet {b}" onclick={() => onAdd?.(b)}>+ {b}</button>
    {:else}
      <span class="blk mono">{b}</span>
    {/if}
  {/each}
  {#if total > list.length}<span class="muted small">… còn {total - list.length} khối</span>{/if}
  <select class="mask" bind:value={bits} aria-label="Chia khoảng trống theo mask" title="Liệt kê các subnet cùng cỡ">
    <option value={0}>Ít khối nhất</option>
    {#each Array.from({ length: Math.max(0, 31 - minBits) }, (_, i) => minBits + i) as b (b)}<option value={b}>Chia /{b}</option>{/each}
  </select>
</span>

<style>
  .gap-blocks {
    display: inline-flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 4px 6px;
  }

  .blk {
    min-height: 22px;
    padding: 0 8px;
    font-size: 12px;
    border: 1px dashed var(--ok);
    border-radius: 999px;
    background: color-mix(in srgb, var(--ok) 8%, transparent);
    color: var(--text);
  }

  button.blk {
    cursor: pointer;
  }

  button.blk:hover {
    border-style: solid;
    color: var(--ok);
  }

  .mask {
    min-height: 22px;
    padding: 0 6px;
    font-size: 12px;
  }

  .small {
    font-size: 12px;
  }
</style>
