/**
 * Thông báo sau khi nhập Excel: liệt kê sheet có thay đổi, ví dụ
 * "Đã nhập Excel: Server thêm 2, cập nhật 1; Đấu nối thêm 4".
 */
export function importNotice(res) {
  const parts = (res?.sheets ?? [])
    .filter((s) => s.created + s.updated > 0)
    .map((s) => {
      const p = [];
      if (s.created) p.push(`thêm ${s.created}`);
      if (s.updated) p.push(`cập nhật ${s.updated}`);
      return `${s.sheet} ${p.join(', ')}`;
    });
  return parts.length ? `Đã nhập Excel: ${parts.join('; ')}` : 'Đã nhập Excel';
}
