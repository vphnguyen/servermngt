import { loadPref, savePref } from './columns.js';
import { formatLoc } from './locfmt.js';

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
