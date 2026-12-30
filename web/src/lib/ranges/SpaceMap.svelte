<script>
  import { spaceLevels, spaceMap } from '../ranges.js';
  import VlanTag from './VlanTag.svelte';

  /**
   * Space map của subnet mẹ (giống phpIPAM): lưới tối đa 256 ô phủ toàn bộ địa chỉ của `r`,
   * tô màu theo subnet con (`children`), ô trống viền xanh.
   * Bấm ô subnet con → `onOpen(con)`; bấm ô trống (Vận hành) → `onAdd(cidr)` thêm khối trống lớn nhất chứa ô đó.
   */
  let { r, children = [], canEdit = false, onOpen, onAdd } = $props();

  const COLORS = ['#3b82f6', '#8b5cf6', '#0891b2', '#db2777', '#d97706', '#0d9488', '#6366f1', '#65a30d'];
  const map = $derived(spaceMap(r.cidr, children));
  const levels = $derived(spaceLevels(r.cidr, children)); // hàng chia khối /P+1 … /P+5
  const SEG_TEXT = { partial: 'đã chia một phần', free: 'trống' };
  const color = (i) => COLORS[i % COLORS.length];
  const freeBlocks = $derived([...new Set(map.cells.filter((c) => c.block).map((c) => c.block))]);
  const pct = (n, t) => (t > 0 ? Math.round((n / t) * 100) : 0);

  let hover = $state(null); // ô đang rê chuột

  function cellTitle(c) {
    if (c.kid == null) return `${c.ip} — trống${c.block ? ` (khối ${c.block})` : ''}`;
    const k = map.kids[c.kid];
    return `${c.ip} — ${k.cidr}${c.state === 'partial' ? ' (một phần ô)' : ''}${k.purpose ? ` · ${k.purpose}` : ''}`;
  }

  function segTitle(s) {
    const k = s.kid != null ? map.kids[s.kid] : null;
    if (s.state === 'used') return `${s.cidr} — thuộc ${k.cidr}`;
    if (s.state === 'child') return `${s.cidr} — subnet con${k.purpose ? ` · ${k.purpose}` : ''}`;
    return `${s.cidr} — ${SEG_TEXT[s.state]}${s.state === 'free' && canEdit ? ' (bấm để thêm subnet con)' : ''}`;
  }

  function clickSeg(s) {
    if (s.kid != null) onOpen?.(map.kids[s.kid]);
    else if (s.state === 'free' && canEdit) onAdd?.(s.cidr);
  }

  function click(c) {
    if (c.kid != null) onOpen?.(map.kids[c.kid]);
    else if (canEdit && c.block) onAdd?.(c.block);
  }
</script>

<p class="muted small head">
  {map.cells.length} ô, mỗi ô {map.unit === 1 ? '1 địa chỉ' : `${map.unit.toLocaleString('vi-VN')} địa chỉ (một /${map.unitBits})`}.
  Đã chia {pct(r.allocated, r.size)}% · {map.kids.length} subnet con · {freeBlocks.length} khối trống.
  {#if canEdit}Bấm ô trống để thêm subnet con.{/if}
</p>

<div class="cells" role="grid" aria-label="Space map {r.cidr}">
  {#each map.cells as c, i (c.start)}
    {@const kidPrev = c.kid != null && c.kid === map.cells[i - 1]?.kid}
    <button
      class="cell {c.state}"
      class:start={c.kid != null && !kidPrev}
      class:hl={hover != null && c.kid != null && hover.kid === c.kid}
      style:--c={c.kid != null ? color(c.kid) : null}
      title={cellTitle(c)}
      disabled={c.kid == null && !(canEdit && c.block)}
      onmouseenter={() => (hover = c)}
      onmouseleave={() => (hover = null)}
      onclick={() => click(c)}>{c.label}</button
    >
  {/each}
</div>

<p class="hover muted small mono">{hover ? cellTitle(hover) : ' '}</p>

{#if levels.length}
  <h3>Chia khối</h3>
  <div class="levels" aria-label="Chia khối {r.cidr}">
    {#each levels as lv (lv.bits)}
      <div class="lv">
        <span class="lvb mono">/{lv.bits}</span>
        <div class="segs">
          {#each lv.segs as s (s.cidr)}
            <button
              class="seg {s.state}"
              class:hl={hover != null && s.kid != null && hover.kid === s.kid}
              style:--c={s.kid != null ? color(s.kid) : null}
              title={segTitle(s)}
              disabled={s.kid == null && !(s.state === 'free' && canEdit)}
              onclick={() => clickSeg(s)}>{s.label}</button
            >
          {/each}
        </div>
      </div>
    {/each}
  </div>
  <p class="muted small legend">
    <span class="li"><span class="lg child"></span>subnet con</span>
    <span class="li"><span class="lg used"></span>nằm trong subnet con lớn hơn</span>
    <span class="li"><span class="lg partial"></span>đã chia một phần</span>
    <span class="li"><span class="lg free"></span>trống</span>
  </p>
{/if}

<h3>Subnet con</h3>
{#if map.kids.length === 0}
  <p class="muted">Chưa có subnet con.</p>
{:else}
  <ul class="kids">
    {#each map.kids as k, i (k.id ?? k.cidr)}
      <li class:hl={hover?.kid === i}>
        <span class="sw" style:background={color(i)}></span>
        <button class="link mono" onclick={() => onOpen?.(k)}>{k.cidr}</button>
        <VlanTag r={k} />
        <span class="muted small text">{k.purpose ?? ''}</span>
      </li>
    {/each}
  </ul>
{/if}

{#if freeBlocks.length}
  <h3>Khối trống</h3>
  <div class="free">
    {#each freeBlocks as b (b)}
      {#if canEdit}<button class="freebtn mono" title="Thêm subnet con {b}" onclick={() => onAdd?.(b)}>+ {b}</button>
      {:else}<span class="freebtn mono">{b}</span>{/if}
    {/each}
  </div>
{/if}

<style>
  .head {
    margin: 0 0 8px;
  }

  .cells {
    display: grid;
    grid-template-columns: repeat(32, minmax(0, 1fr));
    gap: 2px;
  }

  .cell {
    min-height: 0;
    min-width: 0;
    height: 20px;
    padding: 0;
    border: 1px solid transparent;
    border-radius: 3px;
    font-size: 9px;
    line-height: 18px;
    font-family: system-ui, sans-serif;
    font-variant-numeric: tabular-nums;
    overflow: hidden;
    cursor: pointer;
  }

  .cell.child {
    background: var(--c);
    color: #fff;
  }

  /* subnet con nhỏ hơn ô: sọc */
  .cell.partial {
    background: repeating-linear-gradient(135deg, var(--c) 0 4px, transparent 4px 7px);
    border-color: var(--c);
    color: var(--text);
  }

  /* ô đầu của mỗi subnet con: viền trái đậm để thấy ranh giới giữa 2 subnet cùng màu */
  .cell.start {
    box-shadow: inset 2px 0 0 rgb(0 0 0 / 35%);
  }

  .cell.free {
    background: color-mix(in srgb, var(--ok) 10%, transparent);
    border: 1px dashed color-mix(in srgb, var(--ok) 60%, transparent);
    color: var(--ok);
  }

  .cell.free:disabled {
    cursor: default;
    opacity: 1;
  }

  .cell.hl {
    outline: 2px solid var(--text);
    outline-offset: -1px;
  }

  .cell:hover:not(:disabled) {
    filter: brightness(1.15);
  }

  .levels {
    display: grid;
    gap: 3px;
  }

  .lv {
    display: flex;
    gap: 6px;
    align-items: center;
  }

  .lvb {
    width: 2.6em;
    flex: none;
    font-size: 12px;
    color: var(--text-muted);
  }

  .segs {
    flex: 1;
    min-width: 0;
    display: flex;
    gap: 2px;
  }

  .seg {
    flex: 1 1 0;
    min-width: 0;
    min-height: 0;
    height: 20px;
    padding: 0 1px;
    border: 1px solid transparent;
    border-radius: 3px;
    font-size: 9px;
    font-family: system-ui, sans-serif;
    font-variant-numeric: tabular-nums;
    overflow: hidden;
    white-space: nowrap;
    cursor: pointer;
  }

  .seg.child {
    background: var(--c);
    color: #fff;
  }

  .seg.used {
    background: color-mix(in srgb, var(--c) 35%, var(--surface));
    color: var(--text);
  }

  .seg.partial {
    background: color-mix(in srgb, var(--text-muted) 18%, var(--surface));
    border-color: var(--border);
    color: var(--text);
  }

  .seg.free {
    background: color-mix(in srgb, var(--ok) 10%, transparent);
    border: 1px dashed color-mix(in srgb, var(--ok) 60%, transparent);
    color: var(--ok);
  }

  .seg:disabled {
    cursor: default;
    opacity: 1;
  }

  .seg.hl {
    outline: 2px solid var(--text);
    outline-offset: -1px;
  }

  .seg:hover:not(:disabled) {
    filter: brightness(1.15);
  }

  .legend {
    display: flex;
    flex-wrap: wrap;
    gap: 4px 14px;
    margin: 6px 0 0;
  }

  .li {
    white-space: nowrap;
  }

  .lg {
    display: inline-block;
    width: 10px;
    height: 10px;
    margin-right: 4px;
    border-radius: 2px;
    vertical-align: -1px;
  }

  .lg.child {
    background: #3b82f6;
  }

  .lg.used {
    background: color-mix(in srgb, #3b82f6 35%, var(--surface));
  }

  .lg.partial {
    background: color-mix(in srgb, var(--text-muted) 18%, var(--surface));
    border: 1px solid var(--border);
  }

  .lg.free {
    border: 1px dashed var(--ok);
  }

  .hover {
    min-height: 1.4em;
    margin: 6px 0 0;
  }

  h3 {
    margin: 14px 0 6px;
    font-size: 14px;
  }

  .kids {
    margin: 0;
    padding: 0;
    list-style: none;
  }

  .kids li {
    display: flex;
    gap: 8px;
    align-items: center;
    padding: 3px 6px;
    border-radius: 6px;
  }

  .kids li.hl {
    background: var(--accent-soft);
  }

  .sw {
    width: 12px;
    height: 12px;
    border-radius: 3px;
    flex: none;
  }

  .link {
    border: none;
    background: none;
    padding: 0;
    min-height: 0;
    min-width: 9.5em;
    text-align: left;
    color: var(--accent);
    cursor: pointer;
  }

  .link:hover {
    text-decoration: underline;
  }

  .text {
    overflow: hidden;
    white-space: nowrap;
    text-overflow: ellipsis;
  }

  .free {
    display: flex;
    flex-wrap: wrap;
    gap: 6px;
  }

  .freebtn {
    min-height: 22px;
    padding: 0 8px;
    border: 1px dashed var(--ok);
    border-radius: 999px;
    background: none;
    color: var(--ok);
    font-size: 12px;
  }

  button.freebtn:hover {
    background: color-mix(in srgb, var(--ok) 12%, transparent);
  }

  .small {
    font-size: 12px;
  }
</style>
