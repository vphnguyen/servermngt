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
