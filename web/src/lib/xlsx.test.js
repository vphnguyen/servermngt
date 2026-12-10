import { describe, expect, it } from 'vitest';
import { buildTable } from './xlsx.js';

describe('buildTable', () => {
  it('chỉ cột đang hiện, dòng nhóm, ô rỗng thành chuỗi rỗng', () => {
    const cols = [{ id: 'serial', label: 'Serial' }, { id: 'stt', label: 'STT', num: true }];
    const t = buildTable('Server', cols, [{ key: 'Rack A', items: [{ serial: 'SN1', stt: 1 }, { serial: null, stt: 2 }] }], (r, i) => r[cols[i].id]);
    expect(t).toEqual({
      sheet: 'Server',
      columns: [{ label: 'Serial', num: false }, { label: 'STT', num: true }],
      rows: [{ section: 'Rack A' }, { cells: ['SN1', '1'] }, { cells: ['', '2'] }],
    });
  });
  it('không có dòng nhóm khi key null', () => {
    const t = buildTable('S', [{ label: 'A' }], [{ key: null, items: [{ a: 'x' }] }], (r) => r.a);
    expect(t.rows).toEqual([{ cells: ['x'] }]);
  });
});
