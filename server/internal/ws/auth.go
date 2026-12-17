package ws

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// ticketMaxAge is how long a signed ticket stays valid.
const ticketMaxAge = 60 * time.Second

// ValidTicket checks that ?ticket=<timestamp>.<hmac> was signed with secret
// and is no older than ticketMaxAge. When secret is empty (local dev), every
// request is valid.
func ValidTicket(secret string, r *http.Request, now time.Time) bool {
	if secret == "" {
		return true
	}
	parts := strings.SplitN(r.URL.Query().Get("ticket"), ".", 2)
	if len(parts) != 2 {
		return false
	}
	ts, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || now.Unix()-ts > int64(ticketMaxAge/time.Second) {
		return false
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(parts[0]))
	expected := hex.EncodeToString(mac.Sum(nil))
	return hmac.Equal([]byte(parts[1]), []byte(expected))
}

// RequireTicket rejects requests without a valid ticket with 401.
func RequireTicket(secret string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !ValidTicket(secret, r, time.Now()) {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		next(w, r)
	}
}
