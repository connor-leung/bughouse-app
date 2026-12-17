package lobby

import (
	"strings"
	"testing"
)

func TestValidateTimeControl(t *testing.T) {
	cases := []struct {
		tc TimeControl
		ok bool
	}{
		{TimeControl{1, 0}, true},
		{TimeControl{3, 0}, true},
		{TimeControl{30, 30}, true},
		{TimeControl{0, 0}, false},
		{TimeControl{-5, 0}, false},
		{TimeControl{31, 0}, false},
		{TimeControl{3, -1}, false},
		{TimeControl{3, 31}, false},
	}
	for _, c := range cases {
		if err := ValidateTimeControl(c.tc); (err == nil) != c.ok {
			t.Errorf("ValidateTimeControl(%+v) = %v, want ok=%v", c.tc, err, c.ok)
		}
	}
}

func TestCleanText(t *testing.T) {
	cases := []struct {
		name, in string
		max      int
		want     string
		ok       bool
	}{
		{"plain", "Friday night", 40, "Friday night", true},
		{"trimmed", "  hi  ", 40, "hi", true},
		{"exactly max", strings.Repeat("a", 40), 40, strings.Repeat("a", 40), true},
		{"max counts runes", strings.Repeat("é", 32), 32, strings.Repeat("é", 32), true},
		{"empty", "", 40, "", false},
		{"only spaces", "   ", 40, "", false},
		{"too long", strings.Repeat("a", 41), 40, "", false},
		{"newline", "a\nb", 40, "", false},
		{"nul", "a\x00b", 40, "", false},
		{"invalid utf8", "a\xffb", 40, "", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := CleanText(c.in, c.max, "field")
			if (err == nil) != c.ok {
				t.Fatalf("err = %v, want ok=%v", err, c.ok)
			}
			if err != nil && !strings.Contains(err.Error(), "field") {
				t.Errorf("error %q should name the field", err)
			}
			if got != c.want {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}
