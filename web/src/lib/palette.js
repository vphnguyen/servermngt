// Màu giao diện do người xem chọn (lưu trong trình duyệt): màu chủ đạo, nền panel ngả màu, bo góc.
// Sinh một thẻ <style> ghi đè biến màu của app.css cho cả chế độ sáng và tối, nên đổi sáng/tối không cần tính lại.

export const KEY = 'servermngt.palette';
export const STYLE_ID = 'servermngt-palette';

/** Bộ màu sẵn [mã, tên]. Màu đầu là mặc định (giống app.css). */
export const PRESETS = [
  ['#2563eb', 'Xanh dương'],
  ['#0d9488', 'Xanh ngọc'],
  ['#15803d', 'Xanh lá'],
  ['#7c3aed', 'Tím'],
  ['#db2777', 'Hồng'],
  ['#c2410c', 'Cam'],
  ['#475569', 'Xám'],
];

export const RADII = [
  ['4', 'Vuông'],
  ['8', 'Vừa'],
  ['12', 'Tròn'],
];

export const DEFAULT_PALETTE = { accent: PRESETS[0][0], tint: false, radius: '8' };

const HEX = /^#[0-9a-f]{6}$/i;

/** Chuẩn hóa dữ liệu đã lưu (sai → mặc định). */
export function normalizePalette(p) {
  const v = p && typeof p === 'object' ? p : {};
  return {
    accent: HEX.test(v.accent ?? '') ? v.accent.toLowerCase() : DEFAULT_PALETTE.accent,
    tint: v.tint === true,
    radius: RADII.some(([r]) => r === v.radius) ? v.radius : DEFAULT_PALETTE.radius,
  };
}

export function isDefault(p) {
  const n = normalizePalette(p);
  return n.accent === DEFAULT_PALETTE.accent && !n.tint && n.radius === DEFAULT_PALETTE.radius;
}

function rgb(hex) {
  const n = parseInt(hex.slice(1), 16);
  return [(n >> 16) & 255, (n >> 8) & 255, n & 255];
}

function toHex([r, g, b]) {
  return '#' + [r, g, b].map((x) => Math.round(Math.min(255, Math.max(0, x))).toString(16).padStart(2, '0')).join('');
}

/** Trộn hai màu: t = phần của màu b (0..1). */
export function mix(a, b, t) {
  const [x, y] = [rgb(a), rgb(b)];
  return toHex(x.map((v, i) => v + (y[i] - v) * t));
}

function luminance(hex) {
  const c = rgb(hex).map((v) => {
    const s = v / 255;
    return s <= 0.03928 ? s / 12.92 : ((s + 0.055) / 1.055) ** 2.4;
  });
  return 0.2126 * c[0] + 0.7152 * c[1] + 0.0722 * c[2];
}

/** Tỉ lệ tương phản WCAG giữa hai màu. */
export function contrast(a, b) {
  const [l1, l2] = [luminance(a), luminance(b)].sort((x, y) => y - x);
  return (l1 + 0.05) / (l2 + 0.05);
}

/** Chữ trên nền màu: trắng nếu đủ tương phản (≥ 4.5), không thì chữ tối. */
export function textOn(bg) {
  return contrast(bg, '#ffffff') >= 4.5 ? '#ffffff' : '#0b1020';
}

// Màu nền gốc của app.css.
const LIGHT = { bg: '#f5f6f8', surface: '#ffffff', surface2: '#f0f2f5', rowHover: '#f3f6fb', text: '#1c2230' };
const DARK = { bg: '#0f131a', surface: '#171c25', surface2: '#1e2430', rowHover: '#1c2330', text: '#e6e9ef' };

/** Biến màu cho một chế độ. */
export function paletteVars(p, mode) {
  const { accent, tint, radius } = normalizePalette(p);
  const base = mode === 'dark' ? DARK : LIGHT;
  // Sáng: màu chủ đạo tối dần tới khi chữ trắng đủ đọc. Tối: sáng lên cho nổi trên nền tối.
  let a = accent;
  if (mode === 'dark') {
    while (contrast(a, base.surface) < 4.5 && contrast(a, '#ffffff') > 1.3) a = mix(a, '#ffffff', 0.12);
  } else {
    while (contrast(a, '#ffffff') < 4.5 && contrast(a, '#000000') > 1.3) a = mix(a, '#000000', 0.08);
  }
  const vars = {
    '--accent': a,
    '--accent-text': textOn(a),
    '--accent-soft': mode === 'dark' ? mix(base.surface, a, 0.22) : mix('#ffffff', a, 0.12),
    '--radius': `${radius}px`,
  };
  if (tint) {
    vars['--bg'] = mix(base.bg, a, mode === 'dark' ? 0.06 : 0.05);
    vars['--surface-2'] = mix(base.surface2, a, mode === 'dark' ? 0.1 : 0.08);
    vars['--row-hover'] = mix(base.rowHover, a, mode === 'dark' ? 0.1 : 0.08);
  }
  return vars;
}

const block = (sel, vars) => `${sel} {\n${Object.entries(vars).map(([k, v]) => `  ${k}: ${v};`).join('\n')}\n}`;

/** CSS ghi đè cho cả sáng (mặc định), tối theo hệ điều hành và tối chọn tay. "" khi là bộ mặc định. */
export function paletteCSS(p) {
  if (isDefault(p)) return '';
  const light = paletteVars(p, 'light');
  const dark = paletteVars(p, 'dark');
  return [
    block(':root', light),
    `@media (prefers-color-scheme: dark) {\n${block(":root:not([data-theme='light'])", dark)}\n}`,
    block(":root[data-theme='dark']", dark),
  ].join('\n');
}
