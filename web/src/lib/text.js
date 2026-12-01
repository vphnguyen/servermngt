/** Bỏ dấu tiếng Việt và viết thường, để tìm "may chu" khớp "Máy chủ". */
export function normalize(value) {
  return String(value ?? '')
    .normalize('NFD')
    .replace(/[̀-ͯ]/g, '')
    .replace(/đ/g, 'd')
    .replace(/Đ/g, 'D')
    .toLowerCase();
}

/**
 * Mọi từ trong query (cách nhau bởi khoảng trắng) phải xuất hiện trong ít nhất một trường.
 * @param {Record<string, unknown>} item
 * @param {string} query
 * @param {string[]} fields
 */
export function matches(item, query, fields) {
  const words = normalize(query).trim().split(/\s+/).filter(Boolean);
  if (words.length === 0) return true;
  const hay = fields.map((f) => normalize(item[f])).join('\u0000');
  return words.every((w) => hay.includes(w));
}

const collator = new Intl.Collator('vi', { numeric: true, sensitivity: 'base' });

/** So sánh tự nhiên: F2 < F12, U3 < U15. Giá trị rỗng xếp cuối. */
export function naturalCompare(a, b) {
  const ea = a == null || a === '';
  const eb = b == null || b === '';
  if (ea || eb) return ea === eb ? 0 : ea ? 1 : -1;
  return collator.compare(String(a), String(b));
}

/** W → "850 W" hoặc "4,5 kW". */
export function formatPower(w) {
  if (w == null) return '';
  if (w >= 1000) {
    return (w / 1000).toLocaleString('vi-VN', { maximumFractionDigits: 2 }) + ' kW';
  }
  return Math.round(w).toLocaleString('vi-VN') + ' W';
}
