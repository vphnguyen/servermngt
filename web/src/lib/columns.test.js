import { describe, expect, it } from 'vitest';
import { compareValues, ipKey, mergeColumns, moveColumn, nextSort, shiftColumn } from './columns.js';

const defs = [{ id: 'a' }, { id: 'b' }, { id: 'c', hidden: true }];

describe('mergeColumns', () => {
  it('không có cấu hình đã lưu → thứ tự mặc định, cột hidden bị ẩn', () => {
    expect(mergeColumns(defs, null)).toEqual([
      { id: 'a', visible: true },
      { id: 'b', visible: true },
      { id: 'c', visible: false },
    ]);
  });

  it('giữ thứ tự đã lưu, bỏ cột lạ/trùng, thêm cột mới vào cuối', () => {
    const saved = [{ id: 'b', visible: false }, { id: 'zz' }, { id: 'b' }, { id: 'a' }];
    expect(mergeColumns(defs, saved)).toEqual([
      { id: 'b', visible: false },
      { id: 'a', visible: true },
      { id: 'c', visible: false },
    ]);
  });

  it('dữ liệu hỏng → mặc định', () => {
    expect(mergeColumns(defs, 'rác').map((c) => c.id)).toEqual(['a', 'b', 'c']);
  });
});

describe('moveColumn / shiftColumn', () => {
  const cols = mergeColumns(defs, null);
  it('kéo cột tới vị trí cột khác', () => {
    expect(moveColumn(cols, 'c', 'a').map((c) => c.id)).toEqual(['c', 'a', 'b']);
    expect(moveColumn(cols, 'a', 'c').map((c) => c.id)).toEqual(['b', 'c', 'a']);
  });
  it('dời lên/xuống, không vượt biên', () => {
    expect(shiftColumn(cols, 'b', -1).map((c) => c.id)).toEqual(['b', 'a', 'c']);
    expect(shiftColumn(cols, 'a', -1)).toBe(cols);
    expect(shiftColumn(cols, 'c', 1)).toBe(cols);
  });
});

describe('nextSort', () => {
  it('tăng → giảm → bỏ', () => {
    let s = nextSort(null, 'a');
    expect(s).toEqual({ id: 'a', dir: 'asc' });
    s = nextSort(s, 'a');
    expect(s).toEqual({ id: 'a', dir: 'desc' });
    expect(nextSort(s, 'a')).toBeNull();
    expect(nextSort(s, 'b')).toEqual({ id: 'b', dir: 'asc' });
  });
});

describe('compareValues', () => {
  it('số theo giá trị, chuỗi theo thứ tự tự nhiên', () => {
    expect(compareValues(9, 10)).toBeLessThan(0);
    expect(compareValues('F2', 'F12')).toBeLessThan(0);
    expect(compareValues('F2', 'F12', 'desc')).toBeGreaterThan(0);
  });
  it('giá trị rỗng luôn cuối', () => {
    expect(compareValues(null, 1)).toBeGreaterThan(0);
    expect(compareValues('', 'a', 'desc')).toBeGreaterThan(0);
    expect(compareValues(null, '')).toBe(0);
  });
});

describe('ipKey', () => {
  it('so IP theo giá trị số', () => {
    expect(ipKey('10.0.0.9')).toBeLessThan(ipKey('10.0.0.10'));
    expect(ipKey('9.255.255.255')).toBeLessThan(ipKey('10.0.0.0'));
    expect(ipKey('')).toBeNull();
  });
});
