import { UNAUTHORIZED_EVENT } from './api.js';
import { csvFileName } from './csv.js';

/**
 * Xuất Excel "đúng như bảng đang hiện": trình duyệt gửi tiêu đề + nội dung các ô (đã định dạng như trên web),
 * server (POST /api/export/xlsx) chỉ dựng file .xlsx một sheet rồi trả về.
 */

/**
 * Dựng bảng gửi lên server.
 * @param {string} sheet tên sheet
 * @param {{ label: string, num?: boolean }[]} columns các cột đang hiện, theo thứ tự trên màn hình
 * @param {{ key: string | null, items: any[] }[]} sections nhóm dòng; key = tiêu đề dòng nhóm (null = không có dòng nhóm)
 * @param {(row: any, colIndex: number) => string | number | null | undefined} cellText nội dung một ô (nhiều dòng dùng \n)
 */
export function buildTable(sheet, columns, sections, cellText) {
  const rows = [];
  for (const sec of sections) {
    if (sec.key != null) rows.push({ section: sec.key });
    for (const it of sec.items) {
      rows.push({ cells: columns.map((_, i) => { const v = cellText(it, i); return v == null ? '' : String(v); }) });
    }
  }
  return { sheet, columns: columns.map((c) => ({ label: c.label, num: Boolean(c.num) })), rows };
}

/** Gửi bảng lên server và tải file .xlsx về. */
export async function downloadXlsx(prefix, table) {
  let res;
  try {
    res = await fetch('/api/export/xlsx', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      credentials: 'same-origin',
      body: JSON.stringify(table),
    });
  } catch {
    throw new Error('Không kết nối được máy chủ');
  }
  if (!res.ok) {
    if (res.status === 401) dispatchEvent(new Event(UNAUTHORIZED_EVENT));
    let msg = `Lỗi ${res.status}`;
    try {
      msg = (await res.json()).error ?? msg;
    } catch {
      /* không phải JSON */
    }
    throw new Error(msg);
  }
  const url = URL.createObjectURL(await res.blob());
  const a = document.createElement('a');
  a.href = url;
  a.download = csvFileName(prefix).replace(/\.csv$/, '.xlsx');
  document.body.appendChild(a);
  a.click();
  a.remove();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
}
