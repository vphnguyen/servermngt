export const LINK_LABEL = {
  Cluster: 'Cụm switch',
  Unlinked: 'Chưa gắn',
  Anycast: 'Anycast',
  Parent: 'Master Subnet',
};

/**
 * Dựng cây từ danh sách phẳng (đã xếp theo địa chỉ). Range có parentId không tồn tại được coi là gốc.
 * Gắn thêm `childCount` vào từng range.
 * @returns {{ r: object, children: any[] }[]} các nút gốc
 */
export function buildRangeTree(rows) {
  const nodes = new Map(rows.map((r) => [r.id, { r, children: [] }]));
  const roots = [];
  for (const r of rows) {
    const node = nodes.get(r.id);
    const parent = r.parentId != null && r.parentId !== r.id ? nodes.get(r.parentId) : null;
    if (parent) parent.children.push(node);
    else roots.push(node);
  }
  for (const n of nodes.values()) n.r.childCount = n.children.length;
  return roots;
}

/**
 * Trải cây thành các dòng để vẽ bảng.
 * - Không lọc (`match` null): hiện gốc; con chỉ hiện khi id cha nằm trong `expanded`.
 * - Có lọc: hiện range khớp và mọi range tổ tiên của nó (tổ tiên không khớp thì `dim`).
 * @returns {{ r: object, depth: number, open: boolean, dim: boolean }[]}
 */
export function flattenTree(roots, { match = null, expanded = new Set() } = {}) {
  const out = [];
  const keep = new Map(); // node → có nút khớp trong cây con

  function hasMatch(node) {
    if (keep.has(node)) return keep.get(node);
    let ok = match(node.r);
    for (const c of node.children) ok = hasMatch(c) || ok;
    keep.set(node, ok);
    return ok;
  }

  function walk(node, depth) {
    if (match) {
      if (!hasMatch(node)) return;
      const open = node.children.some(hasMatch);
      out.push({ r: node.r, depth, open, dim: !match(node.r) });
      if (open) for (const c of node.children) walk(c, depth + 1);
      return;
    }
    const open = expanded.has(node.r.id) && node.children.length > 0;
    out.push({ r: node.r, depth, open, dim: false });
    if (open) for (const c of node.children) walk(c, depth + 1);
  }

  for (const n of roots) walk(n, 0);
  return out;
}

function ipToInt(a) {
  const p = a.split('.').map(Number);
  return ((p[0] * 256 + p[1]) * 256 + p[2]) * 256 + p[3];
}

function intToIp(n) {
  return [n >>> 24, (n >>> 16) & 255, (n >>> 8) & 255, n & 255].join('.');
}

/** Trạng thái ô của IP không gắn server theo status. */
const FREE_IP_STATE = { Used: 'used', Reserved: 'held', DHCP: 'dhcp', Offline: 'offline' };

/**
 * Ô của lưới IP từ dữ liệu /api/ranges/{id}/ips.
 * state: reserved (network / gateway / broadcast) | used | warn (IP bị gắn cờ) | free,
 * hoặc với IP không gắn server: held (Reserved) | dhcp | offline (Used vẫn là used).
 * label: octet cuối; range lớn hơn /24 thì "octet3.octet4".
 * @returns {{ address: string, label: string, state: string, reason?: string, ip?: object }[]}
 */
export function ipCells(data) {
  const used = new Map(data.ips.map((ip) => [ip.address, ip]));
  const start = ipToInt(data.network);
  const end = ipToInt(data.broadcast);
  const wide = end - start + 1 > 256;
  const out = [];
  for (let n = start; n <= end; n++) {
    const address = intToIp(n);
    const parts = address.split('.');
    const label = wide ? `${parts[2]}.${parts[3]}` : parts[3];
    const ip = used.get(address);
    let state = 'free';
    let reason;
    if (address === data.network) [state, reason] = ['reserved', 'network'];
    else if (address === data.broadcast) [state, reason] = ['reserved', 'broadcast'];
    else if (address === data.gateway) [state, reason] = ['reserved', 'gateway'];
    if (ip) state = ip.warning ? 'warn' : ip.serverId == null ? (FREE_IP_STATE[ip.status] ?? 'used') : 'used';
    out.push({ address, label, state, reason, ip });
  }
  return out;
}
