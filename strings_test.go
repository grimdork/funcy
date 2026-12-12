package funcy

import (
	"encoding/base64"
	"strings"
	"testing"
)

func TestGenerateToken(t *testing.T) {
	t1 := GenerateToken("alice")
	t2 := GenerateToken("alice")

	if len(t1) != 43 {
		t.Fatalf("expected 43-char token, got %d (%q)", len(t1), t1)
	}
	if t1 == t2 {
		t.Fatalf("expected unique tokens, got duplicate %q", t1)
	}
	if strings.Contains(t1, "alice") {
		t.Fatalf("token should not contain username: %q", t1)
	}
	raw, err := base64.RawURLEncoding.DecodeString(t1)
	if err != nil {
		t.Fatalf("token is not valid RawURLEncoding: %v", err)
	}
	if len(raw) != 32 {
		t.Fatalf("expected 32 random bytes, got %d", len(raw))
	}
}

func TestGenerateString(t *testing.T) {
	tests := []struct {
		name    string
		n       int
		wantLen int
	}{
		{name: "negative", n: -5, wantLen: 0},
		{name: "zero", n: 0, wantLen: 0},
		{name: "single", n: 1, wantLen: 1},
		{name: "sixteen", n: 16, wantLen: 16},
		{name: "sixtyfour", n: 64, wantLen: 64},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := GenerateString(tc.n)
			if len(got) != tc.wantLen {
				t.Fatalf("GenerateString(%d) len = %d, want %d", tc.n, len(got), tc.wantLen)
			}
			for i := range len(got) {
				if !strings.ContainsRune(validChars, rune(got[i])) {
					t.Fatalf("unexpected char %q at index %d", got[i], i)
				}
			}
		})
	}
}

func TestBase6424(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{in: "", want: ""},
		{in: "a", want: "V/"},
		{in: "ab", want: "V74"},
		{in: "abc", want: "V7qM"},
		{in: "abcd", want: "V7qMY/"},
	}

	for _, tc := range tests {
		got := Base6424(tc.in)
		if got != tc.want {
			t.Errorf("Base6424(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
