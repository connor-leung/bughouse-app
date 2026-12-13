import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import NameEntryForm from './NameEntryForm';

const push = vi.fn();
const replace = vi.fn();
vi.mock('next/navigation', () => ({ useRouter: () => ({ push, replace }) }));

beforeEach(() => localStorage.clear());
afterEach(cleanup);

describe('NameEntryForm', () => {
  // #20: "Change Display Name" used to bounce returning players straight back.
  it('lets a player who already has a name reach the form', () => {
    localStorage.setItem('bughouse_displayName', 'Alice');
    render(<NameEntryForm />);
    expect(screen.getByPlaceholderText('Display name')).toBeTruthy();
    expect(replace).not.toHaveBeenCalled();
    expect(push).not.toHaveBeenCalled();
  });

  it('saves a trimmed name and goes home', () => {
    render(<NameEntryForm />);
    fireEvent.change(screen.getByPlaceholderText('Display name'), { target: { value: '  Bob  ' } });
    fireEvent.click(screen.getByText('Start Playing'));
    expect(localStorage.getItem('bughouse_displayName')).toBe('Bob');
    expect(push).toHaveBeenCalledWith('/home');
  });

  it('rejects a blank name', () => {
    render(<NameEntryForm />);
    fireEvent.change(screen.getByPlaceholderText('Display name'), { target: { value: '   ' } });
    fireEvent.click(screen.getByText('Start Playing'));
    expect(screen.getByText('Please enter a display name.')).toBeTruthy();
    expect(push).not.toHaveBeenCalled();
  });
});
