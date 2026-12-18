import { create } from 'zustand';
import { BoardRole, ChatMessage, ClockSync, GameResult, GameState } from '@/lib/types';

interface GameStore {
  gameState: GameState | null;
  gameResult: GameResult | null;
  myRole: BoardRole | null;
  chatMessages: ChatMessage[];
  error: string | null;
  isConnected: boolean;
  rematchVotes: string[];
  pendingRematch: { gameId: string; role: BoardRole } | null;
  /** Latest server clock reading, from a full state update or a clock sync. */
  clockSync: ClockSync | null;
  /** Bumped each time the server (or local validation) rejects an action. */
  rejectSeq: number;

  setGameState: (s: GameState) => void;
  setGameResult: (r: GameResult) => void;
  setMyRole: (r: BoardRole) => void;
  appendChat: (m: ChatMessage) => void;
  setError: (e: string | null) => void;
  setConnected: (v: boolean) => void;
  setRematchVotes: (votes: string[]) => void;
  setPendingRematch: (g: { gameId: string; role: BoardRole } | null) => void;
  setClocks: (clocksMs: [number, number, number, number]) => void;
  reject: (message: string) => void;
  resetGame: () => void;
}

export const useGameStore = create<GameStore>((set) => ({
  gameState: null,
  gameResult: null,
  myRole: null,
  chatMessages: [],
  error: null,
  isConnected: false,
  rematchVotes: [],
  pendingRematch: null,
  clockSync: null,
  rejectSeq: 0,

  setGameState: (gameState) =>
    set({ gameState, clockSync: { clocksMs: gameState.clocksMs, receivedAt: Date.now() } }),
  setGameResult: (gameResult) => set({ gameResult }),
  setMyRole: (myRole) => set({ myRole }),
  appendChat: (m) => set((s) => ({ chatMessages: [...s.chatMessages, m] })),
  setError: (error) => set({ error }),
  setConnected: (isConnected) => set({ isConnected }),
  setRematchVotes: (rematchVotes) => set({ rematchVotes }),
  setPendingRematch: (pendingRematch) => set({ pendingRematch }),
  setClocks: (clocksMs) => set({ clockSync: { clocksMs, receivedAt: Date.now() } }),
  reject: (error) => set((s) => ({ error, rejectSeq: s.rejectSeq + 1 })),
  resetGame: () =>
    set({
      gameState: null,
      gameResult: null,
      myRole: null,
      chatMessages: [],
      error: null,
      isConnected: false,
      rematchVotes: [],
      pendingRematch: null,
      clockSync: null,
    }),
}));
