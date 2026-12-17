package main

import (
	"log"
	"net/http"
	"os"
	"strconv"

	"github.com/connorleung/bughouse-server/internal/game"
	"github.com/connorleung/bughouse-server/internal/lobby"
	"github.com/connorleung/bughouse-server/internal/ws"
)

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "3001"
	}

	secret := os.Getenv("WS_SECRET")

	lobbyManager := lobby.NewManager()
	gameManager := game.NewManager()
	handler := ws.NewHandler(lobbyManager, gameManager)

	// /test-game spawns bot goroutines, so guard it: 5 games/min per IP and a
	// global cap on concurrent test games (TEST_GAME_MAX, default 20).
	testMax := 20
	if v, err := strconv.Atoi(os.Getenv("TEST_GAME_MAX")); err == nil && v > 0 {
		testMax = v
	}
	testRL := game.NewIPRateLimiter(5, 5)
	testCap := game.NewTestGameCap(testMax)

	requireToken := func(next http.HandlerFunc) http.HandlerFunc {
		return ws.RequireTicket(secret, next)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"status":"ok"}`))
	})
	mux.HandleFunc("/lobby", requireToken(handler.HandleLobby))
	mux.HandleFunc("/game/", requireToken(handler.HandleGame))
	mux.HandleFunc("/test-game", requireToken(game.HandleTestGame(gameManager, handler.WireSession, testRL, testCap)))

	cors := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Access-Control-Allow-Origin", "*")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
			if r.Method == http.MethodOptions {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			next.ServeHTTP(w, r)
		})
	}

	log.Printf("Bughouse server listening on :%s", port)
	if err := http.ListenAndServe(":"+port, cors(mux)); err != nil {
		log.Fatal(err)
	}
}
