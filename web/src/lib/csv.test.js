import { describe, expect, it } from 'vitest';
import { csvCell, csvFileName, toCSV } from './csv.js';

describe('csvCell', () => {
  it('bọc ngoặc kép khi cần', () => {
    expect(csvCell('a;b', ';')).toBe('"a;b"');
    expect(csvCell('a;b', ',')).toBe('a;b');
    expect(csvCell('a,b', ',')).toBe('"a,b"');
    expect(csvCell('nói "x"')).toBe('"nói ""x"""');
    expect(csvCell('dòng 1\ndòng 2')).toBe('"dòng 1\ndòng 2"');
    expect(csvCell(' cách ')).toBe('" cách "');
  });

  it('không để Excel chạy công thức, nhưng giữ số âm', () => {
    expect(csvCell('=1+1')).toBe("'=1+1");
    expect(csvCell('@SUM(A1)')).toBe("'@SUM(A1)");
    expect(csvCell('-5')).toBe('-5');
    expect(csvCell('-1.5')).toBe('-1.5');
  });

  it('rỗng và số', () => {
    expect(csvCell(null)).toBe('');
    expect(csvCell(undefined)).toBe('');
    expect(csvCell(0)).toBe('0');
  });
});

describe('toCSV', () => {
  it('có BOM, tiêu đề, CRLF', () => {
    const cols = [
      { label: 'Serial', value: (r) => r.serial },
      { label: 'Ghi chú', value: (r) => r.note },
    ];
    const out = toCSV(cols, [{ serial: 'SN-1', note: 'a;b' }, { serial: 'SN-2' }]);
    expect(out.charCodeAt(0)).toBe(0xfeff);
    expect(out.slice(1)).toBe('Serial;Ghi chú\r\nSN-1;"a;b"\r\nSN-2;\r\n');
  });
});

describe('csvFileName', () => {
  it('theo giờ địa phương', () => {
    expect(csvFileName('server', new Date(2026, 11, 3, 9, 5))).toBe('server-20261203-0905.csv');
  });
});
