/**
 * Tọa độ hiển thị của server / switch.
 * short: L03_01.F12.U4(4) thay cho L03_01.F12.U4_7.
 * withBuilding: ghép tên building (không mô tả) liền phía trước: HN01.DL06.L01.U3(4).
 */
export function formatLoc(obj, { short = false, withBuilding = false } = {}) {
  if (!obj) return '';
  const base = (short ? obj.locationShort : obj.location) || obj.location || '';
  if (!base || !withBuilding || !obj.buildingName) return base;
  return `${obj.buildingName}.${base}`;
}

/**
 * Một dây (quyết định 2026-12-31), theo cài đặt tọa độ rút gọn / kèm building:
 *   cùng Building + DC/Hall: "(HCM02.L03_01): F1.U3_6.port0 <---> F1.U40.et-0/0/2"
 *   khác DC/Hall: tọa độ đầy đủ, không "(…):": "L03_01.F1.U3_6.port0 <---> L04_02.F7.U40.et-0/0/2"
 *   (khác Building: luôn kèm building mỗi đầu).
 * @param {object} srv server ({ room, buildingName, location, locationShort })
 * @param {object} p port của server ({ name, switch, switchPort, switchLocation, switchLocationShort, switchBuildingName })
 * @returns {string} "" khi port chưa cắm
 */
export function formatCable(srv, p, { short = false, withBuilding = false } = {}) {
  if (!p?.switchPort) return '';
  const srvLoc = (short ? srv.locationShort : srv.location) || srv.location || '';
  const swLoc = (short ? p.switchLocationShort : p.switchLocation) || p.switchLocation || '';
  const srvRoom = srv.room || srvLoc.split('.')[0] || '';
  const swRoom = swLoc.split('.')[0] || '';
  const strip = (s, room) => (s.startsWith(room + '.') ? s.slice(room.length + 1) : s);
  if (srvLoc && swLoc && srvRoom === swRoom && (srv.buildingName ?? '') === (p.switchBuildingName ?? '')) {
    const head = srv.buildingName ? `${srv.buildingName}.${srvRoom}` : srvRoom;
    return `(${head}): ${strip(srvLoc, srvRoom)}.${p.name} <---> ${strip(swLoc, swRoom)}.${p.switchPort}`;
  }
  const withB = withBuilding || (srv.buildingName ?? '') !== (p.switchBuildingName ?? '');
  const full = (loc, b, fallback) => (loc ? (withB && b ? `${b}.${loc}` : loc) : fallback);
  return `${full(srvLoc, srv.buildingName, srv.serial ?? '?')}.${p.name} <---> ${full(swLoc, p.switchBuildingName, p.switch)}.${p.switchPort}`;
}
