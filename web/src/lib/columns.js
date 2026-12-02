import { naturalCompare } from './text.js';

/**
 * Ghép cấu hình cột đã lưu với danh sách cột hiện có.
 * Giữ thứ tự và trạng thái ẩn/hiện đã lưu; bỏ cột không còn tồn tại; cột mới thêm vào cuối.
 * @param {{ id: string, hidden?: boolean }[]} defs cột theo thứ tự mặc định
 * @param {unknown} saved
 * @returns {{ id: string, visible: boolean }[]}
 */
export function mergeColumns(defs, saved) {
  const known = new Map(defs.map((d) => [d.id, d]));
  const out = [];
  const seen = new Set();
  if (Array.isArray(saved)) {
    for (const s of saved) {
      if (!s || !known.has(s.id) || seen.has(s.id)) continue;
      seen.add(s.id);
      out.push({ id: s.id, visible: s.visible !== false });
    }
  }
  for (const d of defs) {
    if (!seen.has(d.id)) out.push({ id: d.id, visible: !d.hidden });
  }
  return out;
}

/** Chuyển cột `fromId` tới vị trí của `toId` (trả về mảng mới). */
export function moveColumn(cols, fromId, toId) {
  const from = cols.findIndex((c) => c.id === fromId);
  const to = cols.findIndex((c) => c.id === toId);
  if (from < 0 || to < 0 || from === to) return cols;
  const next = cols.slice();
  const [item] = next.splice(from, 1);
  next.splice(to, 0, item);
  return next;
}

/** Dời cột lên/xuống `delta` bước (trả về mảng mới). */
export function shiftColumn(cols, id, delta) {
  const from = cols.findIndex((c) => c.id === id);
  const to = from + delta;
  if (from < 0 || to < 0 || to >= cols.length) return cols;
  return moveColumn(cols, id, cols[to].id);
}

/** Bấm tiêu đề cột: tăng dần → giảm dần → bỏ sắp xếp. */
export function nextSort(sort, id) {
  if (!sort || sort.id !== id) return { id, dir: 'asc' };
  if (sort.dir === 'asc') return { id, dir: 'desc' };
  return null;
}

function isEmpty(v) {
  return v == null || v === '' || (typeof v === 'number' && Number.isNaN(v));
}

/**
 * So sánh hai giá trị để sắp xếp: số theo giá trị, chuỗi theo thứ tự tự nhiên.
 * Giá trị rỗng luôn xếp cuối, kể cả khi giảm dần.
 */
export function compareValues(a, b, dir = 'asc') {
  const ea = isEmpty(a);
  const eb = isEmpty(b);
  if (ea || eb) return ea === eb ? 0 : ea ? 1 : -1;
  const sign = dir === 'desc' ? -1 : 1;
  if (typeof a === 'number' && typeof b === 'number') return sign * (a - b);
  return sign * naturalCompare(a, b);
}

/** Khóa sắp xếp cho địa chỉ IPv4: "10.0.0.9" → số, để 10.0.0.9 < 10.0.0.10. */
export function ipKey(address) {
  const m = /^(\d+)\.(\d+)\.(\d+)\.(\d+)$/.exec(address ?? '');
  if (!m) return null;
  return ((+m[1] * 256 + +m[2]) * 256 + +m[3]) * 256 + +m[4];
}

/** Đọc cấu hình đã lưu của người xem; lỗi hoặc không có thì trả `fallback`. */
export function loadPref(key, fallback) {
  try {
    const raw = localStorage.getItem(key);
    return raw == null ? fallback : JSON.parse(raw);
  } catch {
    return fallback;
  }
}

export function savePref(key, value) {
  try {
    if (value == null) localStorage.removeItem(key);
    else localStorage.setItem(key, JSON.stringify(value));
  } catch {
    // Trình duyệt chặn lưu trữ: vẫn dùng được, chỉ không nhớ cấu hình.
  }
}
