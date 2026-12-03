import { describe, expect, it } from 'vitest';
import { clusterRooms, groupByCluster, inRooms, placeOptions, rangeInRooms, roomCodes } from './location.js';

const rooms = [
  { id: 1, code: 'L03_01', siteId: 1, site: 'HCM', buildingId: 10, building: 'A' },
  { id: 2, code: 'L04_01', siteId: 1, site: 'HCM', buildingId: 11, building: 'B' },
  { id: 3, code: 'H01', siteId: 2, site: 'HN', buildingId: 20, building: 'C' },
];
const all = { siteId: null, buildingId: null, roomId: null };

describe('bộ lọc vị trí', () => {
  it('Tất cả → không lọc', () => {
    expect(roomCodes(rooms, all)).toBeNull();
    expect(inRooms(null, '')).toBe(true);
  });
  it('lọc theo site / building / DC', () => {
    expect([...roomCodes(rooms, { ...all, siteId: 1 })]).toEqual(['L03_01', 'L04_01']);
    expect([...roomCodes(rooms, { ...all, siteId: 1, buildingId: 11 })]).toEqual(['L04_01']);
    expect([...roomCodes(rooms, { ...all, roomId: 3 })]).toEqual(['H01']);
  });
  it('thiết bị thu hồi (không vị trí) ẩn khi có lọc', () => {
    const codes = roomCodes(rooms, { ...all, siteId: 2 });
    expect(inRooms(codes, 'H01')).toBe(true);
    expect(inRooms(codes, 'L03_01')).toBe(false);
    expect(inRooms(codes, '')).toBe(false);
  });
  it('lựa chọn building theo site', () => {
    const o = placeOptions(rooms, { ...all, siteId: 1 });
    expect(o.sites).toHaveLength(2);
    expect(o.buildings.map((b) => b.name)).toEqual(['A', 'B']);
    expect(o.rooms.map((r) => r.code)).toEqual(['L03_01', 'L04_01']);
  });
});

describe('subnet theo vị trí cụm', () => {
  const byCluster = clusterRooms([
    { cluster: 'L03', room: 'L03_01' },
    { cluster: 'MGMT', room: 'L03_01' },
    { cluster: 'MGMT', room: 'L04_01' },
    { cluster: null, room: 'H01' },
  ]);
  const codes = new Set(['L04_01']);
  it('gắn cụm: hiện khi cụm có switch trong DC đang chọn', () => {
    expect(rangeInRooms(codes, { link: 'Cluster', cluster: 'MGMT' }, byCluster)).toBe(true);
    expect(rangeInRooms(codes, { link: 'Cluster', cluster: 'L03' }, byCluster)).toBe(false);
    expect(rangeInRooms(codes, { link: 'Cluster', cluster: 'X' }, byCluster)).toBe(false);
  });
  it('Anycast / chưa gắn / Master Subnet luôn hiện', () => {
    expect(rangeInRooms(codes, { link: 'Anycast' }, byCluster)).toBe(true);
    expect(rangeInRooms(codes, { link: 'Parent' }, byCluster)).toBe(true);
  });
});

describe('groupByCluster', () => {
  it('xếp theo tên cụm, chưa có cụm cuối', () => {
    const g = groupByCluster(
      [{ cluster: 'L04' }, { cluster: null }, { cluster: 'L03' }, { cluster: 'L04' }],
      (a, b) => a.localeCompare(b),
    );
    expect(g.map((x) => [x.cluster, x.items.length])).toEqual([
      ['L03', 1],
      ['L04', 2],
      ['', 1],
    ]);
  });
});
