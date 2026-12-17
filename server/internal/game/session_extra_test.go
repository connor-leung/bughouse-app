package game

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/connorleung/bughouse-server/internal/engine"
	"github.com/connorleung/bughouse-server/internal/lobby"
)

func TestSnapshotShape(t *testing.T) {
	s := newTestSession()
	requireMove(t, s, "p1", mv("1", "e2", "e4"))

	raw, err := json.Marshal(s.Snapshot())
	if err != nil {
		t.Fatal(err)
	}
	var snap struct {
		GameID string `json:"gameId"`
		Board1 struct {
			FEN     string `json:"fen"`
			IsCheck bool   `json:"isCheck"`
		} `json:"board1"`
		Board2 struct {
			FEN string `json:"fen"`
		} `json:"board2"`
		Bank         map[string]map[string]int `json:"bank"`
		Players      []map[string]string       `json:"players"`
		ClocksMs     []int64                   `json:"clocksMs"`
		Scores       []int                     `json:"scores"`
		PlayerScores map[string]int            `json:"playerScores"`
	}
	if err := json.Unmarshal(raw, &snap); err != nil {
		t.Fatal(err)
	}

	if snap.GameID != "test-game" {
		t.Errorf("gameId = %q", snap.GameID)
	}
	if want := "rnbqkbnr/pppppppp/8/8/4P3/8/PPPP1PPP/RNBQKBNR b"; len(snap.Board1.FEN) < len(want) || snap.Board1.FEN[:len(want)] != want {
		t.Errorf("board1 fen = %q", snap.Board1.FEN)
	}
	if snap.Board1.IsCheck {
		t.Error("board1 should not be in check")
	}
	if want := "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w"; snap.Board2.FEN[:len(want)] != want {
		t.Errorf("board2 fen = %q", snap.Board2.FEN)
	}
	for _, k := range []string{"board1White", "board1Black", "board2White", "board2Black"} {
		bank, ok := snap.Bank[k]
		if !ok {
			t.Errorf("bank missing %s", k)
		} else if len(bank) != 0 {
			t.Errorf("bank %s should be empty, got %v", k, bank)
		}
	}
	if len(snap.Players) != 4 {
		t.Fatalf("players = %d, want 4", len(snap.Players))
	}
	if p := snap.Players[0]; p["userId"] != "p1" || p["displayName"] != "Alice" || p["role"] != "board1White" {
		t.Errorf("players[0] = %v", p)
	}
	if len(snap.ClocksMs) != 4 {
		t.Errorf("clocksMs len = %d, want 4", len(snap.ClocksMs))
	}
	if len(snap.Scores) != 2 || snap.Scores[0] != 0 || snap.Scores[1] != 0 {
		t.Errorf("scores = %v", snap.Scores)
	}
	if snap.PlayerScores == nil {
		t.Error("playerScores should be an object, not null")
	}
}

func TestSnapshotBankMirrorsEngine(t *testing.T) {
	s := newTestSession()
	s.game.Banks[engine.Board1][engine.Black].Add(engine.Knight)
	s.game.Banks[engine.Board2][engine.White].Add(engine.Pawn)
	s.game.Banks[engine.Board2][engine.White].Add(engine.Pawn)

	bank := s.Snapshot()["bank"].(map[string]any)
	if got := bank["board1Black"].(map[string]int); got["knight"] != 1 || len(got) != 1 {
		t.Errorf("board1Black = %v, want knight:1", got)
	}
	if got := bank["board2White"].(map[string]int); got["pawn"] != 2 || len(got) != 1 {
		t.Errorf("board2White = %v, want pawn:2", got)
	}
	if got := bank["board1White"].(map[string]int); len(got) != 0 {
		t.Errorf("board1White = %v, want empty", got)
	}
}

func TestIncrementAppliedOnMove(t *testing.T) {
	slots := [4]*lobby.PlayerSlot{
		{UserID: "p1", Role: lobby.Board1White},
		{UserID: "p2", Role: lobby.Board1Black},
		{UserID: "p3", Role: lobby.Board2White},
		{UserID: "p4", Role: lobby.Board2Black},
	}
	s := NewSession("inc", slots, lobby.TimeControl{Minutes: 1, IncrementSeconds: 5})
	// Clocks aren't started, so only the increment changes the value.
	requireMove(t, s, "p1", mv("1", "e2", "e4"))
	if got := s.clocks.Remaining(0); got != 65_000 {
		t.Errorf("p1 clock = %d, want 65000", got)
	}
	if got := s.clocks.Remaining(1); got != 60_000 {
		t.Errorf("p2 clock = %d, want 60000", got)
	}
}

func TestClockTimeoutEndsGameForOpposingTeam(t *testing.T) {
	s := newTestSession()
	// Swap in a short clock that keeps the session's real timeout callback.
	s.clocks = NewClockManager(200, 0, s.clocks.onTimeout)

	type result struct {
		team   int
		reason EndReason
	}
	done := make(chan result, 1)
	s.OnEnd = func(_ *Session, winTeam int, reason EndReason) {
		done <- result{winTeam, reason}
	}
	s.Start()

	select {
	case r := <-done:
		// Board 1 white (p1, team 1) is the first clock checked to run out.
		if r.reason != EndTimeout {
			t.Errorf("reason = %q, want timeout", r.reason)
		}
		if r.team != 2 {
			t.Errorf("winning team = %d, want 2", r.team)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("game did not end on timeout")
	}
}

func TestRematchSwapsColoursAndScores(t *testing.T) {
	s := newTestSession()
	s.Resign("p2") // team 1 (p1, p4) wins
	if s.Scores != [2]int{1, 0} {
		t.Fatalf("scores after resign = %v", s.Scores)
	}

	next := s.NewRematchSession()
	if next.ID == s.ID || next.ID == "" {
		t.Errorf("rematch id = %q, want a fresh id", next.ID)
	}
	wantOrder := []struct {
		user string
		role lobby.BoardRole
	}{
		{"p2", lobby.Board1White},
		{"p1", lobby.Board1Black},
		{"p4", lobby.Board2White},
		{"p3", lobby.Board2Black},
	}
	for i, w := range wantOrder {
		p := next.Players[i]
		if p == nil || p.UserID != w.user || p.Role != w.role {
			t.Errorf("slot %d = %+v, want %s as %s", i, p, w.user, w.role)
		}
	}
	// p1 and p4 are now team 2, so their team's score moves with them.
	if next.Scores != [2]int{0, 1} {
		t.Errorf("rematch scores = %v, want [0 1]", next.Scores)
	}
	want := map[string]int{"p1": 1, "p4": 1}
	for id, n := range want {
		if next.PlayerScores[id] != n {
			t.Errorf("PlayerScores[%s] = %d, want %d", id, next.PlayerScores[id], n)
		}
	}
	if len(next.PlayerScores) != 2 {
		t.Errorf("PlayerScores = %v", next.PlayerScores)
	}
	if next.IsEnded() {
		t.Error("rematch session should not be ended")
	}
}

func TestEndFiresOnce(t *testing.T) {
	s := newTestSession()
	calls := 0
	s.OnEnd = func(*Session, int, EndReason) { calls++ }

	s.Resign("p1")         // team 2 wins
	s.Resign("p2")         // ignored
	s.end(1, EndCheckmate) // ignored

	if calls != 1 {
		t.Errorf("OnEnd called %d times, want 1", calls)
	}
	if s.Scores != [2]int{0, 1} {
		t.Errorf("scores = %v, want [0 1]", s.Scores)
	}
	if s.PlayerScores["p2"] != 1 || s.PlayerScores["p3"] != 1 || s.PlayerScores["p1"] != 0 {
		t.Errorf("player scores = %v", s.PlayerScores)
	}
}

func TestResignByNonPlayerIgnored(t *testing.T) {
	s := newTestSession()
	called := false
	s.OnEnd = func(*Session, int, EndReason) { called = true }
	s.Resign("stranger")
	if called || s.IsEnded() {
		t.Error("resign by a non-player should not end the game")
	}
}

func TestRematchVotes(t *testing.T) {
	s := newTestSession()
	s.VoteRematch("p1")
	s.VoteRematch("p1")
	s.VoteRematch("p3")
	if got := len(s.RematchVoterIDs()); got != 2 {
		t.Errorf("voters = %d, want 2 (duplicates collapse)", got)
	}
}

// TestBotGameRunsToCompletion smoke-tests engine, clocks and bots together:
// four bots on a short clock must finish the game.
func TestBotGameRunsToCompletion(t *testing.T) {
	if testing.Short() {
		t.Skip("bot smoke test skipped in -short mode")
	}
	slots := [4]*lobby.PlayerSlot{
		{UserID: "b1", Role: lobby.Board1White},
		{UserID: "b2", Role: lobby.Board1Black},
		{UserID: "b3", Role: lobby.Board2White},
		{UserID: "b4", Role: lobby.Board2Black},
	}
	s := NewSession("bots", slots, lobby.TimeControl{Minutes: 1})
	s.clocks = NewClockManager(3000, 0, s.clocks.onTimeout)

	stopCh := make(chan struct{})
	done := make(chan EndReason, 1)
	s.OnEnd = func(_ *Session, _ int, reason EndReason) {
		close(stopCh)
		done <- reason
	}
	for i := 0; i < 4; i++ {
		go RunBot(s, i, stopCh)
	}
	s.Start()

	select {
	case reason := <-done:
		t.Logf("bot game ended by %s", reason)
	case <-time.After(10 * time.Second):
		s.Resign("b1")
		t.Fatal("bot game did not finish within 10s")
	}
}
