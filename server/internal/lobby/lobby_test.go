package lobby

import (
	"sort"
	"strings"
	"testing"
)

func fullLobby() *Lobby {
	l := newLobby("test", "u0", "Host", TimeControl{Minutes: 3}, false)
	for i := 1; i < 4; i++ {
		if err := l.Join("u"+string(rune('0'+i)), "P", i); err != nil {
			panic(err)
		}
	}
	return l
}

func TestHostStartsInSlotZero(t *testing.T) {
	l := newLobby("name", "host", "Host", TimeControl{Minutes: 3}, true)
	s := l.Slots[0]
	if s == nil || s.UserID != "host" || s.DisplayName != "Host" || s.Role != Board1White {
		t.Fatalf("slot 0 = %+v", s)
	}
	if l.Status != StatusWaiting || l.PlayerCount() != 1 || l.ReadyPlayerIDs == nil {
		t.Errorf("new lobby = %+v", l)
	}
}

func TestJoin(t *testing.T) {
	l := newLobby("name", "host", "Host", TimeControl{Minutes: 3}, false)

	if err := l.Join("a", "A", 2); err != nil {
		t.Fatal(err)
	}
	if l.Slots[2].Role != Board2White {
		t.Errorf("slot 2 role = %s", l.Slots[2].Role)
	}

	// Moving to another slot frees the old one.
	if err := l.Join("a", "A", 3); err != nil {
		t.Fatal(err)
	}
	if l.Slots[2] != nil || l.Slots[3] == nil || l.Slots[3].UserID != "a" {
		t.Errorf("move failed: slots = %+v", l.Slots)
	}

	if err := l.Join("b", "B", 0); err == nil {
		t.Error("joining a taken slot should fail")
	}
	for _, idx := range []int{-1, 4} {
		if err := l.Join("b", "B", idx); err == nil {
			t.Errorf("joining slot %d should fail", idx)
		}
	}
	if l.PlayerCount() != 2 {
		t.Errorf("player count = %d, want 2", l.PlayerCount())
	}
}

func TestLeaveAlsoUnreadies(t *testing.T) {
	l := fullLobby()
	l.SetReady("u2")
	l.Leave("u2")
	if l.Slots[2] != nil {
		t.Error("slot should be freed")
	}
	if l.IsReady("u2") {
		t.Error("leaving should clear ready")
	}
}

func TestReady(t *testing.T) {
	l := fullLobby()
	l.SetReady("u1")
	l.SetReady("u1")
	if len(l.ReadyPlayerIDs) != 1 {
		t.Errorf("duplicate ready: %v", l.ReadyPlayerIDs)
	}
	l.SetUnready("u1")
	if l.IsReady("u1") {
		t.Error("unready failed")
	}
}

func TestAllReady(t *testing.T) {
	l := newLobby("n", "u0", "H", TimeControl{Minutes: 3}, false)
	l.Join("u1", "P", 1)
	l.Join("u2", "P", 2)
	for _, id := range []string{"u0", "u1", "u2"} {
		l.SetReady(id)
	}
	if l.AllReady() {
		t.Error("3 seated players should not be all ready")
	}
	l.Join("u3", "P", 3)
	if l.AllReady() {
		t.Error("4 seated, 3 ready should not be all ready")
	}
	l.SetReady("u3")
	if !l.AllReady() {
		t.Error("4 seated, 4 ready should be all ready")
	}
}

func TestShuffleTeams(t *testing.T) {
	for i := 0; i < 50; i++ {
		l := fullLobby()
		l.ShuffleTeams()

		var users []string
		roles := map[BoardRole]bool{}
		for idx, s := range l.Slots {
			if s == nil {
				t.Fatalf("slot %d empty after shuffle", idx)
			}
			if s.Role != allRoles[idx] {
				t.Errorf("slot %d has role %s", idx, s.Role)
			}
			users = append(users, s.UserID)
			roles[s.Role] = true
		}
		sort.Strings(users)
		if strings.Join(users, ",") != "u0,u1,u2,u3" {
			t.Fatalf("users after shuffle = %v", users)
		}
		if len(roles) != 4 {
			t.Fatalf("roles after shuffle = %v", roles)
		}
	}
}

func TestTeams(t *testing.T) {
	cases := map[BoardRole]int{Board1White: 1, Board2Black: 1, Board1Black: 2, Board2White: 2}
	for r, want := range cases {
		if r.Team() != want {
			t.Errorf("%s team = %d, want %d", r, r.Team(), want)
		}
	}
}

func TestGenerateID(t *testing.T) {
	const charset = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	for i := 0; i < 200; i++ {
		id := generateID()
		if len(id) != 6 {
			t.Fatalf("id %q has length %d", id, len(id))
		}
		for _, c := range id {
			if !strings.ContainsRune(charset, c) {
				t.Fatalf("id %q has bad char %q", id, c)
			}
		}
	}
}

func TestManagerListOnlyWaiting(t *testing.T) {
	m := NewManager()
	a := m.Create("a", "h1", "H", TimeControl{Minutes: 3}, false)
	b := m.Create("b", "h2", "H", TimeControl{Minutes: 3}, false)
	b.Status = StatusInProgress

	list := m.List()
	if len(list) != 1 || list[0].ID != a.ID {
		t.Errorf("List = %v, want only %s", list, a.ID)
	}
	if _, ok := m.Get(b.ID); !ok {
		t.Error("Get should find in-progress lobby")
	}
	m.Delete(a.ID)
	if _, ok := m.Get(a.ID); ok {
		t.Error("Delete failed")
	}
}
