import { loadPref, savePref } from './columns.js';
import { formatCable, formatLoc } from './locfmt.js';

const KEY = 'servermngt.settings';

/** Cài đặt hiển thị của người xem (lưu trong trình duyệt). Dùng chung mọi trang, tự cập nhật giao diện. */
export const settings = $state({
  shortLocation: false, // tọa độ rút gọn: L03_01.F12.U4(4) thay cho L03_01.F12.U4_7
  withBuilding: false, // tọa độ kèm building: HN01.L03_01.F12.U4(4)
  rackSolid: false, // Rack view: thiết bị tô màu đậm như nút (mặc định: nhạt / mờ)
  ...pick(loadPref(KEY, null)),
});

function pick(saved) {
  return saved && typeof saved === 'object'
    ? {
        shortLocation: saved.shortLocation === true,
        withBuilding: saved.withBuilding === true,
        rackSolid: saved.rackSolid === true,
      }
    : {};
}

export function setRackSolid(on) {
  settings.rackSolid = Boolean(on);
  save();
}

function save() {
  savePref(KEY, $state.snapshot(settings));
}

export function setShortLocation(on) {
  settings.shortLocation = Boolean(on);
  save();
}

export function setWithBuilding(on) {
  settings.withBuilding = Boolean(on);
  save();
}

/** Tọa độ của server / switch / thiết bị theo cài đặt hiện tại. */
export function loc(obj) {
  return formatLoc(obj, { short: settings.shortLocation, withBuilding: settings.withBuilding });
}

/** Một dây của server theo cài đặt hiện tại: "(B.Hall): F1.U3_6.port0 <---> F1.U40.et-0/0/2"; "" khi chưa cắm. */
/** Tọa độ switch ở đầu kia dây của port p, theo Settings ("" khi switch chưa có vị trí). */
export function switchLoc(p) {
  return loc({ location: p?.switchLocation, locationShort: p?.switchLocationShort, buildingName: p?.switchBuildingName });
}

/** Chữ hover của một dây: "Switch LEAF-01 · L03_01.F1.U40" (+ ghi chú lỗi nếu có). */
export function switchHover(p) {
  const where = switchLoc(p);
  const s = `Switch ${p.switch}${where ? ` · ${where}` : ' · chưa có vị trí'}`;
  return p.faulty ? `${s}
Dây lỗi${p.faultNote ? ': ' + p.faultNote : ''}` : s;
}

export function cable(srv, p) {
  return formatCable(srv, p, { short: settings.shortLocation, withBuilding: settings.withBuilding });
}
