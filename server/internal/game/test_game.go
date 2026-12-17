package game

import (
	"encoding/json"
	"math/rand"
	"net/http"
	"strings"
	"time"

	"github.com/connorleung/bughouse-server/internal/identity"
	"github.com/connorleung/bughouse-server/internal/lobby"
)

// unconnectedTTL is how long a test game may run before someone connects to
// it. Games nobody joins within this window are resigned and reaped.
var unconnectedTTL = 30 * time.Second

// HandleTestGame creates a game with 3 bots for a single human player.
// The human is assigned Board 1 White. Call via GET /test-game?token=xxx&displayName=xxx
//
// wire attaches the WebSocket hub's broadcast callbacks; it is called once
// per session, after the bot hooks are set.
//
// Requests are rate-limited per client IP by rl, and the number of concurrent
// test games (including rematches) is bounded by limit.
func HandleTestGame(gm *Manager, wire func(*Session), rl *IPRateLimiter, limit *TestGameCap) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !rl.Allow(clientIP(r)) {
			w.Header().Set("Retry-After", "60")
			http.Error(w, "too many test games, slow down", http.StatusTooManyRequests)
			return
		}

		userID, err := identity.FromRequest(r)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		displayName := r.URL.Query().Get("displayName")
		if name, err := lobby.CleanText(displayName, lobby.MaxDisplayNameLen, "display name"); err == nil {
			displayName = name
		} else {
			displayName = "You"
		}

		// Resign any prior test-game sessions for this user so old bot
		// goroutines are stopped and sessions are cleaned up.
		for _, old := range gm.FindByPlayer(userID) {
			if strings.HasPrefix(old.ID, "T") {
				old.Resign(userID)
			}
		}

		// Resigning above releases those sessions' slots synchronously, so a
		// user replacing their own game never trips the cap.
		if !limit.TryAcquire() {
			http.Error(w, "server busy, try again shortly", http.StatusServiceUnavailable)
			return
		}

		tc := lobby.TimeControl{Minutes: 3, IncrementSeconds: 0}

		// Human is slot 0 (board1White); bots fill slots 1-3
		slots := [4]*lobby.PlayerSlot{
			{UserID: userID, DisplayName: displayName, Role: lobby.Board1White},
			{UserID: "bot-1", DisplayName: "Bot 1", Role: lobby.Board1Black},
			{UserID: "bot-2", DisplayName: "Bot 2", Role: lobby.Board2White},
			{UserID: "bot-3", DisplayName: "Bot 3", Role: lobby.Board2Black},
		}

		sess := NewSession(generateTestID(), slots, tc)

		// spawnBots wires up bot goroutines, cleanup, and recursive rematch
		// support so every rematch also gets fresh bots. Each session in the
		// chain holds one cap slot, released when it ends.
		var spawnBots func(s *Session)
		spawnBots = func(s *Session) {
			stopCh := make(chan struct{})
			s.OnEnd = func(sess *Session, winTeam int, reason EndReason) {
				close(stopCh)
				gm.Remove(sess.ID)
				limit.Release()
			}
			s.OnRematch = func(newSess *Session) {
				limit.acquire()
				spawnBots(newSess)
			}
			// Bots start with the session, after the hub has wired its
			// callbacks, so they never race the wiring.
			s.OnStart = func(s *Session) {
				for i := 1; i <= 3; i++ {
					go RunBot(s, i, stopCh)
				}
			}
		}
		spawnBots(sess)
		wire(sess)
		gm.Add(sess)

		sess.Start()

		// Reap the game if nobody ever connects to it.
		time.AfterFunc(unconnectedTTL, func() {
			if !sess.WasConnected() {
				sess.Resign(userID)
			}
		})

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"gameId": sess.ID})
	}
}

func generateTestID() string {
	const chars = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	b := make([]byte, 8)
	for i := range b {
		b[i] = chars[rand.Intn(len(chars))]
	}
	return "T" + string(b)
}
