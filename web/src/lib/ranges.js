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
 * - Có lọc: hiện range khớp, mọi range tổ tiên của nó (tổ tiên không khớp thì `dim`)
 *   và toàn bộ range con của range khớp (tìm một Master Subnet → thấy hết subnet bên trong).
 * - `gaps`: giữa các subnet con của range đang mở, chèn dòng khoảng IP trống { gap, depth, parent }.
 *   true = mọi range mẹ; hàm `(r) => boolean` = chỉ range mẹ được chọn (bấm chip "còn trống").
 * @returns {({ r: object, depth: number, open: boolean, dim: boolean } | { gap: object, depth: number, parent: object })[]}
 */
export function flattenTree(roots, { match = null, expanded = new Set(), gaps = false } = {}) {
  const out = [];
  const keep = new Map(); // node → có nút khớp trong cây con

  function hasMatch(node) {
    if (keep.has(node)) return keep.get(node);
    let ok = match(node.r);
    for (const c of node.children) ok = hasMatch(c) || ok;
    keep.set(node, ok);
    return ok;
  }

  const showGaps = typeof gaps === 'function' ? gaps : () => Boolean(gaps);

  function children(node, depth, each) {
    if (!showGaps(node.r)) {
      for (const c of node.children) each(c);
      return;
    }
    const kids = [...node.children].sort((a, b) => cidrStart(a.r.cidr) - cidrStart(b.r.cidr));
    const holes = childGaps(node.r.cidr, kids.map((c) => c.r.cidr));
    let h = 0;
    for (const c of kids) {
      while (h < holes.length && holes[h].start < cidrStart(c.r.cidr)) out.push({ gap: holes[h++], depth: depth + 1, parent: node.r });
      each(c);
    }
    while (h < holes.length) out.push({ gap: holes[h++], depth: depth + 1, parent: node.r });
  }

  function walk(node, depth, inMatched = false) {
    if (match && !inMatched) {
      if (!hasMatch(node)) return;
      const self = match(node.r);
      // Range khớp: mở hết cây con. Không khớp: chỉ mở nhánh có range khớp.
      const open = node.children.length > 0 && (self || node.children.some(hasMatch));
      out.push({ r: node.r, depth, open, dim: !self });
      if (open) children(node, depth, (c) => walk(c, depth + 1, self));
      return;
    }
    const open = node.children.length > 0 && (inMatched || expanded.has(node.r.id));
    out.push({ r: node.r, depth, open, dim: false });
    if (open) children(node, depth, (c) => walk(c, depth + 1, inMatched));
  }

  for (const n of roots) walk(n, 0);
  return out;
}

function cidrStart(cidr) {
  return ipToInt(String(cidr).split('/')[0]);
}

function cidrEnd(cidr) {
  const [, bits] = String(cidr).split('/');
  return cidrStart(cidr) + 2 ** (32 - Number(bits)) - 1;
}

/** Khối CIDR lớn nhất bắt đầu đúng tại `start`, nằm trọn trong [start, end]. */
export function largestBlock(start, end) {
  let size = 1;
  while (size < 2 ** 32 && start % (size * 2) === 0 && start + size * 2 - 1 <= end) size *= 2;
  return `${intToIp(start)}/${32 - Math.log2(size)}`;
}

/**
 * Khoảng IP trống giữa các subnet con trong subnet mẹ.
 * @returns {{ start: number, end: number, first: string, last: string, count: number, suggest: string, blocks: string[] }[]}
 */
export function childGaps(parentCidr, childCidrs) {
  const ps = cidrStart(parentCidr);
  const pe = cidrEnd(parentCidr);
  const spans = childCidrs.map((c) => [cidrStart(c), cidrEnd(c)]).sort((a, b) => a[0] - b[0]);
  const out = [];
  let cur = ps;
  const push = (a, b) => {
    if (b < a) return;
    out.push({ start: a, end: b, first: intToIp(a), last: intToIp(b), count: b - a + 1, suggest: largestBlock(a, b), blocks: coverBlocks(a, b) });
  };
  for (const [s, e] of spans) {
    if (s > cur) push(cur, Math.min(s - 1, pe));
    cur = Math.max(cur, e + 1);
  }
  push(cur, pe);
  return out;
}

function ipToInt(a) {
  const p = a.split('.').map(Number);
  return ((p[0] * 256 + p[1]) * 256 + p[2]) * 256 + p[3];
}

function intToIp(n) {
  return [n >>> 24, (n >>> 16) & 255, (n >>> 8) & 255, n & 255].join('.');
}

/**
 * Khoảng địa chỉ của một CIDR: IP đầu, IP cuối, số địa chỉ (kể cả network / broadcast).
 * @param {string} cidr vd "42.115.22.176/28"
 * @returns {{ first: string, last: string, size: number }}
 */
export function cidrSpan(cidr) {
  const [addr, b] = cidr.split('/');
  const size = 2 ** (32 - Number(b));
  const start = Math.floor(ipToInt(addr) / size) * size;
  return { first: intToIp(start), last: intToIp(start + size - 1), size };
}

/**
 * Địa chỉ giữ chỗ của subnet (từ /api/ranges/{id}/ips): Map địa chỉ → 'network' | 'gateway' | 'broadcast'.
 * Subnet có thể có nhiều gateway (`gateways`). Anycast không giữ chỗ gì.
 */
export function reservedAddrs(data) {
  const m = new Map();
  if (data.anycast) return m;
  m.set(data.network, 'network');
  for (const g of data.gateways ?? []) m.set(g, 'gateway');
  m.set(data.broadcast, 'broadcast');
  return m;
}

/**
 * n địa chỉ đầu sau network của CIDR (gợi ý gateway khi tạo subnet), không lấn broadcast.
 * CIDR sai hoặc subnet quá nhỏ → ít hơn n (có thể rỗng).
 */
export function firstHosts(cidr, n) {
  const m = /^(\d{1,3}(?:\.\d{1,3}){3})\/(\d{1,2})$/.exec(String(cidr ?? '').trim());
  if (!m || n <= 0) return [];
  const bits = Number(m[2]);
  if (bits > 32 || m[1].split('.').some((o) => Number(o) > 255)) return [];
  const size = 2 ** (32 - bits);
  const net = ipToInt(m[1]) - (ipToInt(m[1]) % size);
  const out = [];
  for (let k = 1; k < size - 1 && out.length < n; k++) out.push(intToIp(net + k));
  return out;
}

/** Trạng thái ô của IP không gắn server theo status. */
const FREE_IP_STATE = { Used: 'used', Reserved: 'held', DHCP: 'dhcp', Offline: 'offline' };

/**
 * Ô của lưới IP từ dữ liệu /api/ranges/{id}/ips.
 * state: reserved (network / gateway / broadcast; Anycast không có) | used | warn (IP bị gắn cờ) | free,
 * hoặc với IP không gắn server: held (Reserved) | dhcp | offline (Used vẫn là used).
 * label: octet cuối; range lớn hơn /24 thì "octet3.octet4".
 * @returns {{ address: string, label: string, state: string, reason?: string, ip?: object }[]}
 */
export function ipCells(data) {
  const used = new Map(data.ips.map((ip) => [ip.address, ip]));
  const held = reservedAddrs(data);
  const start = ipToInt(data.network);
  const end = ipToInt(data.broadcast);
  const wide = end - start + 1 > 256;
  const out = [];
  for (let n = start; n <= end; n++) {
    const address = intToIp(n);
    const parts = address.split('.');
    const label = wide ? `${parts[2]}.${parts[3]}` : parts[3];
    const ip = used.get(address);
    const reason = held.get(address);
    let state = reason ? 'reserved' : 'free';
    if (ip) state = ip.warning ? 'warn' : ip.serverId == null ? (FREE_IP_STATE[ip.status] ?? 'used') : 'used';
    out.push({ address, label, state, reason, ip });
  }
  return out;
}

/**
 * Số liệu IP của một subnet (từ /api/ranges/{id}/ips) cho biểu đồ tròn:
 * used = IP đã cấp (server, Used, DHCP, Offline); reserved = network / gateway / broadcast + IP trạng thái Reserved; free = còn lại.
 */
export function ipSummary(data) {
  const total = ipToInt(data.broadcast) - ipToInt(data.network) + 1;
  const held = reservedAddrs(data);
  let used = 0;
  let reserved = held.size;
  for (const ip of data.ips) {
    if (held.has(ip.address)) continue;
    if (ip.serverId == null && ip.status === 'Reserved') reserved++;
    else used++;
  }
  return { total, used, reserved, free: Math.max(0, total - used - reserved) };
}

/**
 * Danh sách IP của subnet, gộp các IP trống liền nhau thành một dòng "đầu – cuối".
 * Không duyệt từng địa chỉ nên dùng được cho subnet lớn.
 * @returns {({ kind: 'ip', address: string, ip?: object, reason?: string } | { kind: 'free', first: string, last: string, count: number })[]}
 */
export function ipListRows(data) {
  const marks = new Map();
  const put = (address, row) => marks.set(ipToInt(address), { kind: 'ip', address, ...row });
  const held = reservedAddrs(data);
  for (const [address, reason] of held) put(address, { reason });
  for (const ip of data.ips) put(ip.address, { ip, reason: held.get(ip.address) });
  const keys = [...marks.keys()].sort((a, b) => a - b);
  const out = [];
  let cur = ipToInt(data.network);
  for (const k of keys) {
    if (k > cur) out.push({ kind: 'free', first: intToIp(cur), last: intToIp(k - 1), count: k - cur });
    out.push(marks.get(k));
    cur = k + 1;
  }
  return out;
}

/** Phủ khoảng IP [start, end] bằng ít khối CIDR nhất (khối lớn nhất có thể ở mỗi bước). */
export function coverBlocks(start, end) {
  const out = [];
  let cur = start;
  while (cur <= end) {
    const b = largestBlock(cur, end);
    out.push(b);
    cur += 2 ** (32 - Number(b.split('/')[1]));
  }
  return out;
}

/** Các khối /bits nằm trọn trong [start, end], tối đa `max` khối. */
export function blocksOfSize(start, end, bits, max = 64) {
  const size = 2 ** (32 - bits);
  const out = [];
  for (let s = Math.ceil(start / size) * size; s + size - 1 <= end && out.length < max; s += size) out.push(`${intToIp(s)}/${bits}`);
  return out;
}

/**
 * Điền sẵn form "Thêm subnet con" của subnet `r`: Master Subnet = r, cùng loại, cùng Gắn với và VLAN
 * (Master Subnet / Anycast không truyền xuống), CIDR = khối trống đầu tiên nhỏ hơn r (subnet lá: nửa đầu).
 * @param {object} r subnet mẹ (dòng /api/ranges)
 * @param {object[]} rows mọi subnet
 */
export function childPreset(r, rows) {
  const bits = Number(r.cidr.split('/')[1]);
  const kids = rows.filter((x) => x.parentId === r.id).map((x) => x.cidr);
  let cidr = childGaps(r.cidr, kids)[0]?.blocks[0] ?? '';
  if (cidr === r.cidr) cidr = bits < 32 ? `${r.cidr.split('/')[0]}/${bits + 1}` : '';
  const link =
    r.link === 'Cluster' ? (r.cluster ?? '') : r.link === 'Unlinked' ? 'Chưa gắn' : ''; // Master Subnet, Anycast: chọn lại
  return { cidr, parent: r.cidr, kind: r.kind, link, vlan: link && r.vlanNo ? String(r.vlanNo) : '' };
}

/**
 * Gợi ý CIDR cho subnet con, chia theo prefix (giống phpIPAM): mỗi prefix từ /(mẹ+1) tới /maxBits
 * liệt kê các khối trống (không chồng subnet con đã có), tối đa `perPrefix` khối; `total` = tổng số khối trống.
 * Prefix không còn khối trống thì bỏ.
 * @returns {{ bits: number, total: number, blocks: string[] }[]}
 */
export function freeBlocksByPrefix(parentCidr, childCidrs, { maxBits = 30, perPrefix = 32 } = {}) {
  const pBits = Number(String(parentCidr).split('/')[1]);
  if (!Number.isInteger(pBits) || pBits >= 32) return [];
  const gaps = childGaps(parentCidr, childCidrs);
  const out = [];
  for (let bits = pBits + 1; bits <= Math.max(maxBits, pBits + 1) && bits <= 32; bits++) {
    const size = 2 ** (32 - bits);
    let total = 0;
    const blocks = [];
    for (const g of gaps) {
      const n = Math.floor((g.end + 1) / size) - Math.ceil(g.start / size);
      if (n <= 0) continue;
      total += n;
      if (blocks.length < perPrefix) blocks.push(...blocksOfSize(g.start, g.end, bits, perPrefix - blocks.length));
    }
    if (total > 0) out.push({ bits, total, blocks });
  }
  return out;
}

/**
 * Space map của subnet mẹ (giống phpIPAM): chia không gian địa chỉ thành tối đa 256 ô bằng nhau
 * (mỗi ô `unit` địa chỉ, khối /`unitBits`), đánh dấu ô thuộc subnet con nào / trống.
 * `children`: các subnet con ({ cidr, ... }), trả về `kids` đã xếp theo địa chỉ; `cell.kid` là chỉ số trong `kids`.
 * Ô trống có `block`: khối CIDR lớn nhất còn trống chứa ô đó (để thêm subnet con).
 * @returns {{ unit: number, unitBits: number, kids: object[], cells: { start: number, ip: string, label: number, state: 'child'|'partial'|'free', kid: number|null, block: string|null }[] }}
 */
export function spaceMap(parentCidr, children) {
  const ps = cidrStart(parentCidr);
  const size = cidrEnd(parentCidr) - ps + 1;
  const count = Math.min(size, 256);
  const unit = size / count;
  const kids = [...children].sort((a, b) => cidrStart(a.cidr) - cidrStart(b.cidr));
  const spans = kids.map((k) => [cidrStart(k.cidr), cidrEnd(k.cidr)]);
  const gaps = childGaps(parentCidr, kids.map((k) => k.cidr));
  const cells = [];
  let k = 0;
  for (let i = 0; i < count; i++) {
    const a = ps + i * unit;
    const b = a + unit - 1;
    while (k < spans.length && spans[k][1] < a) k++;
    let state = 'free';
    let kid = null;
    let block = null;
    if (k < spans.length && spans[k][0] <= b) {
      kid = k;
      state = spans[k][0] <= a && spans[k][1] >= b ? 'child' : 'partial';
    } else {
      const g = gaps.find((x) => x.start <= a && a <= x.end);
      block = g?.blocks.find((c) => cidrStart(c) <= a && a <= cidrEnd(c)) ?? null;
    }
    const label = unit < 256 ? a & 255 : unit < 65536 ? (a >>> 8) & 255 : (a >>> 16) & 255;
    cells.push({ start: a, ip: intToIp(a), label, state, kid, block });
  }
  return { unit, unitBits: 32 - Math.log2(unit), kids, cells };
}

/**
 * Các hàng chia khối của Space map: subnet mẹ /P chia thành /P+1 … /P+depth (subnet mẹ /24 → /25 … /29).
 * Mỗi khối: 'child' (đúng bằng một subnet con), 'used' (nằm trọn trong một subnet con lớn hơn),
 * 'partial' (có subnet con nhỏ hơn bên trong), 'free' (trống). `kid`: chỉ số subnet con (theo địa chỉ) khi child/used.
 * @returns {{ bits: number, segs: { cidr: string, label: string, state: 'child'|'used'|'partial'|'free', kid: number|null }[] }[]}
 */
export function spaceLevels(parentCidr, children, depth = 5) {
  const pBits = Number(String(parentCidr).split('/')[1]);
  if (!Number.isInteger(pBits) || pBits >= 32) return [];
  const ps = cidrStart(parentCidr);
  const kids = [...children].sort((a, b) => cidrStart(a.cidr) - cidrStart(b.cidr));
  const spans = kids.map((k) => [cidrStart(k.cidr), cidrEnd(k.cidr)]);
  const out = [];
  for (let bits = pBits + 1; bits <= Math.min(32, pBits + depth); bits++) {
    const size = 2 ** (32 - bits);
    const n = 2 ** (bits - pBits);
    const segs = [];
    for (let i = 0; i < n; i++) {
      const a = ps + i * size;
      const b = a + size - 1;
      let state = 'free';
      let kid = null;
      for (let k = 0; k < spans.length; k++) {
        const [s, e] = spans[k];
        if (e < a || s > b) continue;
        if (s <= a && e >= b) {
          kid = k;
          state = s === a && e === b ? 'child' : 'used';
        } else state = 'partial';
        break;
      }
      const label = size < 256 ? `.${a & 255}` : size < 65536 ? `.${(a >>> 8) & 255}.0` : `.${(a >>> 16) & 255}.0.0`;
      segs.push({ cidr: `${intToIp(a)}/${bits}`, label, state, kid });
    }
    out.push({ bits, segs });
  }
  return out;
}
