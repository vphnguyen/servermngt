import { api } from './api.js';
import { prunePlace, roomCodes } from './location.js';

/**
 * Bộ lọc vị trí dùng chung các tab Server / Switch / Subnet / Layout: Site → Building → DC/Hall.
 * Mỗi cấp chọn được nhiều; mảng rỗng = "Tất cả". Mặc định Tất cả mỗi lần mở trang (không lưu); chuyển tab vẫn giữ lựa chọn.
 */
export const place = $state({ siteIds: [], buildingIds: [], roomIds: [], rooms: [], loaded: false });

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

/** Đổi lựa chọn một cấp; building / DC không còn thuộc cấp trên bị bỏ chọn. */
function apply(sel) {
  const p = prunePlace(place.rooms, sel);
  place.siteIds = p.siteIds;
  place.buildingIds = p.buildingIds;
  place.roomIds = p.roomIds;
}

export function setSites(ids) {
  apply({ siteIds: ids, buildingIds: place.buildingIds, roomIds: place.roomIds });
}

export function setBuildings(ids) {
  apply({ siteIds: place.siteIds, buildingIds: ids, roomIds: place.roomIds });
}

export function setRooms(ids) {
  place.roomIds = ids;
}

/** Chọn đúng một DC/Hall (kèm site, building của nó). */
export function focusRoom(id) {
  const r = place.rooms.find((x) => x.id === id);
  if (!r) return;
  place.siteIds = [r.siteId];
  place.buildingIds = [r.buildingId];
  place.roomIds = [r.id];
}
