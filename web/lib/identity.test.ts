import { beforeEach, describe, expect, it } from 'vitest';
import { createHash } from 'node:crypto';
import { getToken, getUserId, publicIdFor } from './identity';
import { sha256Hex } from './sha256';

describe('sha256Hex', () => {
  it.each(['', 'abc', 'héllo ♞', 'x'.repeat(55), 'x'.repeat(56), 'x'.repeat(64), 'y'.repeat(1000)])(
    'matches node crypto for %#',
    (s) => {
      expect(sha256Hex(s)).toBe(createHash('sha256').update(s, 'utf8').digest('hex'));
    },
  );
});

describe('identity', () => {
  beforeEach(() => localStorage.clear());

  // Same vectors as server/internal/identity/identity_test.go.
  it.each([
    ['3f2b8c1e-7d4a-4e9b-a6c2-1b5d9e8f0a7c', 'c6bd3610764eaddb'],
    ['a', '8adb5941da0446e8'],
    ['héllo ♞', 'd7b19fda6fd94d05'],
  ])('publicIdFor(%s) matches the server', (token, id) => {
    expect(publicIdFor(token)).toBe(id);
  });

  it('keeps an existing stored UUID as the token (migration)', () => {
    localStorage.setItem('bughouse_userId', 'legacy-uuid');
    expect(getToken()).toBe('legacy-uuid');
    expect(getUserId()).toBe(publicIdFor('legacy-uuid'));
  });

  it('creates and persists a token, and never exposes it as the user id', () => {
    const token = getToken();
    expect(token).toMatch(/^[0-9a-f-]{36}$/);
    expect(getToken()).toBe(token);
    expect(getUserId()).not.toBe(token);
    expect(getUserId()).toHaveLength(16);
  });
});
