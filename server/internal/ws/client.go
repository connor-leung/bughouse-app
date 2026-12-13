package ws

import (
	"encoding/json"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/connorleung/bughouse-server/internal/identity"
	"github.com/gorilla/websocket"
)

const (
	writeWait  = 10 * time.Second
	pongWait   = 60 * time.Second
	pingPeriod = (pongWait * 9) / 10
	maxMsgSize = 8192
)

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool { return true },
}

// Envelope is the wire format for all messages.
type Envelope struct {
	Type string          `json:"type"`
	Data json.RawMessage `json:"data"`
}

// Client wraps a WebSocket connection with thread-safe send.
type Client struct {
	UserID      string
	DisplayName string
	conn        *websocket.Conn
	send        chan []byte
	once        sync.Once
	mu          sync.Mutex // guards closed and sends on the send channel
	closed      bool

	// errType is the message type used for errors on this connection
	// ("error" for games, "lobby:error" for the lobby).
	errType string
	limiter msgLimiter
}

// Per-connection inbound message limit: a steady 5 messages per second with
// bursts of 20. Plenty for moves, premoves and chat; stops floods.
const (
	msgRatePerSec = 5
	msgBurst      = 20
)

// msgLimiter is a token bucket. It is only used from the ReadPump goroutine.
type msgLimiter struct {
	tokens   float64
	last     time.Time
	lastWarn time.Time
}

func (l *msgLimiter) allow(now time.Time) bool {
	if l.last.IsZero() {
		l.tokens = msgBurst
	} else {
		l.tokens += now.Sub(l.last).Seconds() * msgRatePerSec
		if l.tokens > msgBurst {
			l.tokens = msgBurst
		}
	}
	l.last = now
	if l.tokens < 1 {
		return false
	}
	l.tokens--
	return true
}

// Upgrade identifies the caller from their private token (see package
// identity) and upgrades the connection. Client.UserID is the derived public
// id; the token itself is never stored or sent to other clients.
func Upgrade(w http.ResponseWriter, r *http.Request) (*Client, error) {
	userID, err := identity.FromRequest(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return nil, err
	}
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return nil, err
	}
	return &Client{
		UserID:  userID,
		conn:    conn,
		send:    make(chan []byte, 64),
		errType: "error",
	}, nil
}

// Send queues a message for the client. Non-blocking; drops if buffer full
// or the client is closed. Safe to call after Close: hubs may still broadcast
// to a client between its connection closing and it being unregistered.
func (c *Client) Send(msgType string, data any) {
	raw, err := json.Marshal(data)
	if err != nil {
		log.Printf("marshal error: %v", err)
		return
	}
	env := Envelope{Type: msgType, Data: raw}
	b, _ := json.Marshal(env)
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return
	}
	select {
	case c.send <- b:
	default:
		log.Printf("client %s send buffer full, dropping message", c.UserID)
	}
}

// WritePump pumps messages from the send channel to the WebSocket.
func (c *Client) WritePump() {
	ticker := time.NewTicker(pingPeriod)
	defer func() {
		ticker.Stop()
		c.conn.Close()
	}()
	for {
		select {
		case msg, ok := <-c.send:
			c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if !ok {
				c.conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}
			if err := c.conn.WriteMessage(websocket.TextMessage, msg); err != nil {
				return
			}
		case <-ticker.C:
			c.conn.SetWriteDeadline(time.Now().Add(writeWait))
			if err := c.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}

// ReadPump reads messages from the WebSocket and calls onMsg for each.
// Blocks until the connection closes.
func (c *Client) ReadPump(onMsg func(Envelope)) {
	defer c.Close()
	c.conn.SetReadLimit(maxMsgSize)
	c.conn.SetReadDeadline(time.Now().Add(pongWait))
	c.conn.SetPongHandler(func(string) error {
		c.conn.SetReadDeadline(time.Now().Add(pongWait))
		return nil
	})
	for {
		_, raw, err := c.conn.ReadMessage()
		if err != nil {
			break
		}
		if now := time.Now(); !c.limiter.allow(now) {
			// Drop the message; warn at most once a second.
			if now.Sub(c.limiter.lastWarn) >= time.Second {
				c.limiter.lastWarn = now
				c.Send(c.errType, map[string]string{"message": "You're sending messages too fast. Slow down."})
			}
			continue
		}
		var env Envelope
		if err := json.Unmarshal(raw, &env); err != nil {
			continue
		}
		onMsg(env)
	}
}

// Close drains the send channel and closes the connection once.
func (c *Client) Close() {
	c.once.Do(func() {
		c.mu.Lock()
		c.closed = true
		close(c.send)
		c.mu.Unlock()
		c.conn.Close()
	})
}

// SendAndClose writes one message directly and closes the connection. Use it
// to reject a connection before WritePump has started.
func (c *Client) SendAndClose(msgType string, data any) {
	raw, err := json.Marshal(data)
	if err == nil {
		b, _ := json.Marshal(Envelope{Type: msgType, Data: raw})
		c.conn.SetWriteDeadline(time.Now().Add(writeWait))
		c.conn.WriteMessage(websocket.TextMessage, b)
		c.conn.WriteMessage(websocket.CloseMessage,
			websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""))
	}
	c.Close()
}
