import { act, renderHook } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { useChessClocks } from './useChessClocks';
import type { ClockSync } from '@/lib/types';

const START = 'rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1';
const BLACK_TO_MOVE = START.replace(' w ', ' b ');

function sync(clocksMs: [number, number, number, number]): ClockSync {
  return { clocksMs, receivedAt: Date.now() };
}

describe('useChessClocks', () => {
  beforeEach(() => vi.useFakeTimers());
  afterEach(() => vi.useRealTimers());

  it('returns zeros before the first server reading', () => {
    const { result } = renderHook(() => useChessClocks(null, null, false));
    expect(result.current).toEqual([0, 0, 0, 0]);
  });

  it('ticks only the side to move on each board', () => {
    // Board 1: white to move. Board 2: black to move.
    const s = sync([10_000, 10_000, 10_000, 10_000]);
    const { result } = renderHook(() => useChessClocks(s, [START, BLACK_TO_MOVE], false));
    expect(result.current).toEqual([10_000, 10_000, 10_000, 10_000]);

    act(() => vi.advanceTimersByTime(1_000));
    expect(result.current).toEqual([9_000, 10_000, 10_000, 9_000]);
  });

  it('counts real elapsed time when timers are throttled', () => {
    const s = sync([10_000, 10_000, 10_000, 10_000]);
    const { result } = renderHook(() => useChessClocks(s, [START, START], false));
    // A background tab may not run the interval for seconds at a time.
    act(() => {
      vi.setSystemTime(Date.now() + 5_000);
      vi.advanceTimersByTime(100);
    });
    expect(result.current).toEqual([4_900, 10_000, 4_900, 10_000]);
  });

  it('never goes below zero', () => {
    const s = sync([150, 10_000, 10_000, 10_000]);
    const { result } = renderHook(() => useChessClocks(s, [START, START], false));
    act(() => vi.advanceTimersByTime(1_000));
    expect(result.current[0]).toBe(0);
  });

  it('shows the server values once the game is over', () => {
    const s = sync([10_000, 9_000, 8_000, 7_000]);
    const { result } = renderHook(() => useChessClocks(s, [START, START], true));
    act(() => vi.advanceTimersByTime(1_000));
    expect(result.current).toEqual([10_000, 9_000, 8_000, 7_000]);
  });

  it('resyncs to a new server reading', () => {
    let s = sync([10_000, 10_000, 10_000, 10_000]);
    const { result, rerender } = renderHook(() => useChessClocks(s, [START, START], false));
    act(() => vi.advanceTimersByTime(500));
    s = sync([5_000, 6_000, 7_000, 8_000]);
    rerender();
    expect(result.current).toEqual([5_000, 6_000, 7_000, 8_000]);
    act(() => vi.advanceTimersByTime(300));
    expect(result.current).toEqual([4_700, 6_000, 6_700, 8_000]);
  });
});
