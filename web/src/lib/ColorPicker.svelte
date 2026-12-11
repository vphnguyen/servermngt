<script>
  import { COLOR_PRESETS, colorName, normColor } from './colors.js';

  /**
   * Chọn màu gọn: nút ô màu, bấm mở bảng màu sẵn + "Mặc định" + "Màu khác" (giống Settings → Giao diện).
   * value: '#rrggbb' hoặc '' (mặc định). defaultColor: màu hiện khi để mặc định ('' = ô gạch chéo).
   */
  let { value = '', defaultColor = '', label = 'Màu', disabled = false, onchange } = $props();

  let open = $state(false);
  let root = $state();
  const current = $derived(normColor(value));
  const custom = $derived(current !== '' && !COLOR_PRESETS.some(([c]) => c === current));

  function pick(c) {
    onchange?.(normColor(c));
    open = false;
  }

  function onWindowClick(e) {
    if (open && root && !root.contains(e.target)) open = false;
  }

  function onKey(e) {
    if (open && e.key === 'Escape') {
      open = false;
      e.stopPropagation();
    }
  }
</script>

<svelte:window onclick={onWindowClick} onkeydown={onKey} />

<span class="cp" bind:this={root}>
  <button
    type="button"
    class="trigger"
    {disabled}
    aria-haspopup="true"
    aria-expanded={open}
    aria-label="{label}: {colorName(current)}"
    title="{label}: {colorName(current)}"
    onclick={() => (open = !open)}
  >
    <i class="sw" class:none={!current && !defaultColor} style:background={current || defaultColor || null}></i>
    <span class="name">{current ? colorName(current) : 'Mặc định'}</span>
  </button>
  {#if open}
    <div class="pop" role="radiogroup" aria-label={label}>
      <button type="button" class="opt def" role="radio" aria-checked={!current} title="Mặc định" onclick={() => pick('')}>
        <i class="sw" class:none={!defaultColor} style:background={defaultColor || null}></i>Mặc định
      </button>
      <div class="grid">
        {#each COLOR_PRESETS as [c, name] (c)}
          <button
            type="button"
            class="dot"
            role="radio"
            aria-checked={current === c}
            aria-label={name}
            title={name}
            style:background={c}
            onclick={() => pick(c)}
          ></button>
        {/each}
      </div>
      <label class="opt custom" class:on={custom} title="Chọn màu khác">
        <input type="color" value={current || defaultColor || '#2563eb'} onchange={(e) => pick(e.currentTarget.value)} aria-label="Màu tự chọn" />
        Màu khác
      </label>
    </div>
  {/if}
</span>

<style>
  .cp {
    position: relative;
    display: inline-block;
  }

  .trigger {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    min-height: 30px;
    padding: 0 8px;
    white-space: nowrap;
  }

  .name {
    font-size: 12px;
  }

  .sw {
    display: inline-block;
    width: 16px;
    height: 16px;
    border-radius: 4px;
    border: 1px solid color-mix(in srgb, var(--text) 25%, transparent);
    flex: none;
  }

  .sw.none {
    background: repeating-linear-gradient(45deg, var(--surface-2) 0 3px, var(--border) 3px 5px);
  }

  .pop {
    position: absolute;
    z-index: 30;
    top: calc(100% + 4px);
    left: 0;
    display: flex;
    flex-direction: column;
    gap: 8px;
    padding: 10px;
    background: var(--surface);
    border: 1px solid var(--border);
    border-radius: var(--radius);
    box-shadow: var(--shadow);
    width: 196px;
  }

  .grid {
    display: grid;
    grid-template-columns: repeat(6, 24px);
    gap: 6px;
  }

  .dot {
    width: 24px;
    height: 24px;
    min-height: 0;
    padding: 0;
    border-radius: 50%;
    border: 2px solid transparent;
  }

  .dot[aria-checked='true'] {
    outline: 2px solid var(--text);
    outline-offset: 1px;
  }

  .opt {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    min-height: 28px;
    font-size: 12px;
    cursor: pointer;
  }

  .opt.def[aria-checked='true'] {
    border-color: var(--accent);
    color: var(--accent);
    font-weight: 600;
  }

  .custom input {
    width: 28px;
    height: 24px;
    min-height: 0;
    padding: 0;
    border: none;
    background: none;
    cursor: pointer;
  }

  .custom.on {
    color: var(--accent);
    font-weight: 600;
  }
</style>
