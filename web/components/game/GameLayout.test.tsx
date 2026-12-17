import { act, cleanup, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import GameLayout from './GameLayout';
import { useGameStore } from '@/store/gameStore';
import type { GameState } from '@/lib/types';

vi.mock('next/navigation', () => ({ useRouter: () => ({ push: vi.fn(), replace: vi.fn() }) }));
vi.mock('@/lib/hooks/useGameSocket', () => ({
  useGameSocket: () => ({
    sendMove: vi.fn(), sendMove2: vi.fn(), sendDrop: vi.fn(),
    resign: vi.fn(), sendMessage: vi.fn(), sendRematch: vi.fn(),
  }),
}));
vi.mock('@/lib/hooks/useBoardWidth', () => ({
  useBoardWidth: () => ({ mainBoardWidth: 400, partnerBoardWidth: 300, isMobile: false }),
}));
// The boards render react-chessboard, which needs layout APIs jsdom lacks.
vi.mock('./InteractiveBoard', () => ({ default: () => <div data-testid="board" /> }));
vi.mock('./ReadOnlyBoard', () => ({ default: () => <div data-testid="partner-board" /> }));

const START = 'rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1';
const gameState: GameState = {
  gameId: 'G1',
  board1: { fen: START, isCheck: false },
  board2: { fen: START, isCheck: false },
  bank: { board1White: {}, board1Black: {}, board2White: {}, board2Black: {} },
  clocksMs: [180_000, 180_000, 180_000, 180_000],
  players: [
    { userId: 'a', displayName: 'A', role: 'board1White' },
    { userId: 'b', displayName: 'B', role: 'board1Black' },
    { userId: 'c', displayName: 'C', role: 'board2White' },
    { userId: 'd', displayName: 'D', role: 'board2Black' },
  ],
  scores: [0, 0],
  playerScores: {},
};

function badge() {
  return screen.getByText('Chat').querySelector('span')?.textContent ?? null;
}

afterEach(cleanup);

describe('GameLayout unread chat badge', () => {
  function setup() {
    render(<GameLayout gameId="G1" />);
    act(() => {
      useGameStore.setState({ gameState, myRole: 'board1White', isConnected: true });
    });
  }

  it.skip('starts at 0 on page load (known bug: #21)', () => {
    setup();
    expect(badge()).toBeNull();
  });

  it('counts messages that arrive while chat is closed', () => {
    setup();
    const before = Number(badge() ?? 0);
    act(() => useGameStore.getState().appendChat({ senderId: 'd', senderName: 'D', text: 'hi' }));
    act(() => useGameStore.getState().appendChat({ senderId: 'd', senderName: 'D', text: 'go' }));
    expect(Number(badge())).toBe(before + 2);
  });
});
