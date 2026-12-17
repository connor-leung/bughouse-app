package ws

import (
	"net/http"

	"github.com/connorleung/bughouse-server/internal/game"
	"github.com/connorleung/bughouse-server/internal/lobby"
)

// Handler exposes HTTP handlers for the lobby and game WebSocket endpoints.
type Handler struct {
	Lobby *lobbyHub
	Game  *gameHub
}

func NewHandler(lm *lobby.Manager, gm *game.Manager) *Handler {
	gh := newGameHub(gm)
	lh := newLobbyHub(lm, gm)
	lh.wire = gh.wireSession
	return &Handler{Lobby: lh, Game: gh}
}

// WireSession attaches the game hub's broadcast callbacks to a session created
// outside the hubs (e.g. a bot test game). Call once, before Start.
func (h *Handler) WireSession(s *game.Session) {
	h.Game.wireSession(s)
}

func (h *Handler) HandleLobby(w http.ResponseWriter, r *http.Request) {
	h.Lobby.ServeHTTP(w, r)
}

func (h *Handler) HandleGame(w http.ResponseWriter, r *http.Request) {
	h.Game.ServeHTTP(w, r)
}
