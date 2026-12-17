import { v4 as uuidv4 } from 'uuid';
import { sha256Hex } from './sha256';

// The random UUID kept here is the player's private token: it is sent only to
// the game server (as ?token=) and never shown to other players. Older builds
// used the same value as a public userId, so existing players keep their
// identity.
const TOKEN_KEY = 'bughouse_userId';
const DISPLAY_NAME_KEY = 'bughouse_displayName';

/** The private token. Send it only to the game server. */
export function getToken(): string {
  if (typeof window === 'undefined') return '';
  let token = localStorage.getItem(TOKEN_KEY);
  if (!token) {
    token = uuidv4();
    localStorage.setItem(TOKEN_KEY, token);
  }
  return token;
}

/**
 * Public id for a token: the first 16 hex chars of sha256("bughouse-id:" + token).
 * Must match server/internal/identity.PublicID.
 */
export function publicIdFor(token: string): string {
  return sha256Hex('bughouse-id:' + token).slice(0, 16);
}

let cached: { token: string; id: string } | null = null;

/**
 * This player's public id, as the server reports it in lobby slots, game
 * players and scores. Safe to compare against server data and to display.
 */
export function getUserId(): string {
  const token = getToken();
  if (!token) return '';
  if (cached?.token !== token) cached = { token, id: publicIdFor(token) };
  return cached.id;
}

export function getDisplayName(): string {
  if (typeof window === 'undefined') return '';
  return localStorage.getItem(DISPLAY_NAME_KEY) ?? '';
}

export function setDisplayName(name: string): void {
  localStorage.setItem(DISPLAY_NAME_KEY, name);
}

export function hasDisplayName(): boolean {
  if (typeof window === 'undefined') return false;
  const name = localStorage.getItem(DISPLAY_NAME_KEY);
  return !!name && name.trim().length > 0;
}
