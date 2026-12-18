import { describe, expect, it } from 'vitest';
import { applyOptimisticDrop, applyOptimisticMove, dropError, getActiveRoleForBoard } from './optimistic';

const START = 'rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1';
const snap = (fen: string) => ({ fen, isCheck: false });

describe('getActiveRoleForBoard', () => {
  it('reads the side to move from the FEN', () => {
    expect(getActiveRoleForBoard(START, 1)).toBe('board1White');
    expect(getActiveRoleForBoard(START.replace(' w ', ' b '), 2)).toBe('board2Black');
  });

  it('falls back to white for a bad FEN', () => {
    expect(getActiveRoleForBoard('not a fen', 2)).toBe('board2White');
  });
});

describe('applyOptimisticMove', () => {
  it('applies a legal move and flips the turn', () => {
    const next = applyOptimisticMove(snap(START), 'e2', 'e4');
    expect(next).not.toBeNull();
    expect(next!.fen.startsWith('rnbqkbnr/pppppppp/8/8/4P3/8/PPPP1PPP/RNBQKBNR b')).toBe(true);
    expect(next!.lastFrom).toBe('e2');
    expect(next!.lastTo).toBe('e4');
  });

  it('returns null for an illegal move', () => {
    expect(applyOptimisticMove(snap(START), 'e2', 'e5')).toBeNull();
  });

  it('promotes using the server role name', () => {
    const fen = '8/P6k/8/8/8/8/8/K7 w - - 0 1';
    const next = applyOptimisticMove(snap(fen), 'a7', 'a8', 'knight');
    expect(next!.fen.startsWith('N7/7k/')).toBe(true);
  });
});

describe('applyOptimisticDrop', () => {
  it('puts the piece on the square and flips the turn', () => {
    const next = applyOptimisticDrop(snap(START), 'knight', 'e4', 'white');
    expect(next).not.toBeNull();
    const [board, turn] = next!.fen.split(' ');
    expect(board.split('/')[4]).toBe('4N3');
    expect(turn).toBe('b');
    expect(next!.lastTo).toBe('e4');
    expect(next!.lastFrom).toBeUndefined();
  });

  it('drops a black piece for black', () => {
    const fen = START.replace(' w ', ' b ');
    const next = applyOptimisticDrop(snap(fen), 'pawn', 'e5', 'black');
    expect(next!.fen.split(' ')[0].split('/')[3]).toBe('4p3');
    expect(next!.fen.split(' ')[1]).toBe('w');
  });

  it('rejects an unknown role', () => {
    expect(applyOptimisticDrop(snap(START), 'dragon', 'e4', 'white')).toBeNull();
  });
});

describe('dropError', () => {
  // White king e1 with a black rook on e8 giving check along the e-file.
  const CHECKED = '4r2k/8/8/8/8/8/8/4K3 w - - 0 1';

  it('allows a drop onto an empty square', () => {
    expect(dropError(START, 'knight', 'e4', 'white')).toBeNull();
  });

  it('rejects a drop onto an occupied square (#42)', () => {
    expect(dropError(START, 'knight', 'e2', 'white')).toMatch(/empty square/);
    expect(applyOptimisticDrop(snap(START), 'knight', 'e2', 'white')).toBeNull();
  });

  it('rejects a pawn on the first or last rank', () => {
    const fen = '7k/8/8/8/8/8/8/K7 w - - 0 1';
    expect(dropError(fen, 'pawn', 'd8', 'white')).toMatch(/first or last rank/);
    expect(dropError(fen, 'pawn', 'd1', 'white')).toMatch(/first or last rank/);
    expect(dropError(fen, 'knight', 'd8', 'white')).toBeNull();
  });

  it('rejects a drop that leaves the king in check', () => {
    expect(dropError(CHECKED, 'knight', 'a4', 'white')).toMatch(/check/);
  });

  it('allows a drop that blocks check', () => {
    expect(dropError(CHECKED, 'knight', 'e4', 'white')).toBeNull();
  });

  it("rejects a drop when it isn't that side's turn", () => {
    expect(dropError(START, 'knight', 'e4', 'black')).toMatch(/not your turn/);
  });
});
