import { describe, expect, it } from 'vitest';
import { LINK_DEFAULTS, colorName, itemColorVars, linkColor, normColor } from './colors.js';
import { linkText, memberKey, wirePaths } from './wires.js';

const link = (o) => ({ switchId: 1, memberNo: 0, switch: 'LEAF-01', kind: 'Data', color: null, ports: ['port0 → et-0/0/0'], ...o });

describe('colors', () => {
  it('chuẩn hóa màu', () => {
    expect(normColor(' #FF0000 ')).toBe('#ff0000');
    expect(normColor('red')).toBe('');
    expect(normColor(null)).toBe('');
  });
  it('màu dây: màu port, không có thì theo loại', () => {
    expect(linkColor(link({ color: '#dc2626' }))).toBe('#dc2626');
    expect(linkColor(link({ kind: 'Mgmt' }))).toBe(LINK_DEFAULTS.Mgmt);
    expect(linkColor(link())).toBe(LINK_DEFAULTS.Data);
  });
  it('tên màu và biến CSS', () => {
    expect(colorName('')).toBe('Mặc định');
    expect(colorName('#dc2626')).toBe('Đỏ');
    expect(colorName('#123456')).toBe('#123456');
    expect(itemColorVars('')).toBe('');
    expect(itemColorVars('#ca8a04')).toMatch(/^--c: #ca8a04; --c-text: #/);
  });
});

describe('wirePaths', () => {
  const server = { x: 0, y: 100, w: 100, h: 40 };

  it('switch ở rack bên phải: ra mép phải server, vào mép trái switch', () => {
    const targets = new Map([[memberKey(1, 0), { x: 300, y: 10, w: 100, h: 10 }]]);
    const { wires, missing } = wirePaths(server, [link()], targets);
    expect(missing).toEqual([]);
    expect(wires).toHaveLength(1);
    expect(wires[0]).toMatchObject({ x1: 100, y1: 120, x2: 300, color: LINK_DEFAULTS.Data });
    expect(wires[0].d.startsWith('M100,120 C')).toBe(true);
  });

  it('switch ở rack bên trái: ra mép trái server', () => {
    const targets = new Map([[memberKey(1, 0), { x: -300, y: 10, w: 100, h: 10 }]]);
    const { wires } = wirePaths(server, [link()], targets);
    expect(wires[0]).toMatchObject({ x1: 0, x2: -200 });
  });

  it('cùng rack: vòng ra mép phải', () => {
    const targets = new Map([[memberKey(1, 0), { x: 0, y: 10, w: 100, h: 10 }]]);
    const { wires } = wirePaths(server, [link()], targets);
    expect(wires[0]).toMatchObject({ x1: 100, x2: 100 });
  });

  it('nhiều nhóm dây dàn đều điểm ra; switch không hiện → missing', () => {
    const targets = new Map([[memberKey(1, 0), { x: 300, y: 10, w: 100, h: 10 }]]);
    const links = [link(), link({ kind: 'Mgmt' }), link({ switchId: 9 })];
    const { wires, missing } = wirePaths(server, links, targets);
    expect(wires.map((w) => w.y1)).toEqual([113.3, 126.7]);
    expect(wires[1].y2).toBeGreaterThan(wires[0].y2);
    expect(missing).toHaveLength(1);
    expect(missing[0].switchId).toBe(9);
  });

  it('mô tả dây', () => {
    expect(linkText(link({ ports: ['port0 → et-0/0/0', 'port1 → et-0/0/1'] }))).toBe(
      'LEAF-01 · Data ×2: port0 → et-0/0/0, port1 → et-0/0/1',
    );
  });
});
