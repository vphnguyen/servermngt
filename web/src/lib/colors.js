// Màu theo model (server, switch) và màu dây theo port model server, dùng ở Rack view.
// Giá trị lưu dạng '#rrggbb'; null / '' = màu mặc định.
import { PRESETS, textOn } from './palette.js';

/** Bộ màu sẵn [mã, tên]: các màu chủ đạo của Settings → Giao diện thêm vài màu dễ phân biệt cho dây. */
export const COLOR_PRESETS = [
  ...PRESETS,
  ['#dc2626', 'Đỏ'],
  ['#ca8a04', 'Vàng'],
  ['#0891b2', 'Xanh lơ'],
  ['#65a30d', 'Xanh nõn chuối'],
  ['#92400e', 'Nâu'],
];

/** Màu dây mặc định khi port chưa chọn màu, theo loại port. */
export const LINK_DEFAULTS = { Data: '#0891b2', Mgmt: '#ea580c' };

const HEX = /^#[0-9a-f]{6}$/i;

/** Chuẩn hóa màu nhập: hợp lệ → chữ thường, còn lại → '' (mặc định). */
export function normColor(c) {
  const v = (c ?? '').trim().toLowerCase();
  return HEX.test(v) ? v : '';
}

/** Màu của một nhóm dây: màu port nếu có, không thì mặc định theo loại. */
export function linkColor(link) {
  return normColor(link?.color) || LINK_DEFAULTS[link?.kind] || LINK_DEFAULTS.Data;
}

/** Tên màu nếu là màu sẵn, không thì mã màu. */
export function colorName(c) {
  const v = normColor(c);
  if (!v) return 'Mặc định';
  return COLOR_PRESETS.find(([x]) => x === v)?.[1] ?? v;
}

/** Biến CSS cho thiết bị có màu riêng: --c (màu), --c-text (chữ đọc được trên nền màu). */
export function itemColorVars(c) {
  const v = normColor(c);
  return v ? `--c: ${v}; --c-text: ${textOn(v)}` : '';
}
