<script>
  import { CSV_SEPARATORS, loadSeparator, saveSeparator } from '../csv.js';

  /**
   * Nút "Xuất / Nhập": CSV theo bộ lọc đang áp dụng, template Excel, nhập Excel.
   * `label`: chữ trên nút; `extra`: snippet các mục thêm ở đầu menu (nhận hàm `close`); `right`: menu canh phải nút.
   * `onCsv(sep)` xuất CSV; `onXlsx` (tùy chọn) xuất Excel đúng như bảng đang hiện; `onImport` null = không có quyền nhập.
   */
  let { count, noun, onCsv, onXlsx = null, onImport = null, label = 'Xuất / Nhập ▾', extra = null, right = false } = $props();
  let open = $state(false);
  let sep = $state(loadSeparator());
  let root;

  function setSep(s) {
    sep = s;
    saveSeparator(s);
  }

  function run(fn) {
    open = false;
    fn();
  }

  function onWindowClick(e) {
    if (open && root && !root.contains(e.target)) open = false;
  }

  function onKey(e) {
    if (e.key === 'Escape') open = false;
  }
</script>

<svelte:window onclick={onWindowClick} onkeydown={onKey} />

<div class="menu" bind:this={root}>
  <button aria-expanded={open} aria-haspopup="true" onclick={() => (open = !open)}>{label}</button>
  {#if open}
    <div class="panel" class:right role="menu">
      {#if extra}
        {@render extra(() => (open = false))}
        <hr />
      {/if}
      {#if onXlsx}
        <button role="menuitem" class="item" disabled={count === 0} onclick={() => run(onXlsx)}>
          <b>Xuất Excel bảng đang hiện</b>
          <span class="muted">{count} {noun}, đúng các cột đang tick và thứ tự trên màn hình</span>
        </button>
      {/if}
      <button role="menuitem" class="item" disabled={count === 0} onclick={() => run(() => onCsv(sep))}>
        <b>Xuất CSV</b>
        <span class="muted">{count} {noun} đang hiện (theo bộ lọc)</span>
      </button>
      <div class="sep-row">
        Dấu phân cách:
        {#each CSV_SEPARATORS as s (s)}
          <label><input type="radio" name="csv-sep" checked={sep === s} onchange={() => setSep(s)} /> <code>{s}</code></label>
        {/each}
      </div>
      <hr />
      <a role="menuitem" class="item" href="/api/import/template" download onclick={() => (open = false)}>
        <b>Tải template Excel trắng</b>
        <span class="muted">sheet Server, Range, danh mục</span>
      </a>
      <a role="menuitem" class="item" href="/api/import/template?data=1" download onclick={() => (open = false)}>
        <b>Tải Excel kèm dữ liệu hiện có</b>
        <span class="muted">sửa rồi nhập lại</span>
      </a>
      {#if onImport}
        <hr />
        <button role="menuitem" class="item" onclick={() => run(onImport)}>
          <b>Nhập Excel…</b>
          <span class="muted">xem trước trước khi lưu</span>
        </button>
      {/if}
    </div>
  {/if}
</div>

<style>
  .menu {
    position: relative;
  }

  .panel {
    position: absolute;
    top: calc(100% + 4px);
    left: 0;
    z-index: 20;
    width: 300px;
    padding: 6px;
    background: var(--surface);
    border: 1px solid var(--border);
    border-radius: var(--radius);
    box-shadow: 0 8px 24px rgb(0 0 0 / 18%);
  }

  .panel.right {
    left: auto;
    right: 0;
  }

  .item {
    display: flex;
    flex-direction: column;
    align-items: flex-start;
    gap: 2px;
    width: 100%;
    padding: 8px 10px;
    border: none;
    border-radius: 6px;
    background: none;
    color: var(--text);
    text-align: left;
    text-decoration: none;
    font: inherit;
    cursor: pointer;
  }

  .item:hover:not(:disabled) {
    background: var(--surface-2);
  }

  .item .muted {
    font-size: 12px;
  }

  .sep-row {
    display: flex;
    gap: 12px;
    align-items: center;
    padding: 2px 10px 6px;
    font-size: 13px;
    color: var(--text-muted);
  }

  .sep-row label {
    display: inline-flex;
    gap: 4px;
    align-items: center;
  }

  .sep-row input {
    min-height: 0;
  }

  hr {
    border: none;
    border-top: 1px solid var(--border);
    margin: 4px 0;
  }
</style>
