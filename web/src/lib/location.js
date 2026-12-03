// Bộ lọc vị trí (thuần JS, có test): DC/Hall từ /api/locations { id, code, kind, buildingId, building, siteId, site }.

/** Danh sách site / building / DC duy nhất, có lọc theo cấp trên đang chọn. */
export function placeOptions(rooms, sel) {
  const uniq = (items) => [...new Map(items.map((x) => [x.id, x])).values()];
  const sites = uniq(rooms.map((r) => ({ id: r.siteId, name: r.site })));
  const inSite = rooms.filter((r) => sel.siteId == null || r.siteId === sel.siteId);
  const buildings = uniq(inSite.map((r) => ({ id: r.buildingId, name: r.building })));
  const inBuilding = inSite.filter((r) => sel.buildingId == null || r.buildingId === sel.buildingId);
  return { sites, buildings, rooms: inBuilding };
}

/** Mã DC/Hall khớp lựa chọn; null khi không lọc (Tất cả ở cả 3 cấp). */
export function roomCodes(rooms, sel) {
  if (sel.siteId == null && sel.buildingId == null && sel.roomId == null) return null;
  return new Set(
    rooms
      .filter(
        (r) =>
          (sel.siteId == null || r.siteId === sel.siteId) &&
          (sel.buildingId == null || r.buildingId === sel.buildingId) &&
          (sel.roomId == null || r.id === sel.roomId),
      )
      .map((r) => r.code),
  );
}

/** Thiết bị nằm trong DC/Hall đang chọn. Không có vị trí (thu hồi) → chỉ hiện khi Tất cả. */
export function inRooms(codes, room) {
  return codes == null || (room ? codes.has(room) : false);
}

/**
 * Cụm switch → tập DC/Hall có switch của cụm đó (từ /api/switches).
 * @returns {Map<string, Set<string>>}
 */
export function clusterRooms(switches) {
  const m = new Map();
  for (const s of switches) {
    if (!s.cluster || !s.room) continue;
    if (!m.has(s.cluster)) m.set(s.cluster, new Set());
    m.get(s.cluster).add(s.room);
  }
  return m;
}

/** Subnet hiện theo vị trí: subnet gắn cụm hiện khi cụm có switch trong DC/Hall đang chọn; Anycast / chưa gắn / Master Subnet luôn hiện. */
export function rangeInRooms(codes, range, byCluster) {
  if (codes == null || range.link !== 'Cluster' || !range.cluster) return true;
  const rooms = byCluster.get(range.cluster);
  if (!rooms) return false;
  for (const c of rooms) if (codes.has(c)) return true;
  return false;
}

/** Nhóm switch theo cụm (cụm theo tên, "Chưa có cụm" cuối). */
export function groupByCluster(switches, compare) {
  const m = new Map();
  for (const s of switches) {
    const k = s.cluster ?? '';
    if (!m.has(k)) m.set(k, []);
    m.get(k).push(s);
  }
  return [...m.entries()]
    .sort(([a], [b]) => (a === '' ? 1 : b === '' ? -1 : compare(a, b)))
    .map(([cluster, items]) => ({ cluster, items }));
}
