// Package identity turns a client's private token into the public player id
// the server uses everywhere else.
//
// Clients keep a random token (a UUID in localStorage) and send it only to the
// server. The server derives the public id from it and never accepts a public
// id from a client, so knowing someone's public id (it appears in lobby and
// game broadcasts) is not enough to act as them.
package identity

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
)

// MaxTokenLen bounds the token a client may send.
const MaxTokenLen = 128

// PublicID derives the public id for token: the first 16 hex characters of
// sha256("bughouse-id:" + token). web/lib/identity.ts computes the same value.
func PublicID(token string) string {
	sum := sha256.Sum256([]byte("bughouse-id:" + token))
	return hex.EncodeToString(sum[:])[:16]
}

// FromRequest reads the private token from ?token= and returns its public id.
// ?userId= is accepted as the token for clients loaded before this change: it
// carried the same localStorage UUID, so those players keep their identity.
func FromRequest(r *http.Request) (string, error) {
	q := r.URL.Query()
	token := q.Get("token")
	if token == "" {
		token = q.Get("userId")
	}
	if token == "" || len(token) > MaxTokenLen {
		return "", errors.New("missing or invalid token")
	}
	return PublicID(token), nil
}
