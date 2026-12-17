import { describe, expect, it } from 'vitest';
import { BoardRole, clockIndex, opponentRole, partnerRole, roleTeam } from './types';

const ROLES: BoardRole[] = ['board1White', 'board1Black', 'board2White', 'board2Black'];

describe('role helpers', () => {
  it('assigns teams: board1White + board2Black vs board1Black + board2White', () => {
    expect(ROLES.map(roleTeam)).toEqual([1, 2, 2, 1]);
  });

  it('maps roles to clock indices in Players order', () => {
    expect(ROLES.map(clockIndex)).toEqual([0, 1, 2, 3]);
  });

  it('opponent is the other colour on the same board', () => {
    expect(opponentRole('board1White')).toBe('board1Black');
    expect(opponentRole('board2Black')).toBe('board2White');
  });

  it('partner is on the other board and on the same team', () => {
    for (const r of ROLES) {
      const p = partnerRole(r);
      expect(p.slice(0, 6)).not.toBe(r.slice(0, 6));
      expect(roleTeam(p)).toBe(roleTeam(r));
      expect(partnerRole(p)).toBe(r);
    }
  });

  it('opponent is always on the other team', () => {
    for (const r of ROLES) expect(roleTeam(opponentRole(r))).not.toBe(roleTeam(r));
  });
});
