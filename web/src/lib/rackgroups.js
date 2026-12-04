import { naturalCompare } from './text.js';

/**
 * Gom rack theo DC/Hall, nhãn theo phân bậc "Site › Building › DC/Hall", xếp Site → Building → DC/Hall → rack.
 * `keep(rack)`: lọc thêm (VD rack nằm trong vị trí của cụm switch).
 * @returns {{ key: number, label: string, racks: object[] }[]}
 */
export function rackGroups(racks, keep = () => true) {
  const groups = new Map();
  for (const r of racks.filter(keep)) {
    if (!groups.has(r.roomId)) groups.set(r.roomId, { key: r.roomId, site: r.site, building: r.building, room: r.room, racks: [] });
    groups.get(r.roomId).racks.push(r);
  }
  return [...groups.values()]
    .sort((a, b) => naturalCompare(a.site, b.site) || naturalCompare(a.building, b.building) || naturalCompare(a.room, b.room))
    .map((g) => ({ key: g.key, label: `${g.site} › ${g.building} › ${g.room}`, racks: g.racks.sort((a, b) => naturalCompare(a.code, b.code)) }));
}

/** Rack có nằm trong vị trí khai báo của cụm `c` (siteId / buildingId / roomId, null = không giới hạn) không. */
export function inClusterLocation(c, r) {
  if (!c) return true;
  return (!c.siteId || r.siteId === c.siteId) && (!c.buildingId || r.buildingId === c.buildingId) && (!c.roomId || r.roomId === c.roomId);
}
