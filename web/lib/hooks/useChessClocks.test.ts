import { act, renderHook } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { useChessClocks } from './useChessClocks';
import type { GameState } from '@/lib/types';

const START = 'rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1';

function state(clocksMs: [number, number, number, number], fen2 = START): GameState {
  return {
    gameId: 'G',
    board1: { fen: START, isCheck: false },
    board2: { fen: fen2, isCheck: false },
    bank: { board1White: {}, board1Black: {}, board2White: {}, board2Black: {} },
    clocksMs,
    players: [],
    scores: [0, 0],
    playerScores: {},
  };
}

describe('useChessClocks', () => {
  beforeEach(() => vi.useFakeTimers());
  afterEach(() => vi.useRealTimers());

  it('ticks only the side to move on each board', () => {
    // Board 1: white to move. Board 2: black to move.
    const gs = state([10_000, 10_000, 10_000, 10_000], START.replace(' w ', ' b '));
    const { result } = renderHook(() => useChessClocks(gs, false));
    expect(result.current).toEqual([10_000, 10_000, 10_000, 10_000]);

    act(() => vi.advanceTimersByTime(1_000));
    expect(result.current).toEqual([9_000, 10_000, 10_000, 9_000]);
  });

  it('never goes below zero', () => {
    const gs = state([150, 10_000, 10_000, 10_000]);
    const { result } = renderHook(() => useChessClocks(gs, false));
    act(() => vi.advanceTimersByTime(1_000));
    expect(result.current[0]).toBe(0);
  });

  it('stops when the game is over', () => {
    const gs = state([10_000, 10_000, 10_000, 10_000]);
    const { result } = renderHook(() => useChessClocks(gs, true));
    act(() => vi.advanceTimersByTime(1_000));
    expect(result.current).toEqual([10_000, 10_000, 10_000, 10_000]);
  });

  it('resyncs to server values on update', () => {
    let gs = state([10_000, 10_000, 10_000, 10_000]);
    const { result, rerender } = renderHook(() => useChessClocks(gs, false));
    act(() => vi.advanceTimersByTime(500));
    gs = state([5_000, 6_000, 7_000, 8_000]);
    rerender();
    expect(result.current).toEqual([5_000, 6_000, 7_000, 8_000]);
  });
});
