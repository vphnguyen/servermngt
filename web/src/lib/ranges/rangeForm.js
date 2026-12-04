// Dựng dòng gửi /api/ranges/save (cùng dạng dòng sheet Range của import Excel).
// Quy ước của server: ô trống = giữ nguyên, CLEAR = xóa giá trị.

export const CLEAR = '-';
export const LINK_UNLINKED = 'Chưa gắn';
export const LINK_ANYCAST = 'Anycast';
export const LINK_PARENT = 'Dải mẹ';
export const RANGE_STATUSES = ['Đang dùng', 'Dự định', 'Không còn dùng'];

/** Giá trị "Gắn với" của một range đang có (tên cụm hoặc nhãn). */
export function linkValue(r) {
  if (r.link === 'Cluster') return r.cluster ?? '';
  return { Unlinked: LINK_UNLINKED, Anycast: LINK_ANYCAST, Parent: LINK_PARENT }[r.link] ?? '';
}

/** Các trường sửa được hàng loạt: [khóa trong dòng gửi, nhãn]. */
export const EDIT_FIELDS = [
  ['link', 'Gắn với'],
  ['zone', 'Zone'],
  ['vlan', 'VLAN'],
  ['status', 'Trạng thái'],
  ['gateway', 'Gateway'],
  ['purpose', 'Mục đích'],
  ['ticket', 'Mã ticket'],
  ['createdOn', 'Ngày tạo'],
  ['note', 'Ghi chú'],
];

export function emptyEditForm() {
  const f = { set: {} };
  for (const [k] of EDIT_FIELDS) {
    f.set[k] = false;
    f[k] = '';
  }
  return f;
}

/**
 * Dòng sửa cho từng range đã chọn: chỉ trường được tick; tick mà để trống = xóa giá trị.
 * Đổi sang Anycast mà không tick Zone → server tự bỏ zone.
 */
export function editRows(ranges, form) {
  return ranges.map((r) => {
    const row = { cidr: r.cidr };
    for (const [k] of EDIT_FIELDS) {
      if (!form.set[k]) continue;
      const v = String(form[k] ?? '').trim();
      row[k] = v === '' ? CLEAR : v;
    }
    return row;
  });
}

export function hasEdit(form) {
  return EDIT_FIELDS.some(([k]) => form.set[k]);
}

/** Dòng thêm subnet mới: trường trống không gửi (Master Subnet trống → server tự chọn range nhỏ nhất chứa nó). */
export function createRow(form) {
  const row = {};
  for (const k of ['cidr', 'parent', 'kind', 'link', 'zone', 'vlan', 'gateway', 'status', 'purpose', 'ticket', 'note', 'createdOn']) {
    const v = String(form[k] ?? '').trim();
    if (v) row[k] = v;
  }
  // Anycast: không VLAN, không zone. Có VLAN: zone lấy theo VLAN (server tự điền).
  if (row.link === LINK_ANYCAST) {
    delete row.zone;
    delete row.vlan;
  }
  if (row.vlan) delete row.zone;
  return row;
}
