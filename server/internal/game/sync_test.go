package game

import (
	"sync/atomic"
	"testing"
	"time"
)

func boardField(t *testing.T, snap map[string]any, board, key string) (string, bool) {
	t.Helper()
	b, ok := snap[board].(map[string]any)
	if !ok {
		t.Fatalf("snapshot %s is %T", board, snap[board])
	}
	v, ok := b[key]
	if !ok {
		return "", false
	}
	return v.(string), true
}

func TestSnapshotLastMove(t *testing.T) {
	s := newTestSession()

	snap := s.Snapshot()
	for _, board := range []string{"board1", "board2"} {
		if _, ok := boardField(t, snap, board, "lastTo"); ok {
			t.Errorf("%s: lastTo set before any move", board)
		}
	}

	requireMove(t, s, "p1", mv("1", "e2", "e4"))
	snap = s.Snapshot()
	if from, _ := boardField(t, snap, "board1", "lastFrom"); from != "e2" {
		t.Errorf("board1 lastFrom = %q, want e2", from)
	}
	if to, _ := boardField(t, snap, "board1", "lastTo"); to != "e4" {
		t.Errorf("board1 lastTo = %q, want e4", to)
	}
	if _, ok := boardField(t, snap, "board2", "lastTo"); ok {
		t.Error("board2 lastTo set by a move on board 1")
	}

	// A drop has a destination but no origin square.
	requireMove(t, s, "p2", mv("1", "d7", "d5"))
	requireMove(t, s, "p1", mv("1", "e4", "d5"))
	requireMove(t, s, "p3", drp("2", "pawn", "e5"))
	snap = s.Snapshot()
	if _, ok := boardField(t, snap, "board2", "lastFrom"); ok {
		t.Error("board2 lastFrom set for a drop")
	}
	if to, _ := boardField(t, snap, "board2", "lastTo"); to != "e5" {
		t.Errorf("board2 lastTo = %q, want e5", to)
	}
}

func TestClocksMsIncludesTimeSinceLastTick(t *testing.T) {
	s := newTestSession() // 60 minutes
	const full = int64(60 * 60 * 1000)
	if got := s.ClocksMs(); got[0] != full || got[2] != full {
		t.Fatalf("before start: %v", got)
	}
	s.Start()
	defer s.Resign("p1")
	time.Sleep(250 * time.Millisecond)
	got := s.ClocksMs()
	// Board 1 white and board 2 white are running; the blacks are not.
	for _, idx := range []int{0, 2} {
		if spent := full - got[idx]; spent < 200 || spent > 1000 {
			t.Errorf("clock %d spent %d ms after 250 ms, want ~250", idx, spent)
		}
	}
	for _, idx := range []int{1, 3} {
		if got[idx] != full {
			t.Errorf("clock %d = %d, want untouched %d", idx, got[idx], full)
		}
	}
}

func TestOnClockFiresUntilGameEnds(t *testing.T) {
	prev := ClockSyncInterval
	ClockSyncInterval = 20 * time.Millisecond
	defer func() { ClockSyncInterval = prev }()

	s := newTestSession()
	var ticks atomic.Int32
	s.OnClock = func(*Session) { ticks.Add(1) }
	s.Start()

	time.Sleep(110 * time.Millisecond)
	if n := ticks.Load(); n < 2 {
		t.Fatalf("OnClock fired %d times in 110 ms at a 20 ms interval", n)
	}

	s.Resign("p1")
	time.Sleep(30 * time.Millisecond) // let an in-flight tick finish
	after := ticks.Load()
	time.Sleep(100 * time.Millisecond)
	if n := ticks.Load(); n != after {
		t.Errorf("OnClock fired %d more times after the game ended", n-after)
	}
}
