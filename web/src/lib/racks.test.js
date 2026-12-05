import { describe, expect, it } from 'vitest';
import {
  fitLines,
  usedUnits,
  rackLayout,
  validFont,
  validSize,
  formatAmps,
  groupByRow,
  itemKey,
  locations,
  overlappingItems,
  powerLevel,
  rackRow,
  racksOfRoom,
  validFields,
} from './racks.js';

describe('powerLevel', () => {
  it('vượt ngưỡng / gần ngưỡng / bình thường', () => {
    expect(powerLevel({ over: true, powerW: 5000, powerLimitW: 4500 })).toBe('over');
    expect(powerLevel({ over: false, powerW: 4050, powerLimitW: 4500 })).toBe('near');
    expect(powerLevel({ over: false, powerW: 4000, powerLimitW: 4500 })).toBe('ok');
    expect(powerLevel({ over: false, powerW: 10, powerLimitW: 0 })).toBe('ok');
  });
});

describe('formatAmps', () => {
  it('một chữ số thập phân', () => {
    expect(formatAmps(14.8)).toMatch(/^14[,.]8 A$/);
    expect(formatAmps(0)).toMatch(/^0[,.]0 A$/);
  });
});

const racks = [
  { id: 1, code: 'F12', roomId: 10, room: 'L03_01', roomKind: 'DC', buildingId: 5, building: 'B1', siteId: 1, site: 'HCM' },
  { id: 2, code: 'F2', roomId: 10, room: 'L03_01', roomKind: 'DC', buildingId: 5, building: 'B1', siteId: 1, site: 'HCM' },
  { id: 3, code: 'A1', roomId: 11, room: 'L04_01', roomKind: 'Hall', buildingId: 5, building: 'B1', siteId: 1, site: 'HCM' },
];

describe('locations / racksOfRoom', () => {
  it('site, building, DC duy nhất', () => {
    const loc = locations(racks);
    expect(loc.sites).toEqual([{ id: 1, name: 'HCM' }]);
    expect(loc.buildings).toEqual([{ id: 5, name: 'B1', siteId: 1 }]);
    expect(loc.rooms.map((r) => r.name)).toEqual(['L03_01', 'L04_01']);
    expect(loc.rooms[1].kind).toBe('Hall');
  });
  it('rack trong DC xếp theo bảng chữ cái tự nhiên', () => {
    expect(racksOfRoom(racks, 10).map((r) => r.code)).toEqual(['F2', 'F12']);
  });
});

describe('overlappingItems', () => {
  it('đánh dấu thiết bị chồng U', () => {
    const a = { type: 'server', id: 1, uStart: 1, uHeight: 4 }; // U1-4
    const b = { type: 'server', id: 2, uStart: 4, uHeight: 1 }; // U4
    const c = { type: 'switch', id: 1, uStart: 5, uHeight: 1 }; // U5, sát nhưng không chồng
    const bad = overlappingItems([a, b, c]);
    expect([...bad].sort()).toEqual([itemKey(a), itemKey(b)].sort());
  });
});

describe('rackRow / groupByRow', () => {
  it('dãy là phần chữ cái đầu của mã rack', () => {
    expect(rackRow('F12')).toBe('F');
    expect(rackRow('ab3')).toBe('AB');
    expect(rackRow('12')).toBe('');
  });
  it('nhóm theo dãy, dãy xếp theo bảng chữ cái, không có chữ cái xếp cuối', () => {
    const list = ['12', 'E9', 'F2', 'F12', 'E10', 'H9'].map((code) => ({ code }));
    const g = groupByRow(racksOfRoom(list.map((r) => ({ ...r, roomId: 1 })), 1));
    expect(g.map((x) => x.row)).toEqual(['E', 'F', 'H', '']);
    expect(g[1].racks.map((r) => r.code)).toEqual(['F2', 'F12']);
  });
});

describe('validFields / fitLines', () => {
  it('mặc định: tọa độ + IP public + IP MGMT', () => {
    expect(validFields(null)).toEqual(['location', 'ip', 'ipMgmt']);
    expect(validFields(['serial', 'lạ', 'location'])).toEqual(['location', 'serial']);
    expect(validFields([])).toEqual([]);
  });
  it('dồn dòng thừa vào dòng cuối, bỏ dòng rỗng', () => {
    expect(fitLines(['a', 'b', 'c'], 3)).toEqual(['a', 'b', 'c']);
    expect(fitLines(['a', 'b', 'c'], 2)).toEqual(['a', 'b · c']);
    expect(fitLines(['a', '', 'c'], 1)).toEqual(['a · c']);
  });
});

describe('rackLayout', () => {
  it('Auto cỡ Vừa giữ như cũ: 1U 15px, chữ 10px', () => {
    expect(rackLayout('m', 'auto')).toEqual({ unitPx: 15, rackPx: 196, fontPx: 10, linePx: 11 });
  });
  it('% theo chiều cao 1U, tối thiểu 6px', () => {
    expect(rackLayout('l', '100').fontPx).toBe(20);
    expect(rackLayout('s', '50').fontPx).toBe(6);
  });
  it('giá trị lạ về mặc định', () => {
    expect(validSize('xl')).toBe('m');
    expect(validFont('7')).toBe('auto');
    expect(rackLayout('?', '?').unitPx).toBe(15);
  });
});

describe('usedUnits', () => {
  it('đánh dấu mọi U của thiết bị, bỏ qua thiết bị chưa có U', () => {
    const rack = {
      items: [
        { uStart: 4, uHeight: 4 },
        { uStart: 40, uHeight: 1 },
        { uStart: null, uHeight: 2 },
      ],
    };
    expect([...usedUnits(rack)].sort((a, b) => a - b)).toEqual([4, 5, 6, 7, 40]);
    expect(usedUnits({ items: [] }).size).toBe(0);
  });
});
