import { describe, expect, it } from 'vitest';
import { clusterMates, portRows } from './switches.js';

const all = [
  { id: 1, name: 'LEAF-02', cluster: 'L03' },
  { id: 2, name: 'LEAF-01', cluster: 'L03' },
  { id: 3, name: 'MGMT-01', cluster: 'MGMT' },
  { id: 4, name: 'SW-X', cluster: null },
];

describe('clusterMates', () => {
  it('mọi switch cùng cụm, xếp theo tên', () => {
    expect(clusterMates(all, 1).map((s) => s.id)).toEqual([2, 1]);
  });
  it('chưa có cụm: chỉ chính nó; không thấy: rỗng', () => {
    expect(clusterMates(all, 4).map((s) => s.id)).toEqual([4]);
    expect(clusterMates(all, 99)).toEqual([]);
  });
});

describe('portRows', () => {
  it('mặc định 2, giới hạn 1..8', () => {
    expect(portRows({ portRows: 4 })).toBe(4);
    expect(portRows({})).toBe(2);
    expect(portRows({ portRows: 0 })).toBe(2);
    expect(portRows({ portRows: 9 })).toBe(2);
  });
});
