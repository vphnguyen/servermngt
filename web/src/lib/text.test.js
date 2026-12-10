import { describe, expect, it } from 'vitest';
import {
  canOperate,
  formatChange,
  formatPower,
  formatTime,
  matches,
  naturalCompare,
  normalize,
  speedPrefix,
} from './text.js';

describe('canOperate', () => {
  it('chỉ Vận hành và Quản trị được ghi', () => {
    expect(canOperate({ role: 'Xem' })).toBe(false);
    expect(canOperate({ role: 'Vận hành' })).toBe(true);
    expect(canOperate({ role: 'Quản trị' })).toBe(true);
    expect(canOperate(null)).toBe(false);
  });
});

describe('speedPrefix', () => {
  it('giống domain.SpeedPrefix', () => {
    expect(speedPrefix('25G')).toBe('et-');
    expect(speedPrefix('100G')).toBe('et-');
    expect(speedPrefix('10G')).toBe('xe-');
    expect(speedPrefix(' 1g ')).toBe('ge-');
    expect(speedPrefix('')).toBe('');
    expect(speedPrefix('abc')).toBe('');
  });
});

describe('formatTime', () => {
  it('đọc giờ UTC của SQLite', () => {
    expect(formatTime('2026-12-02 08:00:00')).toMatch(/^\d{2}\/12\/2026 \d{2}:00:00$/);
    expect(formatTime('')).toBe('');
    expect(formatTime('không phải ngày')).toBe('không phải ngày');
  });
});

describe('formatChange', () => {
  it('hiển thị JSON dạng khóa: giá trị', () => {
    expect(formatChange('{"port":"port0","switch":"LEAF-01"}')).toBe('port: port0 · switch: LEAF-01');
    expect(formatChange('{"IP":["10.0.0.2","10.0.0.3"],"range":"10.0.0.0/24"}')).toBe(
      'IP: 10.0.0.2, 10.0.0.3 · range: 10.0.0.0/24',
    );
    expect(formatChange('Import từ Excel')).toBe('Import từ Excel');
    expect(formatChange(null)).toBe('');
  });
});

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
  it('cụm trong ngoặc kép phải bằng đúng giá trị một trường', () => {
    const f = ['cidr', 'note'];
    const a = { cidr: '42.115.20.96/29', note: '' };
    const b = { cidr: '42.116.211.192/28', note: 'chuyển từ 42.115.20.96/29' };
    const c = { cidr: '10.0.0.0/24', note: '' };
    expect(matches(a, '"42.115.20.96/29"', f)).toBe(true);
    expect(matches(b, '"42.115.20.96/29"', f)).toBe(false); // chỉ nhắc trong ghi chú
    expect(matches(b, '42.115.20.96/29', f)).toBe(true); // không ngoặc kép: tìm chuỗi con như cũ
    expect(matches(c, '"10.0.0.0/2"', f)).toBe(false);
    expect(matches(a, '"42.115.20.96/29" 42.115', f)).toBe(true); // kết hợp với từ thường
    expect(matches({ status: 'Đang dùng' }, '"dang dung"', ['status'])).toBe(true);
    expect(matches(a, '""', f)).toBe(true);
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
