import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import PlayerSlotTile from './PlayerSlotTile';

afterEach(cleanup);

describe('PlayerSlotTile', () => {
  it('shows Join only on an empty slot', () => {
    const onJoin = vi.fn();
    render(<PlayerSlotTile role="board1White" slot={null} isMe={false} isReady={false} onJoin={onJoin} />);
    expect(screen.getByText('Empty')).toBeTruthy();
    fireEvent.click(screen.getByText('Join'));
    expect(onJoin).toHaveBeenCalledOnce();
  });

  it('shows the player, (you) and Ready without a Join button', () => {
    render(
      <PlayerSlotTile
        role="board2Black"
        slot={{ userId: 'u', displayName: 'Carol', role: 'board2Black' }}
        isMe
        isReady
        onJoin={() => {}}
      />,
    );
    expect(screen.getByText(/Carol/)).toBeTruthy();
    expect(screen.getByText('(you)')).toBeTruthy();
    expect(screen.getByText('Ready')).toBeTruthy();
    expect(screen.queryByText('Join')).toBeNull();
  });
});
