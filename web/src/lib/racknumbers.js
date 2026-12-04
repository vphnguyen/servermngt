// Đọc chuỗi số rack kiểu chọn trang in: "1,3,5", "3-10", "1, 4-6 9".
// Giống domain.ParseRackNumbers (server kiểm lại); dùng để xem trước khi tạo nhanh rack.
export const MAX_BULK_RACKS = 200;

/** @returns {{ numbers: string[], error: string }} */
export function parseRackNumbers(spec) {
  const fields = String(spec ?? '')
    .split(/[,;\s]+/)
    .filter(Boolean);
  const tokens = [];
  for (let i = 0; i < fields.length; i++) {
    const f = fields[i];
    if (f === '-' && tokens.length > 0 && i + 1 < fields.length) {
      tokens[tokens.length - 1] += '-' + fields[++i];
    } else if (f.endsWith('-') && i + 1 < fields.length) {
      tokens.push(f + fields[++i]);
    } else if (f.startsWith('-') && tokens.length > 0) {
      tokens[tokens.length - 1] += f;
    } else {
      tokens.push(f);
    }
  }
  if (tokens.length === 0) return { numbers: [], error: 'Chưa nhập số rack (ví dụ 1,3,5 hoặc 3-10)' };

  const tooMany = { numbers: [], error: `Tối đa ${MAX_BULK_RACKS} rack mỗi lần` };
  const num = (s) => {
    if (!/^\d{1,6}$/.test(s)) return null;
    return { n: Number(s), width: s.length > 1 && s[0] === '0' ? s.length : 0 };
  };
  const out = [];
  const seen = new Set();
  const add = (n, width) => {
    const s = String(n).padStart(width, '0');
    if (!seen.has(s)) {
      seen.add(s);
      out.push(s);
    }
    return out.length <= MAX_BULK_RACKS;
  };
  for (const t of tokens) {
    const dash = t.indexOf('-');
    const from = num(dash < 0 ? t : t.slice(0, dash));
    if (!from) return { numbers: [], error: `Không hiểu "${t}" — chỉ dùng số, dấu phẩy và dấu gạch (ví dụ 1,3,5 hoặc 3-10)` };
    if (dash < 0) {
      if (!add(from.n, from.width)) return tooMany;
      continue;
    }
    const to = num(t.slice(dash + 1));
    if (!to || to.n < from.n) return { numbers: [], error: `Khoảng "${t}" không hợp lệ (số đầu phải ≤ số cuối)` };
    if (to.n - from.n >= MAX_BULK_RACKS) return tooMany;
    for (let n = from.n; n <= to.n; n++) if (!add(n, from.width)) return tooMany;
  }
  return { numbers: out, error: '' };
}
