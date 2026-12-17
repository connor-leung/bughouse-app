package game

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/connorleung/bughouse-server/internal/identity"
)

// --------------------------------------------------------------------------
// IPRateLimiter
// --------------------------------------------------------------------------

type fakeClock struct{ t time.Time }

func (c *fakeClock) now() time.Time          { return c.t }
func (c *fakeClock) advance(d time.Duration) { c.t = c.t.Add(d) }

func newFakeLimiter(perMinute, burst int) (*IPRateLimiter, *fakeClock) {
	clk := &fakeClock{t: time.Unix(1_000_000, 0)}
	l := NewIPRateLimiter(perMinute, burst)
	l.now = clk.now
	return l, clk
}

func TestIPRateLimiter_BurstThenDeny(t *testing.T) {
	l, _ := newFakeLimiter(5, 5)
	for i := 0; i < 5; i++ {
		if !l.Allow("1.1.1.1") {
			t.Fatalf("request %d should be allowed", i+1)
		}
	}
	if l.Allow("1.1.1.1") {
		t.Fatal("6th request should be denied")
	}
}

func TestIPRateLimiter_Refills(t *testing.T) {
	l, clk := newFakeLimiter(5, 5)
	for i := 0; i < 5; i++ {
		l.Allow("ip")
	}
	clk.advance(11 * time.Second)
	if l.Allow("ip") {
		t.Fatal("should still be denied before 12s refill")
	}
	clk.advance(1 * time.Second)
	if !l.Allow("ip") {
		t.Fatal("one token should have refilled after 12s")
	}
	if l.Allow("ip") {
		t.Fatal("only one token should have refilled")
	}
}

func TestIPRateLimiter_KeysIndependent(t *testing.T) {
	l, _ := newFakeLimiter(5, 5)
	for i := 0; i < 5; i++ {
		l.Allow("a")
	}
	if l.Allow("a") {
		t.Fatal("a should be exhausted")
	}
	if !l.Allow("b") {
		t.Fatal("b should be unaffected by a")
	}
}

func TestIPRateLimiter_SweepsIdleBuckets(t *testing.T) {
	l, clk := newFakeLimiter(5, 5)
	l.Allow("a")
	l.Allow("b")
	clk.advance(2 * time.Minute)
	l.Allow("c") // triggers sweep; a and b have fully refilled
	if got := l.size(); got != 1 {
		t.Fatalf("expected 1 bucket after sweep, got %d", got)
	}
}

// --------------------------------------------------------------------------
// TestGameCap
// --------------------------------------------------------------------------

func TestTestGameCap(t *testing.T) {
	c := NewTestGameCap(2)
	if !c.TryAcquire() || !c.TryAcquire() {
		t.Fatal("first two acquires should succeed")
	}
	if c.TryAcquire() {
		t.Fatal("third acquire should fail")
	}
	c.Release()
	if !c.TryAcquire() {
		t.Fatal("acquire after release should succeed")
	}
	c.Release()
	c.Release()
	c.Release() // extra release must not go negative
	if c.Active() != 0 {
		t.Fatalf("active = %d, want 0", c.Active())
	}
}

// --------------------------------------------------------------------------
// HandleTestGame
// --------------------------------------------------------------------------

func testGameRequest(userID, ip string) *http.Request {
	r := httptest.NewRequest(http.MethodGet, "/test-game?token="+userID, nil)
	if ip != "" {
		r.Header.Set("Fly-Client-IP", ip)
	}
	return r
}

// resignAll ends every session so bot goroutines and clocks stop.
func resignAll(gm *Manager) {
	gm.mu.RLock()
	var all []*Session
	for _, s := range gm.sessions {
		all = append(all, s)
	}
	gm.mu.RUnlock()
	for _, s := range all {
		s.Resign(s.Players[0].UserID)
	}
}

func fireBurst(h http.HandlerFunc, n int, req func(i int) *http.Request) map[int]int {
	var mu sync.Mutex
	codes := map[int]int{}
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			rec := httptest.NewRecorder()
			h(rec, req(i))
			mu.Lock()
			codes[rec.Code]++
			mu.Unlock()
		}(i)
	}
	wg.Wait()
	return codes
}

func TestHandleTestGame_BurstRespectsCap(t *testing.T) {
	gm := NewManager()
	limit := NewTestGameCap(5)
	h := HandleTestGame(gm, func(*Session) {}, NewIPRateLimiter(1000, 1000), limit)
	t.Cleanup(func() { resignAll(gm) })

	codes := fireBurst(h, 100, func(i int) *http.Request {
		return testGameRequest(fmt.Sprintf("u%d", i), fmt.Sprintf("10.0.0.%d", i))
	})

	if codes[http.StatusOK] != 5 || codes[http.StatusServiceUnavailable] != 95 {
		t.Fatalf("codes = %v, want 5×200 and 95×503", codes)
	}
	if n := len(gm.sessions); n != 5 {
		t.Fatalf("manager holds %d sessions, want 5", n)
	}
	if limit.Active() != 5 {
		t.Fatalf("cap active = %d, want 5", limit.Active())
	}
}

func TestHandleTestGame_BurstFromOneIPIsRateLimited(t *testing.T) {
	gm := NewManager()
	h := HandleTestGame(gm, func(*Session) {}, NewIPRateLimiter(5, 5), NewTestGameCap(1000))
	t.Cleanup(func() { resignAll(gm) })

	codes := fireBurst(h, 100, func(i int) *http.Request {
		return testGameRequest(fmt.Sprintf("u%d", i), "203.0.113.7")
	})

	if codes[http.StatusOK] != 5 || codes[http.StatusTooManyRequests] != 95 {
		t.Fatalf("codes = %v, want 5×200 and 95×429", codes)
	}
}

func TestHandleTestGame_OneGamePerUser(t *testing.T) {
	gm := NewManager()
	limit := NewTestGameCap(10)
	h := HandleTestGame(gm, func(*Session) {}, NewIPRateLimiter(1000, 1000), limit)
	t.Cleanup(func() { resignAll(gm) })

	for i := 0; i < 3; i++ {
		rec := httptest.NewRecorder()
		h(rec, testGameRequest("same-user", "10.0.0.1"))
		if rec.Code != http.StatusOK {
			t.Fatalf("request %d: code %d", i+1, rec.Code)
		}
	}
	if got := len(gm.FindByPlayer(identity.PublicID("same-user"))); got != 1 {
		t.Fatalf("user has %d active sessions, want 1", got)
	}
	if limit.Active() != 1 {
		t.Fatalf("cap active = %d, want 1", limit.Active())
	}
}

func TestHandleTestGame_ReapsUnconnected(t *testing.T) {
	old := unconnectedTTL
	unconnectedTTL = 50 * time.Millisecond
	t.Cleanup(func() { unconnectedTTL = old })

	gm := NewManager()
	limit := NewTestGameCap(10)
	h := HandleTestGame(gm, func(*Session) {}, NewIPRateLimiter(1000, 1000), limit)
	t.Cleanup(func() { resignAll(gm) })

	// One game nobody joins, one that a client connects to.
	h(httptest.NewRecorder(), testGameRequest("ghost", "10.0.0.1"))
	h(httptest.NewRecorder(), testGameRequest("player", "10.0.0.2"))
	gm.FindByPlayer(identity.PublicID("player"))[0].MarkConnected()

	deadline := time.Now().Add(2 * time.Second)
	for len(gm.FindByPlayer(identity.PublicID("ghost"))) > 0 {
		if time.Now().After(deadline) {
			t.Fatal("unconnected session was not reaped")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if len(gm.FindByPlayer(identity.PublicID("player"))) != 1 {
		t.Fatal("connected session should not be reaped")
	}
	if limit.Active() != 1 {
		t.Fatalf("cap active = %d, want 1", limit.Active())
	}
}
