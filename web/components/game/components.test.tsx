import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import PieceBankBar from './PieceBankBar';
import GameResultBanner from './GameResultBanner';
import type { PlayerSlot } from '@/lib/types';

const push = vi.fn();
vi.mock('next/navigation', () => ({ useRouter: () => ({ push, replace: vi.fn() }) }));

afterEach(cleanup);

describe('PieceBankBar', () => {
  it('shows an empty-reserve message', () => {
    render(<PieceBankBar bank={{}} color="white" selectedPiece={null} onSelectPiece={() => {}} />);
    expect(screen.getByText('No pieces in reserve')).toBeTruthy();
  });

  it('renders nothing when empty and disabled', () => {
    const { container } = render(
      <PieceBankBar bank={{}} color="white" selectedPiece={null} onSelectPiece={() => {}} disabled />,
    );
    expect(container.innerHTML).toBe('');
  });

  it('selects and deselects a piece', () => {
    const onSelect = vi.fn();
    const { rerender } = render(
      <PieceBankBar bank={{ knight: 2, pawn: 1 }} color="black" selectedPiece={null} onSelectPiece={onSelect} />,
    );
    const buttons = screen.getAllByRole('button');
    expect(buttons).toHaveLength(2);
    expect(screen.getByText('2')).toBeTruthy(); // count badge only when > 1

    fireEvent.click(buttons[0]); // reserve order is queen → pawn, so knight is first
    expect(onSelect).toHaveBeenLastCalledWith('knight');

    rerender(<PieceBankBar bank={{ knight: 2, pawn: 1 }} color="black" selectedPiece="knight" onSelectPiece={onSelect} />);
    fireEvent.click(screen.getAllByRole('button')[0]);
    expect(onSelect).toHaveBeenLastCalledWith(null);
  });

  it('ignores clicks when disabled', () => {
    const onSelect = vi.fn();
    render(<PieceBankBar bank={{ queen: 1 }} color="white" selectedPiece={null} onSelectPiece={onSelect} disabled />);
    fireEvent.click(screen.getByRole('button'));
    expect(onSelect).not.toHaveBeenCalled();
  });
});

describe('GameResultBanner', () => {
  const players: PlayerSlot[] = [
    { userId: 'a', displayName: 'A', role: 'board1White' },
    { userId: 'b', displayName: 'B', role: 'board1Black' },
    { userId: 'c', displayName: 'C', role: 'board2White' },
    { userId: 'd', displayName: 'D', role: 'board2Black' },
  ];
  const result = { winningTeam: 1 as const, reason: 'checkmate' as const, scores: [1, 0] as [number, number] };

  it('shows victory for the winning team', () => {
    render(<GameResultBanner result={result} myRole="board2Black" players={players} rematchVotes={[]} onRematch={() => {}} />);
    expect(screen.getByText('Victory')).toBeTruthy();
    expect(screen.getByText('Checkmate')).toBeTruthy();
  });

  it('shows defeat for the losing team', () => {
    render(<GameResultBanner result={result} myRole="board1Black" players={players} rematchVotes={[]} onRematch={() => {}} />);
    expect(screen.getByText('Defeat')).toBeTruthy();
  });

  it('disables rematch after voting', () => {
    const onRematch = vi.fn();
    const { rerender } = render(
      <GameResultBanner result={result} myRole="board1White" players={players} rematchVotes={[]} onRematch={onRematch} />,
    );
    fireEvent.click(screen.getByText('Rematch'));
    expect(onRematch).toHaveBeenCalledOnce();

    rerender(<GameResultBanner result={result} myRole="board1White" players={players} rematchVotes={['a']} onRematch={onRematch} />);
    const waiting = screen.getByText('Waiting…') as HTMLButtonElement;
    expect(waiting.disabled).toBe(true);
    expect(screen.getByText('1/4')).toBeTruthy();
  });

  it('Leave goes home', () => {
    render(<GameResultBanner result={result} myRole="board1White" players={players} rematchVotes={[]} onRematch={() => {}} />);
    fireEvent.click(screen.getByText('Leave'));
    expect(push).toHaveBeenCalledWith('/home');
  });
});
