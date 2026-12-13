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
	m.mu.RLock()
	all := make([]*Lobby, 0, len(m.lobbies))
	for _, l := range m.lobbies {
		all = append(all, l)
	}
	m.mu.RUnlock()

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
