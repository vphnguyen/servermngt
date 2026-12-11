// Vẽ dây ở Rack view: rê chuột lên server → mỗi nhóm dây (member switch, loại port, màu port) thành 1 đường cong
// từ server tới switch. Hàm thuần (nhận hình chữ nhật đã quy về tọa độ khung vẽ), có unit test.
import { linkColor } from './colors.js';

/** Khóa của một member switch trong Rack view: "switchId-memberNo". */
export const memberKey = (switchId, memberNo) => `${switchId}-${memberNo ?? 0}`;

/**
 * Tính các đường dây.
 * server: { x, y, w, h } — hình chữ nhật server.
 * links: nhóm dây của server (từ API).
 * targets: Map memberKey → { x, y, w, h } — switch đang hiện trên màn hình.
 * Trả về { wires: [{ d, color, x1, y1, x2, y2, link }], missing: [link] } — missing là dây tới switch không hiện.
 */
export function wirePaths(server, links, targets) {
  const wires = [];
  const missing = [];
  const shown = [];
  for (const link of links ?? []) {
    const t = targets.get(memberKey(link.switchId, link.memberNo));
    if (t) shown.push({ link, t });
    else missing.push(link);
  }
  // Điểm ra trên server dàn đều theo chiều cao để các dây không chồng lên nhau.
  const n = shown.length;
  const sCx = server.x + server.w / 2;
  // Dây tới cùng một switch: lệch nhẹ điểm vào theo thứ tự.
  const perTarget = new Map();
  shown.forEach(({ link, t }, i) => {
    const key = memberKey(link.switchId, link.memberNo);
    const k = perTarget.get(key) ?? 0;
    perTarget.set(key, k + 1);
    const tCx = t.x + t.w / 2;
    const sameColumn = Math.abs(tCx - sCx) < Math.max(server.w, t.w) / 2;
    const y1 = server.y + (server.h * (i + 1)) / (n + 1);
    const y2 = t.y + Math.min(t.h - 2, 3 + k * 4);
    let x1, x2, c1, c2;
    if (sameColumn) {
      // Cùng rack: đi ra mép phải rồi vòng vào mép phải switch.
      x1 = server.x + server.w;
      x2 = t.x + t.w;
      const bulge = 28 + Math.min(80, Math.abs(y2 - y1) / 6) + i * 6;
      c1 = [x1 + bulge, y1];
      c2 = [x2 + bulge, y2];
    } else {
      const right = tCx > sCx;
      x1 = right ? server.x + server.w : server.x;
      x2 = right ? t.x : t.x + t.w;
      const dir = right ? 1 : -1;
      const k2 = Math.max(30, Math.abs(x2 - x1) / 2);
      c1 = [x1 + dir * k2, y1];
      c2 = [x2 - dir * k2, y2];
    }
    const r = (v) => Math.round(v * 10) / 10;
    wires.push({
      d: `M${r(x1)},${r(y1)} C${r(c1[0])},${r(c1[1])} ${r(c2[0])},${r(c2[1])} ${r(x2)},${r(y2)}`,
      color: linkColor(link),
      x1: r(x1),
      y1: r(y1),
      x2: r(x2),
      y2: r(y2),
      link,
    });
  });
  return { wires, missing };
}

/** Mô tả một nhóm dây cho tooltip: "LEAF-01 · Data ×2: port0 → et-0/0/1, port1 → et-0/0/2". */
export function linkText(link) {
  const n = link.ports?.length ?? 0;
  return `${link.switch} · ${link.kind}${n > 1 ? ` ×${n}` : ''}: ${(link.ports ?? []).join(', ')}`;
}
