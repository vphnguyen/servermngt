import { loadPref, savePref } from './columns.js';

const KEY = 'servermngt.settings';

/** Cài đặt hiển thị của người xem (lưu trong trình duyệt). Dùng chung mọi trang, tự cập nhật giao diện. */
export const settings = $state({
  shortLocation: false, // tọa độ rút gọn: L03_01.F12.U4(4) thay cho L03_01.F12.U4_7
  ...pick(loadPref(KEY, null)),
});

function pick(saved) {
  return saved && typeof saved === 'object' ? { shortLocation: saved.shortLocation === true } : {};
}

export function setShortLocation(on) {
  settings.shortLocation = Boolean(on);
  savePref(KEY, $state.snapshot(settings));
}

/** Tọa độ của server / switch / thiết bị theo cài đặt hiện tại. */
export function loc(obj) {
  if (!obj) return '';
  return (settings.shortLocation ? obj.locationShort : obj.location) || obj.location || '';
}
