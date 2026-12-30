// Popup "việc cần chuẩn hóa" ở Tổng quan: bấm Ignore (2h) thì ẩn 2 giờ với người dùng đó trên trình duyệt này.
// Lưu ở localStorage (tiện ích riêng từng trình duyệt); đọc / ghi lỗi (chế độ riêng tư…) thì coi như chưa ẩn.

export const SNOOZE_MS = 2 * 60 * 60 * 1000;

const key = (username) => `servermngt.issuesSnooze.${username}`;

function store() {
  try {
    return globalThis.localStorage ?? null;
  } catch {
    return null;
  }
}

/** Còn trong thời gian ẩn không. */
export function isSnoozed(username, now = Date.now(), storage = store()) {
  try {
    const until = Number(storage?.getItem(key(username)) ?? 0);
    return until > now;
  } catch {
    return false;
  }
}

/** Ẩn popup 2 giờ kể từ `now`. */
export function snooze(username, now = Date.now(), storage = store()) {
  try {
    storage?.setItem(key(username), String(now + SNOOZE_MS));
  } catch {
    /* không lưu được: lần sau vẫn hiện */
  }
}
