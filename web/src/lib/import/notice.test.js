import { describe, expect, it } from 'vitest';
import { importNotice } from './notice.js';

describe('importNotice', () => {
  it('chỉ liệt kê sheet có thay đổi', () => {
    const res = {
      sheets: [
        { sheet: 'Server', created: 2, updated: 1, unchanged: 5, errors: 0 },
        { sheet: 'Rack', created: 0, updated: 0, unchanged: 3, errors: 0 },
        { sheet: 'Đấu nối', created: 4, updated: 0, unchanged: 0, errors: 0 },
      ],
    };
    expect(importNotice(res)).toBe('Đã nhập Excel: Server thêm 2, cập nhật 1; Đấu nối thêm 4');
  });

  it('không có sheet nào', () => {
    expect(importNotice({})).toBe('Đã nhập Excel');
  });
});
