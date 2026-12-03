/**
 * Xuất CSV theo đặc tả: UTF-8 có BOM (Excel đọc đúng tiếng Việt), phân cách mặc định ';', chọn được ','.
 * Xuất theo bộ lọc đang áp dụng trên màn hình nên làm ngay ở trình duyệt.
 */

export const CSV_SEPARATORS = [';', ','];
const PREF_SEP = 'servermngt.csv.sep';

/** Dấu phân cách người dùng đã chọn lần trước (mặc định ';'). */
export function loadSeparator() {
  try {
    const s = localStorage.getItem(PREF_SEP);
    return CSV_SEPARATORS.includes(s) ? s : ';';
  } catch {
    return ';';
  }
}

export function saveSeparator(sep) {
  try {
    localStorage.setItem(PREF_SEP, sep);
  } catch {
    // Trình duyệt chặn lưu trữ: không nhớ lựa chọn, vẫn xuất được.
  }
}

/**
 * Một ô CSV: bọc "..." khi có dấu phân cách, ngoặc kép, xuống dòng hoặc khoảng trắng đầu/cuối.
 * Ô bắt đầu bằng = + - @ (Excel hiểu là công thức) được thêm ' phía trước để không chạy công thức.
 */
export function csvCell(value, sep = ';') {
  if (value == null) return '';
  let s = String(value);
  if (/^[=+\-@\t\r]/.test(s) && !/^-?\d+([.,]\d+)?$/.test(s)) s = `'${s}`;
  if (s.includes(sep) || /["\r\n]/.test(s) || s !== s.trim()) s = `"${s.replace(/"/g, '""')}"`;
  return s;
}

/**
 * @param {{ label: string, value: (row: any) => unknown }[]} columns
 * @param {any[]} rows
 * @param {string} sep
 * @returns {string} nội dung CSV có BOM, dòng kết thúc bằng CRLF
 */
export function toCSV(columns, rows, sep = ';') {
  const lines = [columns.map((c) => csvCell(c.label, sep)).join(sep)];
  for (const r of rows) lines.push(columns.map((c) => csvCell(c.value(r), sep)).join(sep));
  return '﻿' + lines.join('\r\n') + '\r\n';
}

/** Tên file: tiền tố + ngày giờ địa phương, ví dụ server-20261203-0915.csv */
export function csvFileName(prefix, now = new Date()) {
  const p = (n) => String(n).padStart(2, '0');
  return `${prefix}-${now.getFullYear()}${p(now.getMonth() + 1)}${p(now.getDate())}-${p(now.getHours())}${p(now.getMinutes())}.csv`;
}

/** Cho trình duyệt tải một file văn bản. */
export function downloadText(filename, text, type = 'text/csv;charset=utf-8') {
  const url = URL.createObjectURL(new Blob([text], { type }));
  const a = document.createElement('a');
  a.href = url;
  a.download = filename;
  document.body.appendChild(a);
  a.click();
  a.remove();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
}
