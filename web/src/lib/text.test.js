import { describe, expect, it } from 'vitest';
import { formatPower, matches, naturalCompare, normalize } from './text.js';

describe('normalize', () => {
  it('bỏ dấu tiếng Việt và chữ đ', () => {
    expect(normalize('Máy chủ Đà Nẵng')).toBe('may chu da nang');
    expect(normalize(null)).toBe('');
  });
});

describe('matches', () => {
  const s = { serial: 'SN-A', name: 'srv-a', group: 'HLS 1', location: 'L03_01.F12.U4_7' };
  const fields = ['serial', 'name', 'group', 'location'];

  it('query rỗng khớp tất cả', () => {
    expect(matches(s, '  ', fields)).toBe(true);
  });
  it('mọi từ phải có mặt, không phân biệt hoa thường', () => {
    expect(matches(s, 'hls f12', fields)).toBe(true);
    expect(matches(s, 'hls f13', fields)).toBe(false);
  });
  it('không phân biệt dấu', () => {
    expect(matches({ note: 'Đang chạy thử' }, 'dang chay', ['note'])).toBe(true);
  });
});

describe('naturalCompare', () => {
  it('xếp số theo giá trị', () => {
    expect(['F12', 'F2', 'F1'].sort(naturalCompare)).toEqual(['F1', 'F2', 'F12']);
    expect(['L03_01.F1.U15_18', 'L03_01.F1.U3_6'].sort(naturalCompare)).toEqual([
      'L03_01.F1.U3_6',
      'L03_01.F1.U15_18',
    ]);
  });
  it('giá trị rỗng xếp cuối', () => {
    expect(['', 'B', null, 'A'].sort(naturalCompare)).toEqual(['A', 'B', '', null]);
  });
});

describe('formatPower', () => {
  it('dưới 1000 W hiển thị W, từ 1000 W hiển thị kW', () => {
    expect(formatPower(850)).toBe('850 W');
    expect(formatPower(4500)).toBe('4,5 kW');
    expect(formatPower(null)).toBe('');
  });
});
