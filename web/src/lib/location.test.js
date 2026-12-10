import { describe, expect, it } from 'vitest';
import { clusterRooms, groupByCluster, inRooms, placeOptions, prunePlace, rangeInRooms, roomCodes } from './location.js';

const rooms = [
  { id: 1, code: 'L03_01', siteId: 1, site: 'HCM', buildingId: 10, building: 'A' },
  { id: 2, code: 'L04_01', siteId: 1, site: 'HCM', buildingId: 11, building: 'B' },
  { id: 3, code: 'H01', siteId: 2, site: 'HN', buildingId: 20, building: 'C' },
];
const all = { siteIds: [], buildingIds: [], roomIds: [] };

describe('bộ lọc vị trí', () => {
  it('Tất cả → không lọc', () => {
    expect(roomCodes(rooms, all)).toBeNull();
    expect(inRooms(null, '')).toBe(true);
  });
  it('lọc theo site / building / DC', () => {
    expect([...roomCodes(rooms, { ...all, siteIds: [1] })]).toEqual(['L03_01', 'L04_01']);
    expect([...roomCodes(rooms, { ...all, siteIds: [1], buildingIds: [11] })]).toEqual(['L04_01']);
    expect([...roomCodes(rooms, { ...all, roomIds: [3] })]).toEqual(['H01']);
  });
  it('thiết bị thu hồi (không vị trí) ẩn khi có lọc', () => {
    const codes = roomCodes(rooms, { ...all, siteIds: [2] });
    expect(inRooms(codes, 'H01')).toBe(true);
    expect(inRooms(codes, 'L03_01')).toBe(false);
    expect(inRooms(codes, '')).toBe(false);
  });
  it('lựa chọn building theo site', () => {
    const o = placeOptions(rooms, { ...all, siteIds: [1] });
    expect(o.sites).toHaveLength(2);
    expect(o.buildings.map((b) => b.name)).toEqual(['A', 'B']);
    expect(o.rooms.map((r) => r.code)).toEqual(['L03_01', 'L04_01']);
  });
  it('chọn nhiều site / building / DC', () => {
    expect([...roomCodes(rooms, { ...all, siteIds: [1, 2] })]).toEqual(['L03_01', 'L04_01', 'H01']);
    expect([...roomCodes(rooms, { ...all, buildingIds: [10, 20] })]).toEqual(['L03_01', 'H01']);
    expect([...roomCodes(rooms, { ...all, roomIds: [1, 3] })]).toEqual(['L03_01', 'H01']);
  });
  it('bỏ building / DC không còn thuộc site đang chọn', () => {
    expect(prunePlace(rooms, { siteIds: [2], buildingIds: [10, 20], roomIds: [1, 3] })).toEqual({ siteIds: [2], buildingIds: [20], roomIds: [3] });
    expect(prunePlace(rooms, { siteIds: [], buildingIds: [11], roomIds: [1, 2] })).toEqual({ siteIds: [], buildingIds: [11], roomIds: [2] });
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
