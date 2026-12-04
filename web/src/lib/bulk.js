import { naturalCompare } from './text.js';

/**
 * So sánh vị trí server: DC/Hall → rack (bảng chữ cái, F2 trước F10) → U từ dưới lên (U1 trước U40).
 * Server chưa có vị trí (thu hồi) luôn ở cuối.
 */
export function compareLocation(a, b) {
  const ra = a.rack ? 0 : 1;
  const rb = b.rack ? 0 : 1;
  if (ra !== rb) return ra - rb;
  return (
    naturalCompare(a.room ?? '', b.room ?? '') ||
    naturalCompare(a.rack ?? '', b.rack ?? '') ||
    (a.uStart ?? Infinity) - (b.uStart ?? Infinity) ||
    naturalCompare(a.serial ?? '', b.serial ?? '')
  );
}

/** Khóa section của server: "L03_01.F12"; "" khi chưa có vị trí. */
export function rackKey(s) {
  return s.rack ? `${s.room}.${s.rack}` : '';
}

/** Gom danh sách (đã sắp xếp) thành các section liên tiếp theo rack. */
export function sectionByRack(list) {
  const out = [];
  for (const s of list) {
    const key = rackKey(s);
    const last = out[out.length - 1];
    if (last && last.key === key) last.items.push(s);
    else out.push({ key, items: [s] });
  }
  return out;
}

const blank = (v) => v === '' || v == null;

/**
 * Bản nháp form đổi hàng loạt server → request API. Chỉ trường được tick mới gửi.
 * @returns {object} ServerBulkRequest
 */
export function toServerBulkRequest(ids, form) {
  const req = { ids: [...ids] };
  if (form.setGroup) Object.assign(req, { setGroup: true, group: form.group ?? '' });
  if (form.setFunction) Object.assign(req, { setFunction: true, function: form.function ?? '' });
  if (form.setNote) Object.assign(req, { setNote: true, note: form.note ?? '', noteAppend: form.noteMode === 'append' });
  if (form.setStatus) Object.assign(req, { setStatus: true, status: form.status ?? '' });
  if (form.setModel && !blank(form.modelId)) Object.assign(req, { setModel: true, modelId: Number(form.modelId) });
  for (const k of ['unplugData', 'unplugMgmt', 'deleteDataIps', 'deleteMgmtIps']) if (form[k]) req[k] = true;
  return req;
}

/** Bản nháp form đổi hàng loạt switch → request API. clusterId '' = bỏ cụm (null). */
export function toSwitchBulkRequest(ids, form) {
  const req = { ids: [...ids] };
  if (form.setCluster) Object.assign(req, { setCluster: true, clusterId: blank(form.clusterId) ? null : Number(form.clusterId) });
  if (form.setKind) Object.assign(req, { setKind: true, kind: form.kind });
  if (form.setModel && !blank(form.modelId)) Object.assign(req, { setModel: true, modelId: Number(form.modelId) });
  return req;
}

/** Có chọn ít nhất một thay đổi chưa. */
export function hasBulkChange(req) {
  return Object.keys(req).some((k) => k !== 'ids');
}

/**
 * Sửa 1 đối tượng: không có ô tick — trường nào khác giá trị ban đầu thì coi như đã tick.
 * `pairs`: [[cờ tick, trường giá trị]], ví dụ [['setGroup', 'group']].
 */
export function autoTick(form, initial, pairs) {
  const out = { ...form };
  const norm = (v) => String(v ?? '').trim();
  for (const [flag, key] of pairs) out[flag] = norm(form[key]) !== norm(initial[key]);
  return out;
}

/** Cặp [cờ, trường] của form sửa server / switch. */
export const SERVER_PAIRS = [
  ['setGroup', 'group'],
  ['setFunction', 'function'],
  ['setNote', 'note'],
  ['setStatus', 'status'],
  ['setModel', 'modelId'],
];
export const SWITCH_PAIRS = [
  ['setCluster', 'clusterId'],
  ['setKind', 'kind'],
  ['setModel', 'modelId'],
];

/** Form sửa 1 server, điền sẵn giá trị hiện tại. */
export function serverEditForm(s) {
  return {
    setGroup: false,
    group: s.group ?? '',
    setFunction: false,
    function: s.function ?? '',
    setNote: false,
    note: s.note ?? '',
    noteMode: 'replace',
    setStatus: false,
    status: s.retired ? 'Thu hồi' : 'Đang chạy',
    setModel: false,
    modelId: s.modelId != null ? String(s.modelId) : '',
    unplugData: false,
    unplugMgmt: false,
    deleteDataIps: false,
    deleteMgmtIps: false,
  };
}
