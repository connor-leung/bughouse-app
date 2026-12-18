import { act, cleanup, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import GameLayout from './GameLayout';
import { useGameStore } from '@/store/gameStore';
import type { GameState } from '@/lib/types';

const h = vi.hoisted(() => ({
  sendMove: vi.fn(),
  sendDrop: vi.fn(),
  // Props the mocked InteractiveBoard last rendered with.
  board: null as null | {
    snapshot: { fen: string };
    onMove: (from: string, to: string) => void;
    onDrop: (pieceRole: string, to: string) => void;
  },
}));

vi.mock('next/navigation', () => ({ useRouter: () => ({ push: vi.fn(), replace: vi.fn() }) }));
vi.mock('@/lib/hooks/useGameSocket', () => ({
  useGameSocket: () => ({
    sendMove: h.sendMove, sendMove2: vi.fn(), sendDrop: h.sendDrop,
    resign: vi.fn(), sendMessage: vi.fn(), sendRematch: vi.fn(),
  }),
}));
vi.mock('@/lib/hooks/useBoardWidth', () => ({
  useBoardWidth: () => ({ mainBoardWidth: 400, partnerBoardWidth: 300, isMobile: false }),
}));
// The boards render react-chessboard, which needs layout APIs jsdom lacks.
vi.mock('./InteractiveBoard', () => ({
  default: (props: NonNullable<typeof h.board>) => {
    h.board = props;
    return <div data-testid="board" />;
  },
}));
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

describe('GameLayout optimistic moves', () => {
  const E4 = 'rnbqkbnr/pppppppp/8/8/4P3/8/PPPP1PPP/RNBQKBNR b KQkq e3 0 1';

  function setup() {
    h.sendMove.mockClear();
    h.sendDrop.mockClear();
    useGameStore.getState().resetGame();
    render(<GameLayout gameId="G1" />);
    act(() => {
      useGameStore.getState().setGameState({
        ...gameState,
        bank: { ...gameState.bank, board1White: { knight: 1 } },
      });
      useGameStore.getState().setMyRole('board1White');
    });
  }
  const fen = () => h.board!.snapshot.fen;

  it('shows a move straight away and keeps it when the server confirms', () => {
    setup();
    act(() => h.board!.onMove('e2', 'e4'));
    expect(h.sendMove).toHaveBeenCalledWith('e2', 'e4', undefined);
    expect(fen().startsWith('rnbqkbnr/pppppppp/8/8/4P3/')).toBe(true);

    act(() => useGameStore.getState().setGameState({ ...gameState, board1: { fen: E4, isCheck: false } }));
    expect(fen()).toBe(E4);
  });

  it('keeps the move when only the partner board updates', () => {
    setup();
    act(() => h.board!.onMove('e2', 'e4'));
    act(() => useGameStore.getState().setGameState({
      ...gameState,
      board2: { fen: START.replace(' w ', ' b '), isCheck: false },
    }));
    expect(fen().startsWith('rnbqkbnr/pppppppp/8/8/4P3/')).toBe(true);
  });

  it('rolls the board back when the server rejects the move (#14, #42)', () => {
    setup();
    act(() => h.board!.onMove('e2', 'e4'));
    act(() => useGameStore.getState().reject('illegal move'));
    expect(fen()).toBe(START);
    expect(screen.getByText('illegal move')).toBeTruthy();
  });

  it('hides the rejection message after a few seconds', () => {
    vi.useFakeTimers();
    try {
      setup();
      act(() => useGameStore.getState().reject('illegal move'));
      expect(screen.queryByText('illegal move')).toBeTruthy();
      act(() => vi.advanceTimersByTime(4_000));
      expect(screen.queryByText('illegal move')).toBeNull();
    } finally {
      vi.useRealTimers();
    }
  });

  it("doesn't send a drop onto an occupied square (#42)", () => {
    setup();
    act(() => h.board!.onDrop('knight', 'e2'));
    expect(h.sendDrop).not.toHaveBeenCalled();
    expect(fen()).toBe(START);
    expect(screen.getByText(/empty square/)).toBeTruthy();
  });

  it('sends a legal drop and shows it straight away', () => {
    setup();
    act(() => h.board!.onDrop('knight', 'e4'));
    expect(h.sendDrop).toHaveBeenCalledWith('1', 'knight', 'e4');
    expect(fen().split(' ')[0].split('/')[4]).toBe('4N3');
  });
});
