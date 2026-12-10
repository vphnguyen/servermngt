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
 * Cụm trong ngoặc kép ("42.115.20.96/29", "Đang dùng") phải BẰNG đúng giá trị của một trường
 * (không phân biệt hoa thường / dấu), không tìm chuỗi con.
 * @param {Record<string, unknown>} item
 * @param {string} query
 * @param {string[]} fields
 */
export function matches(item, query, fields) {
  const exact = [];
  const rest = normalize(query).replace(/"([^"]*)"/g, (_, p) => {
    if (p.trim()) exact.push(p.trim());
    return ' ';
  });
  const words = rest.replace(/"/g, ' ').trim().split(/\s+/).filter(Boolean);
  if (words.length === 0 && exact.length === 0) return true;
  const vals = fields.map((f) => normalize(item[f]).trim());
  const hay = vals.join('\u0000');
  return words.every((w) => hay.includes(w)) && exact.every((p) => vals.includes(p));
}

const collator = new Intl.Collator('vi', { numeric: true, sensitivity: 'base' });

/** So sánh tự nhiên: F2 < F12, U3 < U15. Giá trị rỗng xếp cuối. */
export function naturalCompare(a, b) {
  const ea = a == null || a === '';
  const eb = b == null || b === '';
  if (ea || eb) return ea === eb ? 0 : ea ? 1 : -1;
  return collator.compare(String(a), String(b));
}

/** Role được ghi (cắm dây, gán IP...). Server vẫn kiểm quyền lại. */
export function canOperate(user) {
  return user?.role === 'Vận hành' || user?.role === 'Quản trị';
}

/** Tiền tố tên port switch theo tốc độ port server: 1G → ge-, 10G → xe-, ≥25G → et-. Giống domain.SpeedPrefix. */
export function speedPrefix(speed) {
  const m = /^\s*(\d+(?:\.\d+)?)\s*G\s*$/i.exec(speed ?? '');
  if (!m) return '';
  const g = Number(m[1]);
  if (g >= 25) return 'et-';
  if (g >= 10) return 'xe-';
  if (g >= 1) return 'ge-';
  return '';
}

/** Thời gian UTC từ DB ('YYYY-MM-DD HH:MM:SS') → giờ địa phương. */
export function formatTime(s) {
  if (!s) return '';
  const d = new Date(String(s).replace(' ', 'T') + 'Z');
  if (Number.isNaN(d.getTime())) return String(s);
  const p = (n) => String(n).padStart(2, '0');
  return (
    `${p(d.getDate())}/${p(d.getMonth() + 1)}/${d.getFullYear()} ` +
    `${p(d.getHours())}:${p(d.getMinutes())}:${p(d.getSeconds())}`
  );
}

/** Giá trị cũ/mới trong lịch sử (chuỗi JSON) → "port: port0 · switch: LEAF-01". */
export function formatChange(value) {
  if (value == null || value === '') return '';
  let v;
  try {
    v = JSON.parse(value);
  } catch {
    return String(value);
  }
  const show = (x) => {
    if (Array.isArray(x)) return x.join(', ');
    if (x && typeof x === 'object') return Object.entries(x).map(([k, y]) => `${k} ${show(y)}`).join(', ');
    return String(x);
  };
  if (v === null || typeof v !== 'object' || Array.isArray(v)) return show(v);
  return Object.entries(v)
    .map(([k, x]) => `${k}: ${show(x)}`)
    .join(' · ');
}

/** W → "850 W" hoặc "4,5 kW". */
export function formatPower(w) {
  if (w == null) return '';
  if (w >= 1000) {
    return (w / 1000).toLocaleString('vi-VN', { maximumFractionDigits: 2 }) + ' kW';
  }
  return Math.round(w).toLocaleString('vi-VN') + ' W';
}
