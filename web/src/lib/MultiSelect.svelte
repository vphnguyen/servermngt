<script>
  /**
   * Ô lọc chọn nhiều: bấm mở danh sách có ô tick. Không tick gì = "Tất cả".
   * `options`: [{ value, label }]; `value`: mảng giá trị đang chọn; `onchange(values)` báo khi đổi.
   * Nhãn nút: không chọn → allLabel, 1 mục → tên mục đó, nhiều mục → "N {noun}".
   */
  let { options, value = [], allLabel, noun, ariaLabel, onchange } = $props();

  let open = $state(false);
  let filter = $state('');
  let root;

  const chosen = $derived(new Set(value));
  // Giá trị đang chọn nhưng không còn trong danh sách (vd cụm mở từ tab khác) vẫn hiện ở cuối để bỏ tick được.
  const allOptions = $derived.by(() => {
    const known = new Set(options.map((o) => o.value));
    return [...options, ...value.filter((v) => !known.has(v)).map((v) => ({ value: v, label: String(v) }))];
  });
  const label = $derived.by(() => {
    if (value.length === 0) return allLabel;
    if (value.length === 1) return allOptions.find((o) => o.value === value[0])?.label ?? String(value[0]);
    return `${value.length} ${noun}`;
  });
  const shownOptions = $derived.by(() => {
    const f = filter.trim().toLowerCase();
    return f ? allOptions.filter((o) => String(o.label).toLowerCase().includes(f)) : allOptions;
  });

  function toggle(v) {
    // Giữ thứ tự theo danh sách lựa chọn; không làm mất giá trị khác đang chọn.
    const next = chosen.has(v) ? value.filter((x) => x !== v) : allOptions.map((o) => o.value).filter((x) => x === v || chosen.has(x));
    onchange(next);
  }

  function onWindowClick(e) {
    if (open && root && !root.contains(e.target)) open = false;
  }

  function onKey(e) {
    if (open && e.key === 'Escape') open = false;
  }
</script>

<svelte:window onclick={onWindowClick} onkeydown={onKey} />

<span class="ms" bind:this={root}>
  <button
    type="button"
    class="trigger"
    class:active={value.length > 0}
    aria-haspopup="true"
    aria-expanded={open}
    aria-label="{ariaLabel}: {label}"
    title={value.length > 1 ? value.map((v) => allOptions.find((o) => o.value === v)?.label ?? v).join(', ') : undefined}
    onclick={() => (open = !open)}
  >
    <span class="txt">{label}</span><span class="caret">▾</span>
  </button>
  {#if open}
    <div class="panel" role="group" aria-label={ariaLabel}>
      {#if allOptions.length > 10}
        <input class="find" type="search" placeholder="Tìm…" aria-label="Tìm trong {ariaLabel}" bind:value={filter} />
      {/if}
      <label class="opt all">
        <input type="checkbox" checked={value.length === 0} onchange={() => onchange([])} />
        {allLabel}
      </label>
      <div class="list">
        {#each shownOptions as o (o.value)}
          <label class="opt">
            <input type="checkbox" checked={chosen.has(o.value)} onchange={() => toggle(o.value)} />
            {o.label}
          </label>
        {:else}
          <div class="none">Không có mục nào</div>
        {/each}
      </div>
    </div>
  {/if}
</span>

<style>
  .ms {
    position: relative;
    display: inline-block;
  }

  .trigger {
    display: inline-flex;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
    min-width: 130px;
    max-width: 240px;
    padding: 7px 10px;
    text-align: left;
  }

  .trigger.active {
    border-color: var(--accent);
    color: var(--accent);
  }

  .txt {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .caret {
    font-size: 10px;
    opacity: 0.7;
  }

  .panel {
    position: absolute;
    top: calc(100% + 4px);
    left: 0;
    z-index: 30;
    min-width: 100%;
    width: max-content;
    max-width: 320px;
    padding: 6px;
    background: var(--surface);
    border: 1px solid var(--border);
    border-radius: var(--radius);
    box-shadow: 0 8px 24px rgb(0 0 0 / 18%);
  }

  .find {
    width: 100%;
    margin-bottom: 4px;
    box-sizing: border-box;
  }

  .list {
    max-height: 320px;
    overflow-y: auto;
  }

  .opt {
    display: flex;
    align-items: center;
    gap: 8px;
    padding: 4px 8px;
    border-radius: 4px;
    cursor: pointer;
    white-space: nowrap;
  }

  .opt:hover {
    background: var(--surface-2);
  }

  .opt.all {
    border-bottom: 1px solid var(--border);
    border-radius: 4px 4px 0 0;
    margin-bottom: 2px;
    font-weight: 600;
  }

  .opt input {
    min-height: 0;
  }

  .none {
    padding: 4px 8px;
    color: var(--text-muted);
  }
</style>
