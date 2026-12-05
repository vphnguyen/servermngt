import { describe, expect, it } from 'vitest';
import { formatLoc } from './locfmt.js';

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
