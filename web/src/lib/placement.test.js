import { describe, expect, it } from 'vitest';
import { fitStarts, freeRuns, occupancy, unitSpan } from './placement.js';

const rack = {
  uCount: 10,
  items: [
    { type: 'server', id: 1, label: 'SN-A', uStart: 2, uHeight: 2 }, // U2–3
    { type: 'switch', id: 7, label: 'LEAF', uStart: 7, uHeight: 1 }, // U7
  ],
};

describe('placement', () => {
  it('occupancy', () => {
    const used = occupancy(rack);
    expect(used[2]).toBe('SN-A');
    expect(used[3]).toBe('SN-A');
    expect(used[4]).toBeNull();
    expect(occupancy(rack, 1)[2]).toBeNull();
  });

  it('fitStarts: chỉ vị trí đặt vừa', () => {
    expect(fitStarts(rack, 2)).toEqual([4, 5, 8, 9]);
    expect(fitStarts(rack, 3)).toEqual([4, 8]);
    expect(fitStarts(rack, 4)).toEqual([]);
    // Chuyển chính SN-A: chỗ cũ được tính là trống.
    expect(fitStarts(rack, 4, 1)).toEqual([1, 2, 3]);
  });

  it('freeRuns', () => {
    expect(freeRuns(rack)).toEqual([
      { from: 1, to: 1, size: 1 },
      { from: 4, to: 6, size: 3 },
      { from: 8, to: 10, size: 3 },
    ]);
    expect(unitSpan(4, 6)).toBe('U4–U6');
    expect(unitSpan(1, 1)).toBe('U1');
  });
});
