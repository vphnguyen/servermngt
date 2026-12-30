import { describe, expect, it } from 'vitest';
import { isSnoozed, snooze, SNOOZE_MS } from './issueSnooze.js';

const mem = () => {
  const m = new Map();
  return { getItem: (k) => (m.has(k) ? m.get(k) : null), setItem: (k, v) => m.set(k, v) };
};

describe('issueSnooze', () => {
  it('Ignore (2h): ẩn đúng 2 giờ, riêng từng người dùng', () => {
    const s = mem();
    const t0 = 1_000_000;
    expect(isSnoozed('an', t0, s)).toBe(false);
    snooze('an', t0, s);
    expect(isSnoozed('an', t0 + 1, s)).toBe(true);
    expect(isSnoozed('an', t0 + SNOOZE_MS - 1, s)).toBe(true);
    expect(isSnoozed('an', t0 + SNOOZE_MS, s)).toBe(false);
    expect(isSnoozed('binh', t0 + 1, s)).toBe(false);
  });
  it('storage lỗi → coi như chưa ẩn', () => {
    const bad = { getItem: () => { throw new Error('x'); }, setItem: () => { throw new Error('x'); } };
    expect(() => snooze('an', 0, bad)).not.toThrow();
    expect(isSnoozed('an', 1, bad)).toBe(false);
    expect(isSnoozed('an', 1, null)).toBe(false);
  });
});
