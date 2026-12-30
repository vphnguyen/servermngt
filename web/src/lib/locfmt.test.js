import { describe, expect, it } from 'vitest';
import { formatCable, formatLoc } from './locfmt.js';

const s = { location: 'DL06.L01.U3_6', locationShort: 'DL06.L01.U3(4)', buildingName: 'HN01' };

describe('formatLoc', () => {
  it('đầy đủ / rút gọn', () => {
    expect(formatLoc(s)).toBe('DL06.L01.U3_6');
    expect(formatLoc(s, { short: true })).toBe('DL06.L01.U3(4)');
  });
  it('kèm building: liền một khối, không mô tả', () => {
    expect(formatLoc(s, { short: true, withBuilding: true })).toBe('HN01.DL06.L01.U3(4)');
  });
  it('không có vị trí (thu hồi) hoặc không có building: không ghép', () => {
    expect(formatLoc({ location: '', buildingName: 'HN01' }, { withBuilding: true })).toBe('');
    expect(formatLoc({ location: 'A.B.U1_1' }, { withBuilding: true })).toBe('A.B.U1_1');
    expect(formatLoc(null)).toBe('');
  });
});

describe('formatCable', () => {
  const srv = { room: 'L03_01', buildingName: 'HCM02', location: 'L03_01.F1.U3_6', locationShort: 'L03_01.F1.U3(4)', serial: 'SN1' };
  const p = { name: 'port0', switch: 'LEAF-01', switchPort: 'et-0/0/2', switchLocation: 'L03_01.F1.U40', switchLocationShort: 'L03_01.F1.U40', switchBuildingName: 'HCM02' };
  it('cùng Building + Hall: (B.Hall): …', () => {
    expect(formatCable(srv, p)).toBe('(HCM02.L03_01): F1.U3_6.port0 <---> F1.U40.et-0/0/2');
    expect(formatCable(srv, p, { short: true, withBuilding: true })).toBe('(HCM02.L03_01): F1.U3(4).port0 <---> F1.U40.et-0/0/2');
  });
  it('khác Hall: tọa độ đầy đủ, kèm building theo cài đặt', () => {
    const q = { ...p, switchLocation: 'L04_02.F7.U40', switchLocationShort: 'L04_02.F7.U40' };
    expect(formatCable(srv, q)).toBe('L03_01.F1.U3_6.port0 <---> L04_02.F7.U40.et-0/0/2');
    expect(formatCable(srv, q, { short: true, withBuilding: true })).toBe('HCM02.L03_01.F1.U3(4).port0 <---> HCM02.L04_02.F7.U40.et-0/0/2');
  });
  it('khác Building: luôn kèm building', () => {
    expect(formatCable(srv, { ...p, switchBuildingName: 'HN01' })).toBe('HCM02.L03_01.F1.U3_6.port0 <---> HN01.L03_01.F1.U40.et-0/0/2');
  });
  it('chưa cắm / switch chưa có vị trí', () => {
    expect(formatCable(srv, { name: 'port1' })).toBe('');
    expect(formatCable(srv, { ...p, switchLocation: '', switchLocationShort: '', switchBuildingName: '' })).toBe('HCM02.L03_01.F1.U3_6.port0 <---> LEAF-01.et-0/0/2');
  });
});
