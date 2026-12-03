import { loadPref, savePref } from './columns.js';
import { DEFAULT_PALETTE, KEY, normalizePalette, paletteCSS, STYLE_ID } from './palette.js';

/** Màu giao diện đang dùng (dùng chung mọi trang). */
export const palette = $state(normalizePalette(loadPref(KEY, null)));

function apply() {
  const css = paletteCSS(palette);
  let el = document.getElementById(STYLE_ID);
  if (!css) {
    el?.remove();
    return;
  }
  if (!el) {
    el = document.createElement('style');
    el.id = STYLE_ID;
    document.head.appendChild(el);
  }
  el.textContent = css;
}

/** Gọi một lần khi khởi động (main.js) để áp màu đã lưu trước khi vẽ trang. */
export function initPalette() {
  apply();
}

/** Đổi một phần màu giao diện, áp ngay và lưu trong trình duyệt. */
export function setPalette(patch) {
  Object.assign(palette, normalizePalette({ ...palette, ...patch }));
  savePref(KEY, $state.snapshot(palette));
  apply();
}

export function resetPalette() {
  setPalette(DEFAULT_PALETTE);
}
