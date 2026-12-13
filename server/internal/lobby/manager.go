package lobby

import "sync"

// Manager holds all active lobbies in memory.
type Manager struct {
	mu      sync.RWMutex
	lobbies map[string]*Lobby
}

func NewManager() *Manager {
	return &Manager{lobbies: make(map[string]*Lobby)}
}

func (m *Manager) Create(name, hostUserID, hostDisplayName string, tc TimeControl, randomTeams bool) *Lobby {
	l := newLobby(name, hostUserID, hostDisplayName, tc, randomTeams)
	m.mu.Lock()
	m.lobbies[l.ID] = l
	m.mu.Unlock()
	return l
}

func (m *Manager) Get(id string) (*Lobby, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	l, ok := m.lobbies[id]
	return l, ok
}

func (m *Manager) Delete(id string) {
	m.mu.Lock()
	delete(m.lobbies, id)
	m.mu.Unlock()
}

// List returns copies of the lobbies that are waiting for players.
//
// Lock order is lobby → manager: List releases the manager lock before taking
// any lobby lock, so callers must not hold a lobby lock when calling it.
func (m *Manager) List() []*Lobby {
	all := m.snapshot()
	out := make([]*Lobby, 0, len(all))
	for _, l := range all {
		l.Lock()
		if l.Status == StatusWaiting {
			out = append(out, l.Copy())
		}
		l.Unlock()
	}
	return out
}

// snapshot returns the current lobbies. It takes only the manager lock.
func (m *Manager) snapshot() []*Lobby {
	m.mu.RLock()
	defer m.mu.RUnlock()
	all := make([]*Lobby, 0, len(m.lobbies))
	for _, l := range m.lobbies {
		all = append(all, l)
	}
	return all
}

// open reports whether l has not started yet. It takes l's lock.
func open(l *Lobby) bool {
	l.Lock()
	defer l.Unlock()
	return l.Status == StatusWaiting || l.Status == StatusStarting
}

// OpenCount returns the number of lobbies that haven't started.
// Callers must not hold a lobby lock.
func (m *Manager) OpenCount() int {
	n := 0
	for _, l := range m.snapshot() {
		if open(l) {
			n++
		}
	}
	return n
}

// HostsOpenLobby reports whether userID hosts, and is still seated in, a lobby
// that hasn't started. Callers must not hold a lobby lock.
func (m *Manager) HostsOpenLobby(userID string) bool {
	for _, l := range m.snapshot() {
		// HostUserID never changes after creation, so it is safe to read
		// without the lobby lock.
		if l.HostUserID != userID {
			continue
		}
		l.Lock()
		seated := false
		for _, s := range l.Slots {
			if s != nil && s.UserID == userID {
				seated = true
			}
		}
		isOpen := l.Status == StatusWaiting || l.Status == StatusStarting
		l.Unlock()
		if seated && isOpen {
			return true
		}
	}
	return false
}
