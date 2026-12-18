import { Chess, Square, PieceSymbol } from 'chess.js';
import { BoardRole, BoardSnapshot } from '@/lib/types';

export function getActiveRoleForBoard(fen: string, boardNum: 1 | 2): BoardRole {
  let turn: 'w' | 'b' = 'w';
  try { turn = new Chess(fen).turn(); } catch { /* ignore */ }
  if (boardNum === 1) return turn === 'w' ? 'board1White' : 'board1Black';
  return turn === 'w' ? 'board2White' : 'board2Black';
}

const PIECE_SYMBOL: Record<string, PieceSymbol> = {
  queen: 'q', rook: 'r', bishop: 'b', knight: 'n', pawn: 'p',
};

export function applyOptimisticMove(snapshot: BoardSnapshot, from: string, to: string, promotion?: string): BoardSnapshot | null {
  try {
    const chess = new Chess(snapshot.fen);
    const promoSymbol = promotion ? (PIECE_SYMBOL[promotion] ?? promotion as PieceSymbol) : undefined;
    const result = chess.move({ from: from as Square, to: to as Square, promotion: promoSymbol });
    if (!result) return null;
    return { fen: chess.fen(), isCheck: chess.inCheck(), lastFrom: from, lastTo: to };
  } catch { return null; }
}

/**
 * Checks a drop the way the server does: the square must be empty, a pawn may
 * not go on the first or last rank, and the drop must not leave the dropping
 * side's king in check. Returns a reason when the drop is illegal, else null.
 */
export function dropError(fen: string, pieceRole: string, to: string, color: 'white' | 'black'): string | null {
  const type = PIECE_SYMBOL[pieceRole];
  if (!type) return 'Unknown piece.';
  let chess: Chess;
  try { chess = new Chess(fen); } catch { return 'Invalid position.'; }
  const side = color === 'white' ? 'w' : 'b';
  if (chess.turn() !== side) return "It's not your turn.";
  if (chess.get(to as Square)) return 'You can only drop onto an empty square.';
  if (type === 'p' && (to[1] === '1' || to[1] === '8')) return "Pawns can't be dropped on the first or last rank.";
  try {
    if (!chess.put({ type, color: side }, to as Square)) return "You can't drop there.";
  } catch { return "You can't drop there."; }
  // put() leaves the turn unchanged, so inCheck() asks about the dropper's king.
  if (chess.inCheck()) return 'That drop leaves your king in check.';
  return null;
}

export function applyOptimisticDrop(snapshot: BoardSnapshot, pieceRole: string, to: string, color: 'white' | 'black'): BoardSnapshot | null {
  if (dropError(snapshot.fen, pieceRole, to, color)) return null;
  try {
    const chess = new Chess(snapshot.fen);
    chess.put({ type: PIECE_SYMBOL[pieceRole], color: color === 'white' ? 'w' : 'b' }, to as Square);
    const parts = chess.fen().split(' ');
    parts[1] = parts[1] === 'w' ? 'b' : 'w'; // flip turn
    parts[3] = '-'; // a drop clears any en passant square
    const fen = parts.join(' ');
    let isCheck = false;
    try { isCheck = new Chess(fen).inCheck(); } catch { /* ignore */ }
    return { fen, isCheck, lastFrom: undefined, lastTo: to };
  } catch { return null; }
}
