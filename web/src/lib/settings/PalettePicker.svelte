<script>
  import { isDefault, PRESETS, RADII } from '../palette.js';
  import { palette, resetPalette, setPalette } from '../palette.svelte.js';

  /** Chọn màu giao diện: màu chủ đạo (nút, link, tab, thanh tiến độ), nền panel ngả màu, bo góc. */
  const custom = $derived(!PRESETS.some(([c]) => c === palette.accent));
</script>

<section class="card">
  <h2>Màu giao diện</h2>
  <p class="muted small">Áp dụng ngay, cho cả chế độ sáng và tối. Chỉ lưu trên trình duyệt này.</p>

  <div class="row">
    <span class="lbl">Màu chủ đạo</span>
    <div class="swatches" role="radiogroup" aria-label="Màu chủ đạo">
      {#each PRESETS as [c, name] (c)}
        <button
          class="sw"
          role="radio"
          aria-checked={palette.accent === c}
          aria-label={name}
          title={name}
          style:background={c}
          onclick={() => setPalette({ accent: c })}
        ></button>
      {/each}
      <label class="custom" class:on={custom} title="Chọn màu khác">
        <input type="color" value={palette.accent} oninput={(e) => setPalette({ accent: e.currentTarget.value })} aria-label="Màu tự chọn" />
        Màu khác
      </label>
    </div>
  </div>

  <label class="row check">
    <span class="lbl">Nền panel</span>
    <input type="checkbox" checked={palette.tint} onchange={(e) => setPalette({ tint: e.currentTarget.checked })} />
    <span>Ngả nhẹ theo màu chủ đạo <span class="muted small">(nền trang, tiêu đề bảng, dòng nhóm)</span></span>
  </label>

  <div class="row">
    <span class="lbl">Bo góc</span>
    <div class="seg" role="radiogroup" aria-label="Bo góc">
      {#each RADII as [r, name] (r)}
        <button role="radio" aria-checked={palette.radius === r} onclick={() => setPalette({ radius: r })}>{name}</button>
      {/each}
    </div>
  </div>

  <div class="row">
    <span class="lbl">Xem thử</span>
    <div class="preview">
      <button class="primary">Nút chính</button>
      <button>Nút thường</button>
      <a href="#/settings" onclick={(e) => e.preventDefault()}>Liên kết</a>
      <span class="badge accent">Nhãn</span>
      <span class="bar"><span class="fill"></span></span>
    </div>
  </div>

  <div class="actions">
    <button disabled={isDefault(palette)} onclick={resetPalette}>Về mặc định</button>
  </div>
</section>

<style>
  .card {
    max-width: 760px;
    margin-top: 16px;
    background: var(--surface);
    border: 1px solid var(--border);
    border-radius: var(--radius);
    box-shadow: var(--shadow);
    padding: 16px 18px;
  }

  h2 {
    margin: 0 0 4px;
    font-size: 16px;
  }

  .small {
    font-size: 12px;
  }

  .row {
    display: flex;
    align-items: center;
    gap: 12px;
    margin: 12px 0;
    flex-wrap: wrap;
  }

  .lbl {
    width: 110px;
    color: var(--text-muted);
    font-size: 13px;
  }

  .check {
    cursor: pointer;
  }

  .check input {
    min-height: auto;
  }

  .swatches {
    display: flex;
    gap: 8px;
    align-items: center;
    flex-wrap: wrap;
  }

  .sw {
    width: 28px;
    height: 28px;
    min-height: 0;
    padding: 0;
    border-radius: 50%;
    border: 2px solid var(--surface);
    box-shadow: 0 0 0 1px var(--border);
    cursor: pointer;
  }

  .sw[aria-checked='true'] {
    box-shadow: 0 0 0 2px var(--text);
  }

  .custom {
    display: inline-flex;
    align-items: center;
    gap: 6px;
    padding: 2px 8px 2px 2px;
    border: 1px solid var(--border);
    border-radius: 16px;
    cursor: pointer;
    font-size: 13px;
  }

  .custom.on {
    border-color: var(--text);
  }

  .custom input {
    width: 26px;
    height: 26px;
    min-height: 0;
    padding: 0;
    border: none;
    border-radius: 50%;
    background: none;
    cursor: pointer;
  }

  .seg {
    display: inline-flex;
    gap: 4px;
  }

  .seg button[aria-checked='true'] {
    background: var(--accent-soft);
    border-color: var(--accent);
    color: var(--accent);
  }

  .preview {
    display: flex;
    align-items: center;
    gap: 10px;
    flex-wrap: wrap;
    padding: 10px 12px;
    background: var(--surface-2);
    border: 1px solid var(--border);
    border-radius: var(--radius);
  }

  .preview a {
    color: var(--accent);
  }

  .bar {
    display: inline-block;
    width: 80px;
    height: 6px;
    border-radius: 3px;
    background: var(--surface);
    border: 1px solid var(--border);
    overflow: hidden;
  }

  .fill {
    display: block;
    width: 60%;
    height: 100%;
    background: var(--accent);
  }

  .actions {
    margin-top: 8px;
  }
</style>
