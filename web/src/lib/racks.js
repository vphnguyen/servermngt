import { naturalCompare } from './text.js';

/** Mức công suất của rack: ok | near (≥ 90% ngưỡng) | over (vượt ngưỡng → glow). */
export function powerLevel(rack) {
  if (rack.over) return 'over';
  if (rack.powerLimitW > 0 && rack.powerW >= rack.powerLimitW * 0.9) return 'near';
  return 'ok';
}

/** "14,8 A" */
export function formatAmps(a) {
  return (a ?? 0).toLocaleString('vi-VN', { minimumFractionDigits: 1, maximumFractionDigits: 1 }) + ' A';
}

/** Danh sách site / building / DC duy nhất từ danh sách rack, xếp theo tên. */
export function locations(racks) {
  const uniq = (key, label, extra = () => ({})) => {
    const m = new Map();
    for (const r of racks) if (!m.has(r[key])) m.set(r[key], { id: r[key], name: r[label], ...extra(r) });
    return [...m.values()].sort((a, b) => naturalCompare(a.name, b.name));
  };
  return {
    sites: uniq('siteId', 'site'),
    buildings: uniq('buildingId', 'building', (r) => ({ siteId: r.siteId })),
    rooms: uniq('roomId', 'room', (r) => ({ buildingId: r.buildingId, siteId: r.siteId, kind: r.roomKind })),
  };
}

/** Rack của một DC/Hall, xếp theo bảng chữ cái (F2 trước F12). */
export function racksOfRoom(racks, roomId) {
  return racks.filter((r) => r.roomId === roomId).sort((a, b) => naturalCompare(a.code, b.code));
}

/**
 * Id các thiết bị bị chồng U với thiết bị khác trong cùng rack (quy tắc 10: không chồng U).
 * Dữ liệu cũ có thể còn chồng; giao diện đánh dấu để xử lý.
 */
export function overlappingItems(items) {
  const bad = new Set();
  for (let i = 0; i < items.length; i++) {
    const a = items[i];
    for (let j = i + 1; j < items.length; j++) {
      const b = items[j];
      if (a.uStart < b.uStart + b.uHeight && b.uStart < a.uStart + a.uHeight) {
        bad.add(itemKey(a));
        bad.add(itemKey(b));
      }
    }
  }
  return bad;
}

export function itemKey(it) {
  return `${it.type}:${it.id}:${it.uStart}`;
}

/** Dãy rack = phần chữ cái đầu của mã rack: "F12" → "F", "AB3" → "AB". Không có chữ cái → "". */
export function rackRow(code) {
  return (/^[A-Za-z]+/.exec(code ?? '')?.[0] ?? '').toUpperCase();
}

/**
 * Nhóm rack (đã xếp theo mã) theo dãy, giữ thứ tự bảng chữ cái.
 * @returns {{ row: string, racks: object[] }[]}
 */
export function groupByRow(racks) {
  const groups = new Map();
  for (const r of racks) {
    const k = rackRow(r.code);
    if (!groups.has(k)) groups.set(k, []);
    groups.get(k).push(r);
  }
  return [...groups.entries()]
    .sort(([a], [b]) => (a === '' ? 1 : b === '' ? -1 : naturalCompare(a, b)))
    .map(([row, list]) => ({ row, racks: list }));
}

/** Thông tin có thể hiện trên server trong Rack view. `default` = bật sẵn. */
export const SERVER_FIELDS = [
  { id: 'location', label: 'Tọa độ', default: true },
  { id: 'ip', label: 'IP public', default: true },
  { id: 'ipMgmt', label: 'IP MGMT', default: true },
  { id: 'serial', label: 'Serial' },
  { id: 'model', label: 'Model' },
  { id: 'group', label: 'Nhóm' },
];

/** Giữ các field hợp lệ theo thứ tự của SERVER_FIELDS; dữ liệu lưu hỏng → mặc định. */
export function validFields(saved) {
  if (!Array.isArray(saved)) return SERVER_FIELDS.filter((f) => f.default).map((f) => f.id);
  return SERVER_FIELDS.map((f) => f.id).filter((id) => saved.includes(id));
}

/**
 * Xếp các dòng vào tối đa `max` dòng: thừa thì dồn phần còn lại vào dòng cuối, nối bằng " · ".
 * @param {string[]} lines
 */
export function fitLines(lines, max) {
  const list = lines.filter(Boolean);
  if (max < 1 || list.length <= max) return list;
  return [...list.slice(0, max - 1), list.slice(max - 1).join(' · ')];
}
