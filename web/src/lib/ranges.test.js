import { describe, expect, it } from 'vitest';
import { buildRangeTree, flattenTree } from './ranges.js';

const rows = () => [
  { id: 1, cidr: '10.0.0.0/23', parentId: null, zone: null },
  { id: 2, cidr: '10.0.0.0/24', parentId: 1, zone: 'A' },
  { id: 3, cidr: '10.0.0.0/25', parentId: 2, zone: 'B' },
  { id: 4, cidr: '10.0.1.0/24', parentId: 1, zone: 'A' },
  { id: 5, cidr: '10.9.0.0/29', parentId: null, zone: 'B' },
  { id: 6, cidr: '10.8.0.0/29', parentId: 99, zone: null }, // cha không tồn tại → gốc
];

const ids = (lines) => lines.map((l) => l.r.id);

describe('buildRangeTree', () => {
  it('range mẹ ở gốc, đếm số con', () => {
    const roots = buildRangeTree(rows());
    expect(roots.map((n) => n.r.id)).toEqual([1, 5, 6]);
    expect(roots[0].r.childCount).toBe(2);
    expect(roots[0].children[0].r.childCount).toBe(1);
  });
});

describe('flattenTree', () => {
  it('mặc định chỉ hiện range gốc', () => {
    expect(ids(flattenTree(buildRangeTree(rows())))).toEqual([1, 5, 6]);
  });

  it('mở từng cấp theo expanded', () => {
    const tree = buildRangeTree(rows());
    expect(ids(flattenTree(tree, { expanded: new Set([1]) }))).toEqual([1, 2, 4, 5, 6]);
    const lines = flattenTree(tree, { expanded: new Set([1, 2]) });
    expect(ids(lines)).toEqual([1, 2, 3, 4, 5, 6]);
    expect(lines.find((l) => l.r.id === 3).depth).toBe(2);
  });

  it('khi lọc: hiện range khớp kèm range mẹ (mờ), bỏ nhánh không khớp', () => {
    const lines = flattenTree(buildRangeTree(rows()), { match: (r) => r.zone === 'B' });
    expect(ids(lines)).toEqual([1, 2, 3, 5]);
    expect(lines.filter((l) => l.dim).map((l) => l.r.id)).toEqual([1, 2]);
  });
});
