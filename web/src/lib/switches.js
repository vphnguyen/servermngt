import { naturalCompare } from './text.js';

/** Các switch cùng cụm với switch `id` (theo tên); switch chưa có cụm → chỉ chính nó. */
export function clusterMates(all, id) {
  const sw = all.find((s) => s.id === id);
  if (!sw) return [];
  if (!sw.cluster) return [sw];
  return all.filter((s) => s.cluster === sw.cluster).sort((a, b) => naturalCompare(a.name, b.name));
}

/** Số hàng port khi vẽ mặt switch: 1..8, mặc định 2. */
export function portRows(sw) {
  const n = Number(sw?.portRows);
  return Number.isInteger(n) && n >= 1 && n <= 8 ? n : 2;
}
