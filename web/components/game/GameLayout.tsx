'use client';

import { useState, useEffect, useRef } from 'react';
import { Chess, Square } from 'chess.js';
import { useRouter } from 'next/navigation';
import { getUserId } from '@/lib/identity';
import { useGameSocket } from '@/lib/hooks/useGameSocket';
import { useChessClocks } from '@/lib/hooks/useChessClocks';
import { useBoardWidth } from '@/lib/hooks/useBoardWidth';
import { useGameStore } from '@/store/gameStore';
import { BoardRole, BoardSnapshot, PieceBank, PremoveAction, clockIndex, opponentRole, partnerRole, roleBoard, roleColor } from '@/lib/types';
import InteractiveBoard from './InteractiveBoard';
import ReadOnlyBoard from './ReadOnlyBoard';
import ChessClock from './ChessClock';
import PieceBankBar from './PieceBankBar';
import TeamChat from './TeamChat';
import GameResultBanner from './GameResultBanner';
import Scoreboard from './Scoreboard';
import { getActiveRoleForBoard, applyOptimisticMove, applyOptimisticDrop, dropError } from '@/lib/optimistic';

interface Props {
  gameId: string;
}

export default function GameLayout({ gameId }: Props) {
  const router = useRouter();
  const userId = getUserId();
  const { sendMove, sendMove2, sendDrop, resign, sendMessage, sendRematch } = useGameSocket(gameId, userId);

  const gameState = useGameStore((s) => s.gameState);
  const gameResult = useGameStore((s) => s.gameResult);
  const myRole = useGameStore((s) => s.myRole);
  const chatMessages = useGameStore((s) => s.chatMessages);
  const isConnected = useGameStore((s) => s.isConnected);
  const error = useGameStore((s) => s.error);
  const rematchVotes = useGameStore((s) => s.rematchVotes);
  const pendingRematch = useGameStore((s) => s.pendingRematch);
  const clockSync = useGameStore((s) => s.clockSync);
  const rejectSeq = useGameStore((s) => s.rejectSeq);
  const reject = useGameStore((s) => s.reject);
  const setError = useGameStore((s) => s.setError);

  const [showChat, setShowChat] = useState(false);
  const [selectedDropPiece, setSelectedDropPiece] = useState<string | null>(null);
  const [unread, setUnread] = useState(0);
  // A move or drop shown before the server confirms it. It applies only while
  // the server position it was built on is still current and nothing has been
  // rejected since: a new position on our board or a rejection discards it.
  const [optimistic, setOptimistic] = useState<{ snap: BoardSnapshot; baseFen: string; seq: number } | null>(null);
  const [pendingPremove, setPendingPremove] = useState<PremoveAction | null>(null);
  const prevIsMyTurnRef = useRef(false);

  const { mainBoardWidth, partnerBoardWidth, isMobile } = useBoardWidth();
  const clocks = useChessClocks(
    clockSync,
    gameState ? [gameState.board1.fen, gameState.board2.fen] : null,
    !!gameResult
  );

  // Navigate to rematch game when all players vote
  useEffect(() => {
    if (pendingRematch && pendingRematch.gameId !== gameId) {
      router.push(`/game/${pendingRematch.gameId}`);
    }
  }, [pendingRematch, gameId]); // eslint-disable-line react-hooks/exhaustive-deps

  // Redirect home if the game no longer exists or can't be reached (and we never got game state)
  useEffect(() => {
    const isDeadEnd = error === 'game not found' || (!gameState && error === 'Connection error');
    if (isDeadEnd) {
      const t = setTimeout(() => router.push('/home'), 2000);
      return () => clearTimeout(t);
    }
  }, [error, gameState]); // eslint-disable-line react-hooks/exhaustive-deps

  // Updates that only touch the partner board keep it, so an in-flight move
  // doesn't flicker back.
  const myServerFen = gameState && myRole
    ? (roleBoard(myRole) === 1 ? gameState.board1.fen : gameState.board2.fen)
    : null;
  const optimisticSnapshot =
    optimistic && optimistic.baseFen === myServerFen && optimistic.seq === rejectSeq ? optimistic.snap : null;
  function showOptimistic(base: BoardSnapshot, snap: BoardSnapshot | null) {
    setOptimistic(snap ? { snap, baseFen: base.fen, seq: rejectSeq } : null);
  }

  // Hide a rejection message after a few seconds.
  useEffect(() => {
    if (rejectSeq === 0) return;
    const shown = useGameStore.getState().error;
    const t = setTimeout(() => {
      if (useGameStore.getState().error === shown) setError(null);
    }, 4000);
    return () => clearTimeout(t);
  }, [rejectSeq]); // eslint-disable-line react-hooks/exhaustive-deps

  // Fire queued premove when it becomes our turn
  useEffect(() => {
    if (!gameState || !myRole) return;

    const isBoard1_ = myRole === 'board1White' || myRole === 'board1Black';
    const myBoard_: 1 | 2 = isBoard1_ ? 1 : 2;
    const mySnapshot = myBoard_ === 1 ? gameState.board1 : gameState.board2;
    const isNowMyTurn = getActiveRoleForBoard(mySnapshot.fen, myBoard_) === myRole;

    const wasMyTurn = prevIsMyTurnRef.current;
    prevIsMyTurnRef.current = isNowMyTurn;

    if (!pendingPremove) return;
    if (!isNowMyTurn) return;

    const action = pendingPremove;

    // Regular move premoves only fire on turn transition
    if (action.kind === 'move' && wasMyTurn) return;

    if (action.kind === 'drop') {
      const myColor_ = (myRole === 'board1White' || myRole === 'board2White') ? 'white' : 'black';
      const bank = (gameState.bank as Record<BoardRole, PieceBank>)[myRole];
      const bankCount = bank[action.pieceRole as keyof PieceBank] ?? 0;
      // Piece not available yet — keep premove pending until partner sends it
      if (bankCount === 0) return;
      setPendingPremove(null);
      // Silently cancel a queued drop that is no longer legal.
      if (!dropError(mySnapshot.fen, action.pieceRole, action.to, myColor_)) {
        sendDrop(myBoard_ === 1 ? '1' : '2', action.pieceRole, action.to);
        showOptimistic(mySnapshot, applyOptimisticDrop(mySnapshot, action.pieceRole, action.to, myColor_));
      }
    } else if (action.kind === 'move') {
      setPendingPremove(null);
      try {
        const chess = new Chess(mySnapshot.fen);
        const legal = chess.moves({ square: action.from as Square, verbose: true });
        if (legal.some((m) => m.to === action.to)) {
          if (myBoard_ === 1) sendMove(action.from, action.to, action.promotion);
          else sendMove2(action.from, action.to, action.promotion);
          showOptimistic(mySnapshot, applyOptimisticMove(mySnapshot, action.from, action.to, action.promotion));
        }
      } catch { /* silent cancel */ }
    }
  }, [gameState, myRole]); // eslint-disable-line react-hooks/exhaustive-deps

  // Cancel premove when game ends
  useEffect(() => {
    if (gameResult) setPendingPremove(null);
  }, [gameResult]);

  // Track unread chat
  useEffect(() => {
    if (!showChat) setUnread((n) => n + 1);
  }, [chatMessages.length]); // eslint-disable-line react-hooks/exhaustive-deps

  useEffect(() => {
    if (showChat) setUnread(0);
  }, [showChat]);

  if (!gameState || !myRole) {
    const isDeadEnd = error === 'game not found' || (!gameState && error === 'Connection error');
    return (
      <div className="min-h-screen flex items-center justify-center text-muted bg-base">
        <div className="text-center">
          <p className="text-lg">{isDeadEnd ? 'Game not found' : isConnected ? 'Waiting for game state...' : 'Connecting...'}</p>
          {isDeadEnd
            ? <p className="text-muted text-sm mt-2">Redirecting to home...</p>
            : error && <p className="text-red-400 text-sm mt-2">{error}</p>}
        </div>
      </div>
    );
  }

  const myBoard = roleBoard(myRole);
  const myColor = roleColor(myRole);
  const orientation = myColor;

  const myBoardSnapshot = myBoard === 1 ? gameState.board1 : gameState.board2;
  const partnerBoardSnapshot = myBoard === 1 ? gameState.board2 : gameState.board1;

  const myBoardActiveRole = getActiveRoleForBoard(myBoardSnapshot.fen, myBoard);
  const isMyTurn = myBoardActiveRole === myRole;

  const partnerBoardNum: 1 | 2 = myBoard === 1 ? 2 : 1;
  const partnerRole_ = partnerRole(myRole);
  const partnerColor = roleColor(partnerRole_);

  // Clocks: index by role
  const myClock = clocks[clockIndex(myRole)];
  const opponentClock = clocks[clockIndex(opponentRole(myRole))];
  const partnerClock = clocks[clockIndex(partnerRole_)];

  // Banks
  const myBank = gameState.bank[myRole];
  const partnerBank = gameState.bank[partnerRole_];
  const opponentRole_ = opponentRole(myRole);
  const opponentBank = gameState.bank[opponentRole_];
  const opponentPartnerRole_ = partnerRole(opponentRole_);
  const opponentPartnerBank = gameState.bank[opponentPartnerRole_];

  function handleMove(from: string, to: string, promotion?: string) {
    if (myBoard === 1) sendMove(from, to, promotion);
    else sendMove2(from, to, promotion);
    setSelectedDropPiece(null);
    showOptimistic(myBoardSnapshot, applyOptimisticMove(myBoardSnapshot, from, to, promotion));
  }

  function handleDrop(pieceRole: string, to: string) {
    const problem = dropError(myBoardSnapshot.fen, pieceRole, to, myColor);
    if (problem) {
      setSelectedDropPiece(null);
      reject(problem);
      return;
    }
    sendDrop(myBoard === 1 ? '1' : '2', pieceRole, to);
    setSelectedDropPiece(null);
    showOptimistic(myBoardSnapshot, applyOptimisticDrop(myBoardSnapshot, pieceRole, to, myColor));
  }

  function handleResign() {
    if (confirm('Are you sure you want to resign?')) resign();
  }

  // My board opponent name
  const opponent = gameState.players.find((p) => p.role === opponentRole(myRole));
  const me = gameState.players.find((p) => p.role === myRole);
  const partner = gameState.players.find((p) => p.role === partnerRole_);
  const oppPartner = gameState.players.find((p) => p.role === opponentPartnerRole_);
  const opponentPartnerClock = clocks[clockIndex(opponentPartnerRole_)];

  return (
    <div className="min-h-screen bg-base flex flex-col">
      {/* Header */}
      <div className="flex items-center justify-between px-4 py-2 bg-base/95 backdrop-blur-xl border-b border-white/7">
        <span className="text-xs text-muted font-mono">{gameId.slice(0, 8)}</span>
        <div className="flex items-center gap-2">
          <span className={`text-xs px-2 py-0.5 rounded-full border ${isConnected ? 'bg-success/12 text-success border-success/25' : 'bg-elevated text-muted border-white/7'}`}>
            {isConnected ? 'Live' : '...'}
          </span>
          <button
            onClick={() => setShowChat((v) => !v)}
            className="relative bg-elevated hover:bg-hover border border-white/7 rounded-lg px-3 py-1.5 text-sm font-medium transition-colors text-secondary hover:text-primary"
          >
            Chat
            {unread > 0 && !showChat && (
              <span className="absolute -top-1 -right-1 bg-accent text-white text-xs w-4 h-4 rounded-full flex items-center justify-center">
                {unread > 9 ? '9+' : unread}
              </span>
            )}
          </button>
          {!gameResult && (
            <button
              onClick={handleResign}
              className="bg-danger/12 hover:bg-danger/20 border border-danger/25 rounded-lg px-3 py-1.5 text-sm text-danger font-medium transition-colors"
            >
              Resign
            </button>
          )}
        </div>
      </div>

      {/* Game result banner */}
      {gameResult && (
        <GameResultBanner
          result={gameResult}
          myRole={myRole}
          players={gameState?.players ?? []}
          rematchVotes={rematchVotes}
          onRematch={sendRematch}
        />
      )}

      {error && (
        <div className="bg-danger/8 border-b border-danger/20 px-4 py-2 text-danger text-sm text-center">
          {error}
        </div>
      )}

      {/* Main content */}
      <div className="flex flex-1 overflow-auto">
        <div className={`flex-1 flex flex-col md:flex-row md:items-start md:justify-center gap-4 md:gap-8 p-4 ${showChat && !isMobile ? 'mr-80' : ''}`}>

          {/* Left column: my board */}
          <div className="flex flex-col gap-2">
            <div className="flex items-center gap-2">
              <ChessClock ms={opponentClock} isActive={!isMyTurn && !gameResult} label={opponent?.displayName ?? 'Opponent'} />
              <PieceBankBar bank={opponentBank} color={roleColor(opponentRole_)} selectedPiece={null} onSelectPiece={() => {}} disabled />
            </div>
            <InteractiveBoard
              snapshot={optimisticSnapshot ?? myBoardSnapshot}
              orientation={orientation}
              myColor={myColor}
              isMyTurn={isMyTurn && !gameResult}
              selectedDropPiece={selectedDropPiece}
              onMove={handleMove}
              onDrop={handleDrop}
              onClearDrop={() => setSelectedDropPiece(null)}
              boardWidth={mainBoardWidth}
              pendingPremove={pendingPremove}
              onQueuePremove={(action) => { setPendingPremove(action); setSelectedDropPiece(null); }}
              onCancelPremove={() => setPendingPremove(null)}
            />
            {pendingPremove && (
              <button
                onClick={() => setPendingPremove(null)}
                className="text-xs text-orange bg-orange/12 hover:bg-orange/20 border border-orange/25 rounded-lg px-3 py-1.5 self-start transition-colors"
              >
                Premove queued — tap to cancel
              </button>
            )}
            <div className="flex items-center gap-2">
              <ChessClock ms={myClock} isActive={isMyTurn && !gameResult} label={me?.displayName ?? 'You'} />
              <PieceBankBar bank={myBank} color={myColor} selectedPiece={selectedDropPiece} onSelectPiece={setSelectedDropPiece} disabled={!!gameResult} />
            </div>
          </div>

          {/* Right column: partner board */}
          <div className="flex flex-col gap-2 border-t border-white/7 pt-4 md:border-0 md:pt-0">
            <div className="flex items-center gap-2">
              <ChessClock
                ms={opponentPartnerClock}
                isActive={getActiveRoleForBoard(partnerBoardSnapshot.fen, partnerBoardNum) !== partnerRole_ && !gameResult}
                label={oppPartner?.displayName ?? 'Opp. Partner'}
              />
              <PieceBankBar bank={opponentPartnerBank} color={roleColor(opponentPartnerRole_)} selectedPiece={null} onSelectPiece={() => {}} disabled />
            </div>
            <ReadOnlyBoard snapshot={partnerBoardSnapshot} orientation={partnerColor} boardWidth={partnerBoardWidth} />
            <div className="flex items-center gap-2">
              <ChessClock
                ms={partnerClock}
                isActive={getActiveRoleForBoard(partnerBoardSnapshot.fen, partnerBoardNum) === partnerRole_ && !gameResult}
                label={partner?.displayName ?? 'Partner'}
              />
              <PieceBankBar bank={partnerBank} color={partnerColor} selectedPiece={null} onSelectPiece={() => {}} disabled />
            </div>
            <Scoreboard players={gameState.players} scores={gameState.scores} playerScores={gameState.playerScores ?? {}} myUserId={userId} />
          </div>

        </div>
      </div>

      {/* Chat panel */}
      {showChat && (
        <TeamChat
          messages={chatMessages}
          myUserId={userId}
          onSend={sendMessage}
          onClose={() => setShowChat(false)}
          isMobile={isMobile}
        />
      )}

    </div>
  );
}
