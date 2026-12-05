import { describe, expect, it } from 'vitest';
import { switchesForPort } from './connect.js';

const switches = [
  { id: 1, buildingId: 1, portType: 'Quang' },
  { id: 2, buildingId: 1, portType: 'Đồng' },
  { id: 3, buildingId: 2, portType: 'Quang' },
  { id: 4, buildingId: null, portType: 'Quang' },
  { id: 5, buildingId: 1, portType: null },
];
const ids = (l) => l.map((s) => s.id);

describe('switchesForPort', () => {
  it('chỉ switch cùng tòa nhà và cùng loại', () => {
    expect(ids(switchesForPort(switches, { portType: 'quang' }, 1))).toEqual([1]);
    expect(ids(switchesForPort(switches, { portType: 'Đồng' }, 1))).toEqual([2]);
  });
  it('port chưa có loại: chỉ lọc tòa nhà', () => {
    expect(ids(switchesForPort(switches, { portType: null }, 1))).toEqual([1, 2, 5]);
  });
  it('server không có tòa nhà (thu hồi): không switch nào', () => {
    expect(switchesForPort(switches, { portType: null }, null)).toEqual([]);
  });
});
