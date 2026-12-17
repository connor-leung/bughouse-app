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
    return { fen: chess.fen(), isCheck: false, lastFrom: from, lastTo: to };
  } catch { return null; }
}

export function applyOptimisticDrop(snapshot: BoardSnapshot, pieceRole: string, to: string, color: 'white' | 'black'): BoardSnapshot | null {
  try {
    const chess = new Chess(snapshot.fen);
    const type = PIECE_SYMBOL[pieceRole];
    if (!type) return null;
    if (!chess.put({ type, color: color === 'white' ? 'w' : 'b' }, to as Square)) return null;
    const parts = chess.fen().split(' ');
    parts[1] = parts[1] === 'w' ? 'b' : 'w'; // flip turn
    return { fen: parts.join(' '), isCheck: false, lastFrom: undefined, lastTo: to };
  } catch { return null; }
}
