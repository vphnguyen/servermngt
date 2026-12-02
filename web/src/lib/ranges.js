export const LINK_LABEL = {
  Cluster: 'Cụm switch',
  Unlinked: 'Chưa gắn',
  Anycast: 'Anycast',
  Parent: 'Range mẹ',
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
