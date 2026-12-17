import { beforeEach, describe, expect, it } from 'vitest';
import { useGameStore } from './gameStore';
import { useLobbyStore } from './lobbyStore';
import type { Lobby } from '@/lib/types';

const lobby = (id: string, name = id): Lobby => ({
  id,
  name,
  hostUserId: 'h',
  slots: [null, null, null, null],
  timeControl: { minutes: 3, incrementSeconds: 0 },
  randomTeams: false,
  status: 'waiting',
  readyPlayerIds: [],
});

describe('lobbyStore.upsertLobby', () => {
  beforeEach(() => useLobbyStore.setState({ lobbies: [], currentLobby: null }));

  it('appends a new lobby', () => {
    useLobbyStore.getState().upsertLobby(lobby('A'));
    useLobbyStore.getState().upsertLobby(lobby('B'));
    expect(useLobbyStore.getState().lobbies.map((l) => l.id)).toEqual(['A', 'B']);
  });

  it('replaces an existing lobby in place', () => {
    useLobbyStore.getState().setLobbies([lobby('A'), lobby('B')]);
    useLobbyStore.getState().upsertLobby(lobby('A', 'renamed'));
    const { lobbies } = useLobbyStore.getState();
    expect(lobbies.map((l) => l.name)).toEqual(['renamed', 'B']);
  });

  it('updates currentLobby only when it is the same lobby', () => {
    useLobbyStore.getState().setCurrentLobby(lobby('A'));
    useLobbyStore.getState().upsertLobby(lobby('B', 'other'));
    expect(useLobbyStore.getState().currentLobby?.name).toBe('A');
    useLobbyStore.getState().upsertLobby(lobby('A', 'fresh'));
    expect(useLobbyStore.getState().currentLobby?.name).toBe('fresh');
  });
});

describe('gameStore.resetGame', () => {
  it('clears all per-game state', () => {
    const s = useGameStore.getState();
    s.setMyRole('board1White');
    s.appendChat({ senderId: 'x', senderName: 'X', text: 'hi' });
    s.setError('boom');
    s.setConnected(true);
    s.setRematchVotes(['x']);
    s.setPendingRematch({ gameId: 'G', role: 'board1Black' });
    s.setGameResult({ winningTeam: 1, reason: 'resignation', scores: [1, 0] });

    useGameStore.getState().resetGame();
    const after = useGameStore.getState();
    expect(after.gameState).toBeNull();
    expect(after.gameResult).toBeNull();
    expect(after.myRole).toBeNull();
    expect(after.chatMessages).toEqual([]);
    expect(after.error).toBeNull();
    expect(after.isConnected).toBe(false);
    expect(after.rematchVotes).toEqual([]);
    expect(after.pendingRematch).toBeNull();
  });
});
