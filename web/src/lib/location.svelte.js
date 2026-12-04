import { api } from './api.js';
import { roomCodes } from './location.js';

/**
 * Bộ lọc vị trí dùng chung các tab Server / Switch / Subnet / Layout: Site → Building → DC/Hall.
 * null = "Tất cả". Mặc định Tất cả mỗi lần mở trang (không lưu); chuyển tab vẫn giữ lựa chọn.
 */
export const place = $state({ siteId: null, buildingId: null, roomId: null, rooms: [], loaded: false });

let loading = null;

/** Tải danh sách DC/Hall (một lần). */
export function loadLocations() {
  loading ??= api('/api/locations')
    .then((rooms) => {
      place.rooms = rooms;
      place.loaded = true;
    })
    .catch(() => {
      loading = null;
    });
  return loading;
}

/** Tập mã DC/Hall đang chọn, null khi Tất cả. */
export function selectedRooms() {
  return roomCodes(place.rooms, place);
}

export function setSite(id) {
  place.siteId = id;
  place.buildingId = null;
  place.roomId = null;
}

export function setBuilding(id) {
  place.buildingId = id;
  place.roomId = null;
}

export function setRoom(id) {
  place.roomId = id;
}

/** Chọn đúng một DC/Hall (kèm site, building của nó). */
export function focusRoom(id) {
  const r = place.rooms.find((x) => x.id === id);
  if (!r) return;
  place.siteId = r.siteId;
  place.buildingId = r.buildingId;
  place.roomId = r.id;
}
