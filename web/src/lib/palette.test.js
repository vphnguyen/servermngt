import { describe, expect, it } from 'vitest';
import { contrast, isDefault, mix, normalizePalette, paletteCSS, paletteVars, textOn } from './palette.js';

describe('palette', () => {
  it('dữ liệu lưu sai → mặc định', () => {
    expect(normalizePalette(null)).toEqual({ accent: '#2563eb', tint: false, radius: '8' });
    expect(normalizePalette({ accent: 'red', tint: 'yes', radius: '99' })).toEqual({ accent: '#2563eb', tint: false, radius: '8' });
    expect(normalizePalette({ accent: '#7C3AED', tint: true, radius: '12' })).toEqual({ accent: '#7c3aed', tint: true, radius: '12' });
  });

  it('bộ mặc định không sinh CSS (giữ đúng app.css)', () => {
    expect(isDefault({})).toBe(true);
    expect(paletteCSS({})).toBe('');
  });

  it('mix và tương phản', () => {
    expect(mix('#000000', '#ffffff', 0.5)).toBe('#808080');
    expect(contrast('#000000', '#ffffff')).toBeCloseTo(21, 0);
    expect(textOn('#2563eb')).toBe('#ffffff');
    expect(textOn('#facc15')).toBe('#0b1020');
  });

  it('chữ trên nút luôn đủ tương phản, cả sáng lẫn tối', () => {
    for (const accent of ['#2563eb', '#facc15', '#22d3ee', '#475569', '#7c3aed']) {
      for (const mode of ['light', 'dark']) {
        const v = paletteVars({ accent }, mode);
        expect(contrast(v['--accent'], v['--accent-text'])).toBeGreaterThanOrEqual(4.5);
      }
    }
  });

  it('nền ngả màu chỉ khi bật, CSS có đủ 3 khối', () => {
    expect(paletteVars({ accent: '#7c3aed' }, 'light')['--bg']).toBeUndefined();
    expect(paletteVars({ accent: '#7c3aed', tint: true }, 'light')['--bg']).toMatch(/^#/);
    const css = paletteCSS({ accent: '#7c3aed', radius: '12' });
    expect(css).toContain(':root {');
    expect(css).toContain("[data-theme='dark']");
    expect(css).toContain('prefers-color-scheme: dark');
    expect(css).toContain('--radius: 12px');
  });
});
