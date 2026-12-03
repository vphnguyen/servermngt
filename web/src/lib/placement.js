/**
 * Tìm chỗ trống trong rack để đặt server (thêm mới / chuyển / khôi phục).
 * Server vẫn kiểm tra lại (chồng U, vượt nóc rack); đây chỉ để gợi ý.
 */

/** Mảng U đã chiếm: used[u] = nhãn thiết bị (u từ 1). Bỏ qua server `excludeId` (đang chuyển). */
export function occupancy(rack, excludeId = null) {
  const used = new Array(rack.uCount + 1).fill(null);
  for (const it of rack.items ?? []) {
    if (it.type === 'server' && it.id === excludeId) continue;
    for (let u = it.uStart; u < it.uStart + Math.max(it.uHeight, 1); u++) {
      if (u >= 1 && u <= rack.uCount && used[u] == null) used[u] = it.label;
    }
  }
  return used;
}

/** Các U bắt đầu đặt vừa thiết bị cao `height` U, tăng dần. */
export function fitStarts(rack, height, excludeId = null) {
  const used = occupancy(rack, excludeId);
  const h = Math.max(height, 1);
  const out = [];
  let run = 0;
  for (let u = 1; u <= rack.uCount; u++) {
    run = used[u] == null ? run + 1 : 0;
    if (run >= h) out.push(u - h + 1);
  }
  return out;
}

/** Các đoạn U trống liên tiếp: [{ from, to, size }]. */
export function freeRuns(rack, excludeId = null) {
  const used = occupancy(rack, excludeId);
  const out = [];
  let start = null;
  for (let u = 1; u <= rack.uCount + 1; u++) {
    const free = u <= rack.uCount && used[u] == null;
    if (free && start == null) start = u;
    if (!free && start != null) {
      out.push({ from: start, to: u - 1, size: u - start });
      start = null;
    }
  }
  return out;
}

/** "U4–U7" hoặc "U4". */
export function unitSpan(from, to) {
  return from === to ? `U${from}` : `U${from}–U${to}`;
}
