package lobby

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Input limits enforced by the server.
const (
	MinMinutes        = 1
	MaxMinutes        = 30
	MaxIncrement      = 30
	MaxLobbyNameLen   = 40
	MaxDisplayNameLen = 32
	MaxChatLen        = 200
)

// ValidateTimeControl checks minutes in [1, 30] and increment in [0, 30].
func ValidateTimeControl(tc TimeControl) error {
	if tc.Minutes < MinMinutes || tc.Minutes > MaxMinutes {
		return fmt.Errorf("time control must be %d–%d minutes", MinMinutes, MaxMinutes)
	}
	if tc.IncrementSeconds < 0 || tc.IncrementSeconds > MaxIncrement {
		return fmt.Errorf("increment must be 0–%d seconds", MaxIncrement)
	}
	return nil
}

// CleanText trims s and checks it is 1–max characters with no control
// characters. what names the field in the error ("lobby name").
func CleanText(s string, max int, what string) (string, error) {
	s = strings.TrimSpace(s)
	n := utf8.RuneCountInString(s)
	if n == 0 || n > max {
		return "", fmt.Errorf("%s must be 1–%d characters", what, max)
	}
	if !utf8.ValidString(s) || strings.IndexFunc(s, unicode.IsControl) >= 0 {
		return "", fmt.Errorf("%s contains invalid characters", what)
	}
	return s, nil
}
