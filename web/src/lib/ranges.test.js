import { describe, expect, it } from 'vitest';
import { buildRangeTree, flattenTree, ipCells } from './ranges.js';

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


describe('ipCells', () => {
  it('đánh dấu giữ chỗ, đã dùng, cảnh báo', () => {
    const cells = ipCells({
      network: '10.0.0.0',
      broadcast: '10.0.0.7',
      gateway: '10.0.0.1',
      ips: [
        { address: '10.0.0.2', serial: 'A' },
        { address: '10.0.0.3', serial: 'B', warning: 'Rút dây' },
        { address: '10.0.0.4', serverId: null, status: 'Reserved' },
        { address: '10.0.0.5', serverId: null, status: 'DHCP' },
      ],
    });
    expect(cells.map((c) => c.state)).toEqual(['reserved', 'reserved', 'used', 'warn', 'held', 'dhcp', 'free', 'reserved']);
    expect(cells[0].label).toBe('0');
    expect(cells[1].reason).toBe('gateway');
  });

  it('range lớn hơn /24 ghi 2 octet cuối', () => {
    const cells = ipCells({ network: '10.0.0.0', broadcast: '10.0.1.255', gateway: '', ips: [] });
    expect(cells.length).toBe(512);
    expect(cells[300].label).toBe('1.44');
    expect(cells[300].address).toBe('10.0.1.44');
  });
});
