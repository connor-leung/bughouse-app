package identity

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPublicID(t *testing.T) {
	const token = "3f2b8c1e-7d4a-4e9b-a6c2-1b5d9e8f0a7c"
	got := PublicID(token)
	if len(got) != 16 {
		t.Fatalf("len = %d, want 16", len(got))
	}
	if got != PublicID(token) {
		t.Error("PublicID is not deterministic")
	}
	if got == PublicID(token+"x") {
		t.Error("different tokens gave the same id")
	}
	if strings.Contains(got, token) {
		t.Error("public id leaks the token")
	}
}

// Fixed vectors shared with web/lib/identity.test.ts: client and server must
// derive the same id.
func TestPublicIDVectors(t *testing.T) {
	vectors := map[string]string{
		"3f2b8c1e-7d4a-4e9b-a6c2-1b5d9e8f0a7c": "c6bd3610764eaddb",
		"a":                                    "8adb5941da0446e8",
		"héllo ♞":                              "d7b19fda6fd94d05",
	}
	for token, want := range vectors {
		if got := PublicID(token); got != want {
			t.Errorf("PublicID(%q) = %s, want %s", token, got, want)
		}
	}
}

func TestFromRequest(t *testing.T) {
	cases := []struct {
		query string
		want  string
		ok    bool
	}{
		{"token=abc", PublicID("abc"), true},
		{"userId=abc", PublicID("abc"), true}, // legacy clients
		{"token=abc&userId=other", PublicID("abc"), true},
		{"", "", false},
		{"token=" + strings.Repeat("a", MaxTokenLen+1), "", false},
	}
	for _, c := range cases {
		r := httptest.NewRequest("GET", "/lobby?"+c.query, nil)
		got, err := FromRequest(r)
		if (err == nil) != c.ok || got != c.want {
			t.Errorf("FromRequest(%q) = %q, %v; want %q ok=%v", c.query, got, err, c.want, c.ok)
		}
	}
}
