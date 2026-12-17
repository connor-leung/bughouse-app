import { describe, expect, it } from 'vitest';
import { formatMs } from './format';

describe('formatMs', () => {
  it.each([
    [0, '0:00'],
    [-500, '0:00'],
    [9_900, '9.9'],
    [9_950, '9.9'],
    [59_000, '59.0'],
    // Above 59s the minute display rounds up, so 59.9s reads 1:00.
    [59_900, '1:00'],
    [60_000, '1:00'],
    [61_000, '1:01'],
    [600_000, '10:00'],
    [180_000, '3:00'],
  ])('formatMs(%i) = %s', (ms, want) => {
    expect(formatMs(ms)).toBe(want);
  });
});
