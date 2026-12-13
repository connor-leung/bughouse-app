package ws

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/connorleung/bughouse-server/internal/game"
	"github.com/connorleung/bughouse-server/internal/identity"
	"github.com/connorleung/bughouse-server/internal/lobby"
	"github.com/gorilla/websocket"
)

func TestMain(m *testing.M) {
	log.SetOutput(io.Discard) // the hubs log every message
	os.Exit(m.Run())
}

// --------------------------------------------------------------------------
// Harness
// --------------------------------------------------------------------------

const msgTimeout = 2 * time.Second

type testServer struct {
	*httptest.Server
	h  *Handler
	lm *lobby.Manager
	gm *game.Manager
}

// newTestServer serves the real lobby and game hubs behind ticket auth, as
// main does. An empty secret disables auth.
func newTestServer(t *testing.T, secret string) *testServer {
	t.Helper()
	lm := lobby.NewManager()
	gm := game.NewManager()
	h := NewHandler(lm, gm)
	h.Lobby.countdown = 100 * time.Millisecond

	mux := http.NewServeMux()
	mux.HandleFunc("/lobby", RequireTicket(secret, h.HandleLobby))
	mux.HandleFunc("/game/", RequireTicket(secret, h.HandleGame))
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return &testServer{Server: srv, h: h, lm: lm, gm: gm}
}

// pid is the public id the server derives for a test token.
func pid(token string) string { return identity.PublicID(token) }

type wsClient struct {
	t    *testing.T
	name string // the private token it connected with
	pub  string // its public id
	conn *websocket.Conn
	msgs chan Envelope
}

func (s *testServer) wsURL(path string, q url.Values) string {
	return "ws" + strings.TrimPrefix(s.URL, "http") + path + "?" + q.Encode()
}

// dial connects with userID as its private token. Its display name is the
// token upper-cased and its public id is pid(userID).
func (s *testServer) dial(t *testing.T, path, userID string) *wsClient {
	t.Helper()
	q := url.Values{"token": {userID}, "displayName": {strings.ToUpper(userID)}}
	conn, _, err := websocket.DefaultDialer.Dial(s.wsURL(path, q), nil)
	if err != nil {
		t.Fatalf("dial %s as %s: %v", path, userID, err)
	}
	c := &wsClient{t: t, name: userID, pub: pid(userID), conn: conn, msgs: make(chan Envelope, 256)}
	go func() {
		defer close(c.msgs)
		for {
			_, raw, err := conn.ReadMessage()
			if err != nil {
				return
			}
			var env Envelope
			if json.Unmarshal(raw, &env) == nil {
				c.msgs <- env
			}
		}
	}()
	t.Cleanup(func() { conn.Close() })
	return c
}

func (c *wsClient) send(msgType string, data any) {
	c.t.Helper()
	raw, _ := json.Marshal(data)
	b, _ := json.Marshal(Envelope{Type: msgType, Data: raw})
	if err := c.conn.WriteMessage(websocket.TextMessage, b); err != nil {
		c.t.Fatalf("%s send %s: %v", c.name, msgType, err)
	}
}

// expect skips messages until one of msgType arrives and decodes it into out
// (if non-nil).
func (c *wsClient) expect(msgType string, out any) {
	c.t.Helper()
	deadline := time.After(msgTimeout)
	for {
		select {
		case env, ok := <-c.msgs:
			if !ok {
				c.t.Fatalf("%s: connection closed waiting for %s", c.name, msgType)
			}
			if env.Type != msgType {
				continue
			}
			if out != nil {
				if err := json.Unmarshal(env.Data, out); err != nil {
					c.t.Fatalf("%s: decode %s: %v", c.name, msgType, err)
				}
			}
			return
		case <-deadline:
			c.t.Fatalf("%s: timed out waiting for %s", c.name, msgType)
		}
	}
}

// expectWhere waits for a msgType message whose payload satisfies match.
func expectWhere[T any](c *wsClient, msgType string, match func(T) bool) T {
	c.t.Helper()
	deadline := time.After(msgTimeout)
	for {
		select {
		case env, ok := <-c.msgs:
			if !ok {
				c.t.Fatalf("%s: connection closed waiting for %s", c.name, msgType)
			}
			if env.Type != msgType {
				continue
			}
			var v T
			if err := json.Unmarshal(env.Data, &v); err != nil {
				c.t.Fatalf("%s: decode %s: %v", c.name, msgType, err)
			}
			if match(v) {
				return v
			}
		case <-deadline:
			var zero T
			c.t.Fatalf("%s: timed out waiting for matching %s", c.name, msgType)
			return zero
		}
	}
}

// count drains messages for d and returns how many were of msgType.
func (c *wsClient) count(msgType string, d time.Duration) int {
	n := 0
	deadline := time.After(d)
	for {
		select {
		case env, ok := <-c.msgs:
			if !ok {
				return n
			}
			if env.Type == msgType {
				n++
			}
		case <-deadline:
			return n
		}
	}
}

func (c *wsClient) expectNone(msgType string, d time.Duration) {
	c.t.Helper()
	if n := c.count(msgType, d); n > 0 {
		c.t.Fatalf("%s: got %d unexpected %s", c.name, n, msgType)
	}
}

// --------------------------------------------------------------------------
// Lobby hub
// --------------------------------------------------------------------------

type lobbyMsg struct {
	ID             string               `json:"id"`
	Name           string               `json:"name"`
	HostUserID     string               `json:"hostUserId"`
	Slots          [4]*lobby.PlayerSlot `json:"slots"`
	Status         lobby.Status         `json:"status"`
	ReadyPlayerIDs []string             `json:"readyPlayerIds"`
}

type startingMsg struct {
	GameID string          `json:"gameId"`
	Role   lobby.BoardRole `json:"role"`
}

// fourInLobby connects a, b, c, d to /lobby; a creates a lobby (random teams
// off) and the others take slots 1-3 in order.
func fourInLobby(t *testing.T, s *testServer) ([]*wsClient, lobbyMsg) {
	t.Helper()
	var clients []*wsClient
	for _, id := range []string{"a", "b", "c", "d"} {
		c := s.dial(t, "/lobby", id)
		c.expect("lobby:list", nil)
		clients = append(clients, c)
	}

	clients[0].send("lobby:create", map[string]any{
		"name":        "Test lobby",
		"timeControl": map[string]int{"minutes": 3, "incrementSeconds": 0},
		"randomTeams": false,
	})
	var l lobbyMsg
	clients[0].expect("lobby:created", &l)

	for i, c := range clients[1:] {
		c.send("lobby:join", map[string]any{"lobbyId": l.ID, "slotIndex": i + 1})
		want := c.pub
		l = expectWhere(clients[0], "lobby:updated", func(m lobbyMsg) bool {
			return m.Slots[i+1] != nil && m.Slots[i+1].UserID == want
		})
	}
	return clients, l
}

// readyAll readies each client in turn, waiting for the server to record it.
// It returns once
// the lobby reports status "starting".
func readyAll(t *testing.T, clients []*wsClient, lobbyID string) {
	t.Helper()
	for i, c := range clients {
		c.send("lobby:ready", map[string]string{"lobbyId": lobbyID})
		n := i + 1
		m := expectWhere(clients[0], "lobby:updated", func(m lobbyMsg) bool { return len(m.ReadyPlayerIDs) == n })
		if n == len(clients) && m.Status != lobby.StatusStarting {
			t.Fatalf("all ready but status = %s", m.Status)
		}
	}
}

func TestLobby_ConnectSendsList(t *testing.T) {
	s := newTestServer(t, "")
	c := s.dial(t, "/lobby", "a")
	var list []lobbyMsg
	c.expect("lobby:list", &list)
	if len(list) != 0 {
		t.Errorf("list = %v, want empty", list)
	}
}

func TestLobby_CreateBroadcastsList(t *testing.T) {
	s := newTestServer(t, "")
	host := s.dial(t, "/lobby", "host")
	other := s.dial(t, "/lobby", "other")
	host.expect("lobby:list", nil)
	other.expect("lobby:list", nil)

	host.send("lobby:create", map[string]any{
		"name":        "Friday night",
		"timeControl": map[string]int{"minutes": 5, "incrementSeconds": 2},
	})
	var created lobbyMsg
	host.expect("lobby:created", &created)
	if created.Name != "Friday night" || created.HostUserID != pid("host") || created.Status != lobby.StatusWaiting {
		t.Errorf("created = %+v", created)
	}
	if s0 := created.Slots[0]; s0 == nil || s0.UserID != pid("host") || s0.DisplayName != "HOST" {
		t.Errorf("slot 0 = %+v, want host", s0)
	}

	list := expectWhere(other, "lobby:list", func(l []lobbyMsg) bool { return len(l) == 1 })
	if list[0].ID != created.ID {
		t.Errorf("listed %s, want %s", list[0].ID, created.ID)
	}
}

func TestLobby_CreateRejectsEmptyName(t *testing.T) {
	s := newTestServer(t, "")
	c := s.dial(t, "/lobby", "a")
	c.send("lobby:create", map[string]any{"name": ""})
	var e struct{ Message string }
	c.expect("lobby:error", &e)
	if e.Message == "" {
		t.Error("lobby:error should carry a message")
	}
}

func TestLobby_JoinBroadcastsUpdate(t *testing.T) {
	s := newTestServer(t, "")
	_, l := fourInLobby(t, s)
	for i, want := range []string{"a", "b", "c", "d"} {
		if l.Slots[i] == nil || l.Slots[i].UserID != pid(want) {
			t.Errorf("slot %d = %+v, want %s", i, l.Slots[i], want)
		}
	}
}

func TestLobby_JoinTakenSlotErrors(t *testing.T) {
	s := newTestServer(t, "")
	a := s.dial(t, "/lobby", "a")
	b := s.dial(t, "/lobby", "b")
	a.send("lobby:create", map[string]any{"name": "x", "timeControl": map[string]int{"minutes": 3}})
	var l lobbyMsg
	a.expect("lobby:created", &l)

	b.send("lobby:join", map[string]any{"lobbyId": l.ID, "slotIndex": 0})
	b.expect("lobby:error", nil)
	b.send("lobby:join", map[string]any{"lobbyId": "NOPE", "slotIndex": 1})
	b.expect("lobby:error", nil)
}

func TestLobby_AllReadyStartsGame(t *testing.T) {
	s := newTestServer(t, "")
	clients, l := fourInLobby(t, s)

	readyAll(t, clients, l.ID)

	wantRoles := []lobby.BoardRole{lobby.Board1White, lobby.Board1Black, lobby.Board2White, lobby.Board2Black}
	for i, c := range clients {
		var st startingMsg
		c.expect("game:starting", &st)
		if st.GameID != l.ID {
			t.Errorf("%s: gameId = %s, want %s", c.name, st.GameID, l.ID)
		}
		if st.Role != wantRoles[i] {
			t.Errorf("%s: role = %s, want %s", c.name, st.Role, wantRoles[i])
		}
	}
	sess, ok := s.gm.Get(l.ID)
	if !ok {
		t.Fatal("game session was not created")
	}
	t.Cleanup(func() { sess.Resign(pid("a")) })

	// The lobby leaves the public list once the game is in progress.
	other := s.dial(t, "/lobby", "late")
	var list []lobbyMsg
	other.expect("lobby:list", &list)
	if len(list) != 0 {
		t.Errorf("in-progress lobby still listed: %v", list)
	}
}

func TestLobby_UnreadyDuringCountdownCancels(t *testing.T) {
	s := newTestServer(t, "")
	s.h.Lobby.countdown = 400 * time.Millisecond
	clients, l := fourInLobby(t, s)

	readyAll(t, clients, l.ID)

	clients[2].send("lobby:ready", map[string]string{"lobbyId": l.ID}) // toggles back to unready
	expectWhere(clients[0], "lobby:updated", func(m lobbyMsg) bool { return m.Status == lobby.StatusWaiting })

	clients[0].expectNone("game:starting", 700*time.Millisecond)
	if _, ok := s.gm.Get(l.ID); ok {
		t.Error("game session was created despite cancelled countdown")
	}
}

func TestLobby_HostStart(t *testing.T) {
	s := newTestServer(t, "")
	clients, l := fourInLobby(t, s)

	clients[1].send("lobby:start", map[string]string{"lobbyId": l.ID})
	clients[1].expect("lobby:error", nil) // only the host may start

	clients[0].send("lobby:start", map[string]string{"lobbyId": l.ID})
	for _, c := range clients {
		c.expect("game:starting", nil)
	}
	if sess, ok := s.gm.Get(l.ID); ok {
		t.Cleanup(func() { sess.Resign(pid("a")) })
	}
}

func TestLobby_LeaveLastPlayerDeletesLobby(t *testing.T) {
	s := newTestServer(t, "")
	a := s.dial(t, "/lobby", "a")
	a.send("lobby:create", map[string]any{"name": "x", "timeControl": map[string]int{"minutes": 3}})
	var l lobbyMsg
	a.expect("lobby:created", &l)

	a.send("lobby:leave", map[string]string{"lobbyId": l.ID})
	expectWhere(a, "lobby:list", func(list []lobbyMsg) bool { return len(list) == 0 })
	if _, ok := s.lm.Get(l.ID); ok {
		t.Error("empty lobby was not deleted")
	}
}

func TestLobby_DoubleStartCreatesOneSession(t *testing.T) {
	s := newTestServer(t, "")
	clients, l := fourInLobby(t, s)

	clients[0].send("lobby:start", map[string]string{"lobbyId": l.ID})
	clients[0].send("lobby:start", map[string]string{"lobbyId": l.ID})
	if n := clients[1].count("game:starting", 500*time.Millisecond); n != 1 {
		t.Errorf("b got game:starting %d times, want 1", n)
	}
	if sess, ok := s.gm.Get(l.ID); ok {
		sess.Resign(pid("a"))
	}
}

func TestLobby_DisconnectFreesSeat(t *testing.T) {
	t.Skip("known bug: #15")
	s := newTestServer(t, "")
	clients, l := fourInLobby(t, s)

	clients[1].conn.Close()
	expectWhere(clients[0], "lobby:updated", func(m lobbyMsg) bool {
		return m.ID == l.ID && m.Slots[1] == nil
	})
}

// --------------------------------------------------------------------------
// Game hub
// --------------------------------------------------------------------------

type snapshotMsg struct {
	GameID string `json:"gameId"`
	Board1 struct {
		FEN string `json:"fen"`
	} `json:"board1"`
	Players []struct {
		UserID string          `json:"userId"`
		Role   lobby.BoardRole `json:"role"`
	} `json:"players"`
}

type endedMsg struct {
	WinningTeam int    `json:"winningTeam"`
	Reason      string `json:"reason"`
	Scores      []int  `json:"scores"`
}

// startGame adds a running session with players a (b1 White), b (b1 Black),
// c (b2 White) and d (b2 Black) and connects all four.
func startGame(t *testing.T, s *testServer) (*game.Session, []*wsClient) {
	t.Helper()
	ids := []string{"a", "b", "c", "d"}
	roles := []lobby.BoardRole{lobby.Board1White, lobby.Board1Black, lobby.Board2White, lobby.Board2Black}
	var slots [4]*lobby.PlayerSlot
	for i := range slots {
		slots[i] = &lobby.PlayerSlot{UserID: pid(ids[i]), DisplayName: strings.ToUpper(ids[i]), Role: roles[i]}
	}
	sess := game.NewSession(fmt.Sprintf("G%d", time.Now().UnixNano()), slots, lobby.TimeControl{Minutes: 3})
	s.h.WireSession(sess)
	s.gm.Add(sess)
	sess.Start()
	t.Cleanup(func() { sess.Resign(pid("a")) })

	var clients []*wsClient
	for _, id := range ids {
		c := s.dial(t, "/game/"+sess.ID, id)
		var snap snapshotMsg
		c.expect("game:state", &snap)
		if snap.GameID != sess.ID || len(snap.Players) != 4 {
			t.Fatalf("%s: game:state = %+v", id, snap)
		}
		clients = append(clients, c)
	}
	return sess, clients
}

func TestGame_UnknownID(t *testing.T) {
	s := newTestServer(t, "")
	c := s.dial(t, "/game/NOPE", "a")
	var e struct{ Message string }
	c.expect("error", &e)
	if e.Message != "game not found" {
		t.Errorf("message = %q", e.Message)
	}
}

func TestGame_LegalMoveBroadcastsToAll(t *testing.T) {
	s := newTestServer(t, "")
	_, clients := startGame(t, s)

	clients[0].send("game:move", map[string]string{"board": "1", "from": "e2", "to": "e4"})
	for _, c := range clients {
		snap := expectWhere(c, "game:update", func(m snapshotMsg) bool { return true })
		if !strings.HasPrefix(snap.Board1.FEN, "rnbqkbnr/pppppppp/8/8/4P3/8/PPPP1PPP/RNBQKBNR b") {
			t.Errorf("%s: board1 = %s", c.name, snap.Board1.FEN)
		}
	}
}

func TestGame_IllegalMoveErrorsSenderOnly(t *testing.T) {
	s := newTestServer(t, "")
	_, clients := startGame(t, s)

	clients[1].send("game:move", map[string]string{"board": "1", "from": "e7", "to": "e5"}) // not b's turn
	var e struct{ Message string }
	clients[1].expect("error", &e)
	if e.Message != "not your turn" {
		t.Errorf("message = %q", e.Message)
	}

	clients[0].send("game:move", map[string]string{"board": "1", "from": "e2", "to": "e5"}) // illegal
	clients[0].expect("error", nil)

	for _, c := range []*wsClient{clients[2], clients[3]} {
		c.expectNone("error", 200*time.Millisecond)
	}
	clients[0].expectNone("game:update", 100*time.Millisecond)
}

func TestGame_ChatReachesTeamOnly(t *testing.T) {
	s := newTestServer(t, "")
	_, clients := startGame(t, s)

	clients[0].send("game:message", map[string]string{"text": "trade queens"})
	for _, c := range []*wsClient{clients[0], clients[3]} { // a and d are team 1
		var m struct {
			SenderID   string `json:"senderId"`
			SenderName string `json:"senderName"`
			Text       string `json:"text"`
		}
		c.expect("game:message", &m)
		if m.SenderID != pid("a") || m.SenderName != "A" || m.Text != "trade queens" {
			t.Errorf("%s got %+v", c.name, m)
		}
	}
	for _, c := range []*wsClient{clients[1], clients[2]} {
		c.expectNone("game:message", 200*time.Millisecond)
	}
}

func TestGame_ResignEndsGame(t *testing.T) {
	s := newTestServer(t, "")
	_, clients := startGame(t, s)

	clients[1].send("game:resign", nil) // b is team 2
	for _, c := range clients {
		var e endedMsg
		c.expect("game:ended", &e)
		if e.WinningTeam != 1 || e.Reason != "resignation" {
			t.Errorf("%s: game:ended = %+v", c.name, e)
		}
	}
}

func TestGame_RematchSwapsRoles(t *testing.T) {
	s := newTestServer(t, "")
	sess, clients := startGame(t, s)

	clients[0].send("game:resign", nil)
	for _, c := range clients {
		c.expect("game:ended", nil)
	}
	for _, c := range clients {
		c.send("game:rematch", nil)
	}

	want := map[string]lobby.BoardRole{
		"a": lobby.Board1Black, "b": lobby.Board1White,
		"c": lobby.Board2Black, "d": lobby.Board2White,
	}
	var newID string
	for _, c := range clients {
		var st startingMsg
		c.expect("game:starting", &st)
		if st.GameID == "" || st.GameID == sess.ID {
			t.Errorf("%s: rematch gameId = %q", c.name, st.GameID)
		}
		if newID != "" && st.GameID != newID {
			t.Errorf("%s: gameId %s differs from %s", c.name, st.GameID, newID)
		}
		newID = st.GameID
		if st.Role != want[c.name] {
			t.Errorf("%s: role = %s, want %s", c.name, st.Role, want[c.name])
		}
	}
	next, ok := s.gm.Get(newID)
	if !ok {
		t.Fatal("rematch session not in manager")
	}
	t.Cleanup(func() { next.Resign(pid("a")) })
}

func TestGame_EndedBroadcastOnce(t *testing.T) {
	s := newTestServer(t, "")
	_, clients := startGame(t, s)

	clients[0].send("game:resign", nil)
	if n := clients[1].count("game:ended", 500*time.Millisecond); n != 1 {
		t.Errorf("game:ended received %d times, want 1", n)
	}
}

func TestGame_ImpersonationRejected(t *testing.T) {
	s := newTestServer(t, "")
	sess, clients := startGame(t, s)

	// Anyone can read a's public id from the lobby list or a snapshot, and
	// may send it as ?token= or the legacy ?userId=. Either way the server
	// derives a different identity, which is not a player in this game.
	for _, param := range []string{"token", "userId"} {
		q := url.Values{param: {clients[0].pub}}
		conn, _, err := websocket.DefaultDialer.Dial(s.wsURL("/game/"+sess.ID, q), nil)
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := json.Marshal(Envelope{Type: "game:resign"})
		conn.WriteMessage(websocket.TextMessage, raw)
		mv, _ := json.Marshal(map[string]string{"board": "1", "from": "e2", "to": "e4"})
		raw, _ = json.Marshal(Envelope{Type: "game:move", Data: mv})
		conn.WriteMessage(websocket.TextMessage, raw)
		defer conn.Close()
	}
	clients[1].expectNone("game:ended", 300*time.Millisecond)
	clients[1].expectNone("game:update", 0)
	if sess.IsEnded() {
		t.Fatal("impersonator resigned for a")
	}

	// The real player is still connected and can move.
	clients[0].send("game:move", map[string]string{"board": "1", "from": "e2", "to": "e4"})
	clients[0].expect("game:update", nil)
}

func TestTokenNeverBroadcast(t *testing.T) {
	s := newTestServer(t, "")
	const secret = "private-token-1234"
	host := s.dial(t, "/lobby", secret)
	watcher := s.dial(t, "/lobby", "watcher")
	createLobby(host, "x", 3, 0)

	deadline := time.After(500 * time.Millisecond)
	for {
		select {
		case env := <-watcher.msgs:
			if strings.Contains(string(env.Data), secret) {
				t.Fatalf("%s leaked the token: %s", env.Type, env.Data)
			}
			if strings.Contains(string(env.Data), pid(secret)) {
				return // saw the host's public id, not their token
			}
		case <-deadline:
			t.Fatal("watcher never saw the new lobby")
		}
	}
}

func TestMissingTokenRejected(t *testing.T) {
	s := newTestServer(t, "")
	_, resp, err := websocket.DefaultDialer.Dial(s.wsURL("/lobby", url.Values{}), nil)
	if err == nil || resp == nil || resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("resp = %v, err = %v; want 400", resp, err)
	}
}

// --------------------------------------------------------------------------
// Ticket auth
// --------------------------------------------------------------------------

func sign(secret string, ts int64) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(strconv.FormatInt(ts, 10)))
	return strconv.FormatInt(ts, 10) + "." + hex.EncodeToString(mac.Sum(nil))
}

func TestTicketAuth(t *testing.T) {
	const secret = "s3cret"
	s := newTestServer(t, secret)
	now := time.Now().Unix()

	cases := []struct {
		name   string
		ticket string
		want   int
	}{
		{"missing", "", http.StatusUnauthorized},
		{"malformed", "garbage", http.StatusUnauthorized},
		{"bad signature", strconv.FormatInt(now, 10) + ".deadbeef", http.StatusUnauthorized},
		{"wrong secret", sign("other", now), http.StatusUnauthorized},
		{"expired", sign(secret, now-120), http.StatusUnauthorized},
		{"valid", sign(secret, now), http.StatusSwitchingProtocols},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			q := url.Values{"userId": {"a"}}
			if tc.ticket != "" {
				q.Set("ticket", tc.ticket)
			}
			conn, resp, err := websocket.DefaultDialer.Dial(s.wsURL("/lobby", q), nil)
			if conn != nil {
				conn.Close()
			}
			if resp == nil {
				t.Fatalf("no response: %v", err)
			}
			if resp.StatusCode != tc.want {
				t.Errorf("status = %d, want %d", resp.StatusCode, tc.want)
			}
		})
	}
}

func TestValidTicketNoSecretAllowsAll(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/lobby", nil)
	if !ValidTicket("", r, time.Now()) {
		t.Error("empty secret should allow every request")
	}
}

// A broadcast that races with a client disconnecting used to panic with
// "send on closed channel" and take the server down.
func TestGame_BroadcastAfterDisconnectDoesNotPanic(t *testing.T) {
	s := newTestServer(t, "")
	sess, clients := startGame(t, s)
	for _, c := range clients {
		c.conn.Close()
	}
	for i := 0; i < 50; i++ {
		sess.OnUpdate(sess)
	}
	sess.Resign(pid("a"))
}

func TestClient_SendAfterCloseIsNoop(t *testing.T) {
	s := newTestServer(t, "")
	var got *Client
	done := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := Upgrade(w, r)
		if err != nil {
			t.Error(err)
			return
		}
		got = c
		close(done)
	}))
	defer srv.Close()
	_ = s
	conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http")+"?token=t", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	<-done
	got.Close()
	got.Send("x", nil) // must not panic
	got.Close()        // idempotent
}

// Regression for #8: readies sent at the same moment used to be lost to an
// unlocked append, so the lobby never reached "starting".
func TestLobby_ConcurrentReadiesAllCount(t *testing.T) {
	s := newTestServer(t, "")
	clients, l := fourInLobby(t, s)
	for _, c := range clients {
		c.send("lobby:ready", map[string]string{"lobbyId": l.ID})
	}
	for _, c := range clients {
		c.expect("game:starting", nil)
	}
	if sess, ok := s.gm.Get(l.ID); ok {
		t.Cleanup(func() { sess.Resign(pid("a")) })
	}
}

// --------------------------------------------------------------------------
// Input validation (#11)
// --------------------------------------------------------------------------

func createLobby(c *wsClient, name string, minutes, inc int) {
	c.send("lobby:create", map[string]any{
		"name":        name,
		"timeControl": map[string]int{"minutes": minutes, "incrementSeconds": inc},
	})
}

func expectLobbyError(t *testing.T, c *wsClient, contains string) {
	t.Helper()
	var e struct{ Message string }
	c.expect("lobby:error", &e)
	if !strings.Contains(e.Message, contains) {
		t.Errorf("lobby:error = %q, want it to contain %q", e.Message, contains)
	}
}

func TestLobby_CreateValidation(t *testing.T) {
	cases := []struct {
		name     string
		lobby    string
		min, inc int
		errText  string
	}{
		{"zero minutes", "x", 0, 0, "1–30 minutes"},
		{"negative minutes", "x", -3, 0, "1–30 minutes"},
		{"too many minutes", "x", 31, 0, "1–30 minutes"},
		{"negative increment", "x", 3, -1, "0–30 seconds"},
		{"blank name", "   ", 3, 0, "Lobby name must be 1–40"},
		{"long name", strings.Repeat("n", 41), 3, 0, "Lobby name must be 1–40"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := newTestServer(t, "")
			c := s.dial(t, "/lobby", "a")
			createLobby(c, tc.lobby, tc.min, tc.inc)
			expectLobbyError(t, c, tc.errText)
			if n := len(s.lm.List()); n != 0 {
				t.Errorf("%d lobbies created, want 0", n)
			}
		})
	}
}

func TestLobby_CreateTrimsName(t *testing.T) {
	s := newTestServer(t, "")
	c := s.dial(t, "/lobby", "a")
	createLobby(c, "  Friday  ", 3, 0)
	var l lobbyMsg
	c.expect("lobby:created", &l)
	if l.Name != "Friday" {
		t.Errorf("name = %q, want trimmed", l.Name)
	}
}

func TestLobby_DisplayNameRequired(t *testing.T) {
	s := newTestServer(t, "")
	for _, name := range []string{"", "   ", strings.Repeat("x", 33)} {
		q := url.Values{"userId": {"a"}, "displayName": {name}}
		conn, _, err := websocket.DefaultDialer.Dial(s.wsURL("/lobby", q), nil)
		if err != nil {
			t.Fatal(err)
		}
		c := &wsClient{t: t, name: "a", conn: conn, msgs: make(chan Envelope, 16)}
		go func() {
			defer close(c.msgs)
			for {
				var env Envelope
				if err := conn.ReadJSON(&env); err != nil {
					return
				}
				c.msgs <- env
			}
		}()
		createLobby(c, "x", 3, 0)
		expectLobbyError(t, c, "display name")
		conn.Close()
	}
}

func TestLobby_OneOpenLobbyPerHost(t *testing.T) {
	s := newTestServer(t, "")
	c := s.dial(t, "/lobby", "a")
	createLobby(c, "first", 3, 0)
	var l lobbyMsg
	c.expect("lobby:created", &l)

	createLobby(c, "second", 3, 0)
	expectLobbyError(t, c, "already have an open lobby")

	// Leaving frees the host to create again.
	c.send("lobby:leave", map[string]string{"lobbyId": l.ID})
	createLobby(c, "third", 3, 0)
	c.expect("lobby:created", nil)
}

func TestLobby_GlobalCap(t *testing.T) {
	s := newTestServer(t, "")
	s.h.Lobby.maxOpenLobbies = 3
	for i := 0; i < 3; i++ {
		c := s.dial(t, "/lobby", fmt.Sprintf("h%d", i))
		createLobby(c, "x", 3, 0)
		c.expect("lobby:created", nil)
	}
	c := s.dial(t, "/lobby", "late")
	createLobby(c, "x", 3, 0)
	expectLobbyError(t, c, "Too many open lobbies")
}

func TestGame_ChatValidation(t *testing.T) {
	s := newTestServer(t, "")
	_, clients := startGame(t, s)

	for _, text := range []string{"   ", strings.Repeat("x", 201)} {
		clients[0].send("game:message", map[string]string{"text": text})
		var e struct{ Message string }
		clients[0].expect("error", &e)
		if !strings.Contains(e.Message, "1–200") {
			t.Errorf("error = %q", e.Message)
		}
	}
	clients[3].expectNone("game:message", 200*time.Millisecond)

	clients[0].send("game:message", map[string]string{"text": "  gg  "})
	var m struct{ Text string }
	clients[3].expect("game:message", &m)
	if m.Text != "gg" {
		t.Errorf("text = %q, want trimmed", m.Text)
	}
}

func TestMessageRateLimit(t *testing.T) {
	s := newTestServer(t, "")
	c := s.dial(t, "/lobby", "a")
	c.expect("lobby:list", nil)
	for i := 0; i < msgBurst+10; i++ {
		c.send("lobby:list", nil)
	}
	got := 0
	deadline := time.After(time.Second)
	sawError := false
loop:
	for {
		select {
		case env := <-c.msgs:
			switch env.Type {
			case "lobby:list":
				got++
			case "lobby:error":
				sawError = true
			}
		case <-deadline:
			break loop
		}
	}
	if !sawError {
		t.Error("expected a rate-limit lobby:error")
	}
	if got > msgBurst+5 { // a few tokens may refill during the burst
		t.Errorf("%d messages handled, want about %d", got, msgBurst)
	}
}
