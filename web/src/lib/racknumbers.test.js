import { describe, expect, it } from 'vitest';
import { parseRackNumbers } from './racknumbers.js';

describe('parseRackNumbers', () => {
  it.each([
    ['1,3,5', ['1', '3', '5']],
    ['3-6', ['3', '4', '5', '6']],
    [' 1, 4-6 ; 9 ', ['1', '4', '5', '6', '9']],
    ['3 - 5', ['3', '4', '5']],
    ['3- 4, 7 -8', ['3', '4', '7', '8']],
    ['01-03', ['01', '02', '03']],
    ['1-3,2,3', ['1', '2', '3']],
  ])('%s', (spec, want) => {
    expect(parseRackNumbers(spec)).toEqual({ numbers: want, error: '' });
  });

  it.each(['', ' , ', 'a', '5-3', '1-', '1-2-3', '-2', '1.5', '0-500'])('lỗi: "%s"', (spec) => {
    expect(parseRackNumbers(spec).error).not.toBe('');
  });
});
