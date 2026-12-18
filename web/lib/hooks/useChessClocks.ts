'use client';

import { useEffect, useMemo, useState } from 'react';
import { ClockSync, clockIndex } from '@/lib/types';
import { getActiveRoleForBoard } from '@/lib/optimistic';

const TICK_MS = 100;

/**
 * Displays the four clocks between server updates.
 *
 * Each value is the last server reading minus the real time elapsed since it
 * arrived, for the clocks that are running. Using elapsed wall time rather than
 * counting ticks keeps clocks correct when the browser throttles timers (for
 * example in a background tab). The server sends a reading on every move and
 * about once a second, so clients stay in step with it.
 */
export function useChessClocks(
  sync: ClockSync | null,
  fens: readonly [string, string] | null,
  gameOver: boolean
): [number, number, number, number] {
  const fen1 = fens?.[0];
  const fen2 = fens?.[1];

  // Parse the FENs only when they change, not on every tick.
  const running = useMemo(() => {
    const idx: number[] = [];
    if (fen1) idx.push(clockIndex(getActiveRoleForBoard(fen1, 1)));
    if (fen2) idx.push(clockIndex(getActiveRoleForBoard(fen2, 2)));
    return idx;
  }, [fen1, fen2]);

  const [now, setNow] = useState(() => Date.now());

  useEffect(() => {
    if (gameOver || !sync) return;
    // A fresh reading has receivedAt later than `now`, which clamps elapsed to
    // 0 until the next tick, so there is no need to reset `now` here.
    const id = setInterval(() => setNow(Date.now()), TICK_MS);
    return () => clearInterval(id);
  }, [sync, gameOver]);

  if (!sync) return [0, 0, 0, 0];
  if (gameOver) return [...sync.clocksMs];

  const elapsed = Math.max(0, now - sync.receivedAt);
  const out = [...sync.clocksMs] as [number, number, number, number];
  for (const i of running) out[i] = Math.max(0, out[i] - elapsed);
  return out;
}
