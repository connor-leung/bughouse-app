package ws

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/connorleung/bughouse-server/internal/game"
	"github.com/connorleung/bughouse-server/internal/lobby"
)

// lobbyHub tracks all connected lobby clients and broadcasts updates.
type lobbyHub struct {
	mu               sync.RWMutex
	clients          map[string]*Client // keyed by userID
	manager          *lobby.Manager
	gameManager      *game.Manager
	cancelCountdowns map[string]context.CancelFunc
	countdownMu      sync.Mutex
	countdown        time.Duration // delay between all-ready and game start
	wire             func(*game.Session)
	maxOpenLobbies   int
}

func newLobbyHub(m *lobby.Manager, gm *game.Manager) *lobbyHub {
	return &lobbyHub{
		clients:          make(map[string]*Client),
		manager:          m,
		gameManager:      gm,
		cancelCountdowns: make(map[string]context.CancelFunc),
		countdown:        3 * time.Second,
		wire:             func(*game.Session) {},
		maxOpenLobbies:   100,
	}
}

func (h *lobbyHub) register(c *Client) {
	h.mu.Lock()
	h.clients[c.UserID] = c
	h.mu.Unlock()
}

func (h *lobbyHub) unregister(c *Client) {
	h.mu.Lock()
	delete(h.clients, c.UserID)
	h.mu.Unlock()
}

func (h *lobbyHub) broadcast(msgType string, data any) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	for _, c := range h.clients {
		c.Send(msgType, data)
	}
}

// ServeHTTP handles the /lobby WebSocket endpoint.
func (h *lobbyHub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	c, err := Upgrade(w, r)
	if err != nil {
		log.Printf("lobby upgrade error: %v", err)
		return
	}
	c.errType = "lobby:error"
	// An invalid name is left empty; create and join then reject with a message.
	c.DisplayName, _ = lobby.CleanText(r.URL.Query().Get("displayName"), lobby.MaxDisplayNameLen, "display name")

	h.register(c)
	defer h.unregister(c)

	// Send current lobby list immediately
	c.Send("lobby:list", h.manager.List())

	go c.WritePump()
	c.ReadPump(func(env Envelope) {
		h.handleMessage(c, env)
	})
}

// Locking: every read or write of a *lobby.Lobby happens under its lock, and
// lobby:updated is broadcast while holding it so clients see updates in order.
// Lock order is lobby → hub.mu → client; h.manager.List() locks lobbies itself,
// so it is only called with no lobby lock held.
func (h *lobbyHub) handleMessage(c *Client, env Envelope) {
	switch env.Type {
	case "lobby:list":
		c.Send("lobby:list", h.manager.List())

	case "lobby:create":
		var req struct {
			Name        string            `json:"name"`
			TimeControl lobby.TimeControl `json:"timeControl"`
			RandomTeams bool              `json:"randomTeams"`
		}
		if err := json.Unmarshal(env.Data, &req); err != nil {
			c.Send("lobby:error", map[string]string{"message": "invalid create request"})
			return
		}
		if !h.requireDisplayName(c) {
			return
		}
		name, err := lobby.CleanText(req.Name, lobby.MaxLobbyNameLen, "lobby name")
		if err != nil {
			c.Send("lobby:error", map[string]string{"message": capitalize(err.Error())})
			return
		}
		if err := lobby.ValidateTimeControl(req.TimeControl); err != nil {
			c.Send("lobby:error", map[string]string{"message": capitalize(err.Error())})
			return
		}
		if h.manager.HostsOpenLobby(c.UserID) {
			c.Send("lobby:error", map[string]string{"message": "You already have an open lobby. Leave it before creating another."})
			return
		}
		if h.manager.OpenCount() >= h.maxOpenLobbies {
			c.Send("lobby:error", map[string]string{"message": "Too many open lobbies right now. Join one or try again later."})
			return
		}
		l := h.manager.Create(name, c.UserID, c.DisplayName, req.TimeControl, req.RandomTeams)
		l.Lock()
		c.Send("lobby:created", l)
		l.Unlock()
		h.broadcast("lobby:list", h.manager.List())

	case "lobby:join":
		var req struct {
			LobbyID   string `json:"lobbyId"`
			SlotIndex int    `json:"slotIndex"`
		}
		if err := json.Unmarshal(env.Data, &req); err != nil {
			c.Send("lobby:error", map[string]string{"message": "invalid join request"})
			return
		}
		if !h.requireDisplayName(c) {
			return
		}
		l, ok := h.manager.Get(req.LobbyID)
		if !ok {
			c.Send("lobby:error", map[string]string{"message": "lobby not found"})
			return
		}
		l.Lock()
		defer l.Unlock()
		if err := l.Join(c.UserID, c.DisplayName, req.SlotIndex); err != nil {
			c.Send("lobby:error", map[string]string{"message": err.Error()})
			return
		}
		h.broadcast("lobby:updated", l)

	case "lobby:leave":
		var req struct {
			LobbyID string `json:"lobbyId"`
		}
		if err := json.Unmarshal(env.Data, &req); err != nil {
			return
		}
		l, ok := h.manager.Get(req.LobbyID)
		if !ok {
			return
		}
		l.Lock()
		l.Leave(c.UserID)
		// Cancel any countdown since lobby is no longer full/all-ready
		h.cancelCountdown(req.LobbyID)
		if l.Status == lobby.StatusStarting {
			l.Status = lobby.StatusWaiting
		}
		empty := l.PlayerCount() == 0
		if empty {
			h.manager.Delete(req.LobbyID)
		} else {
			h.broadcast("lobby:updated", l)
		}
		l.Unlock()
		if empty {
			h.broadcast("lobby:list", h.manager.List())
		}

	case "lobby:ready":
		var req struct {
			LobbyID string `json:"lobbyId"`
		}
		if err := json.Unmarshal(env.Data, &req); err != nil {
			return
		}
		l, ok := h.manager.Get(req.LobbyID)
		if !ok {
			return
		}
		l.Lock()
		defer l.Unlock()
		if l.Status == lobby.StatusInProgress {
			return
		}

		// Only players in a slot can ready up
		inLobby := false
		for _, s := range l.Slots {
			if s != nil && s.UserID == c.UserID {
				inLobby = true
				break
			}
		}
		if !inLobby {
			return
		}

		// Toggle ready state
		if l.IsReady(c.UserID) {
			l.SetUnready(c.UserID)
			h.cancelCountdown(req.LobbyID)
			if l.Status == lobby.StatusStarting {
				l.Status = lobby.StatusWaiting
			}
			h.broadcast("lobby:updated", l)
			return
		}

		l.SetReady(c.UserID)
		if l.AllReady() && l.Status == lobby.StatusWaiting {
			l.Status = lobby.StatusStarting
			h.startCountdown(l)
		}
		h.broadcast("lobby:updated", l)

	case "lobby:start":
		var req struct {
			LobbyID string `json:"lobbyId"`
		}
		if err := json.Unmarshal(env.Data, &req); err != nil {
			return
		}
		l, ok := h.manager.Get(req.LobbyID)
		if !ok {
			c.Send("lobby:error", map[string]string{"message": "cannot start game"})
			return
		}
		l.Lock()
		canStart := l.HostUserID == c.UserID && l.IsFull() && l.Status != lobby.StatusInProgress
		l.Unlock()
		if !canStart {
			c.Send("lobby:error", map[string]string{"message": "cannot start game"})
			return
		}
		h.cancelCountdown(req.LobbyID)
		h.startGame(l, func(l *lobby.Lobby) bool { return l.IsFull() })
	}
}

// startCountdown starts the game after h.countdown unless cancelled.
// The caller holds l's lock.
func (h *lobbyHub) startCountdown(l *lobby.Lobby) {
	ctx, cancel := context.WithCancel(context.Background())
	h.countdownMu.Lock()
	if prev, ok := h.cancelCountdowns[l.ID]; ok {
		prev()
	}
	h.cancelCountdowns[l.ID] = cancel
	h.countdownMu.Unlock()

	go func() {
		select {
		case <-time.After(h.countdown):
			h.countdownMu.Lock()
			delete(h.cancelCountdowns, l.ID)
			h.countdownMu.Unlock()
			// Re-check under the lock: someone may have unreadied or left
			// between the timer firing and us taking the lock.
			h.startGame(l, func(l *lobby.Lobby) bool {
				return l.Status == lobby.StatusStarting && l.AllReady()
			})
		case <-ctx.Done():
		}
	}()
}

// startGame turns the lobby into a game session exactly once. ok is checked
// under the lobby lock; the game starts only if it holds and the lobby is not
// already in progress, so a double click on Start or Start racing the ready
// countdown creates a single session.
func (h *lobbyHub) startGame(l *lobby.Lobby, ok func(*lobby.Lobby) bool) {
	l.Lock()
	if l.Status == lobby.StatusInProgress || !ok(l) {
		l.Unlock()
		return
	}
	if l.RandomTeams {
		l.ShuffleTeams()
	}
	l.Status = lobby.StatusInProgress
	sess := game.NewSession(l.ID, l.Slots, l.TimeControl)
	h.wire(sess)
	h.gameManager.Add(sess)
	sess.Start()

	h.mu.RLock()
	for _, slot := range l.Slots {
		if slot == nil {
			continue
		}
		if player, exists := h.clients[slot.UserID]; exists {
			player.Send("game:starting", map[string]any{
				"gameId": l.ID,
				"role":   slot.Role,
			})
		}
	}
	h.mu.RUnlock()
	l.Unlock()

	h.broadcast("lobby:list", h.manager.List())
}

func (h *lobbyHub) cancelCountdown(lobbyID string) {
	h.countdownMu.Lock()
	defer h.countdownMu.Unlock()
	if cancel, ok := h.cancelCountdowns[lobbyID]; ok {
		cancel()
		delete(h.cancelCountdowns, lobbyID)
	}
}

// requireDisplayName sends an error and returns false if c has no valid name.
func (h *lobbyHub) requireDisplayName(c *Client) bool {
	if c.DisplayName != "" {
		return true
	}
	c.Send("lobby:error", map[string]string{
		"message": fmt.Sprintf("Choose a display name (1–%d characters) first.", lobby.MaxDisplayNameLen),
	})
	return false
}

func capitalize(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
