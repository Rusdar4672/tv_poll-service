package domain

import "testing"

func TestNewPollCode(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 50; i++ {
		code, err := NewPollCode()
		if err != nil {
			t.Fatal(err)
		}
		if len(code) != PollCodeLen {
			t.Fatalf("len=%d want %d", len(code), PollCodeLen)
		}
		for _, r := range code {
			if !stringsContainsRune(codeAlphabet, r) {
				t.Fatalf("unexpected rune %q in %q", r, code)
			}
		}
		seen[code] = true
	}
	if len(seen) < 40 {
		t.Fatalf("expected more unique codes, got %d", len(seen))
	}
}

func TestNormalizeCode(t *testing.T) {
	if got := NormalizeCode(" k7m2px "); got != "K7M2PX" {
		t.Fatalf("got %q", got)
	}
}

func stringsContainsRune(s string, r rune) bool {
	for _, c := range s {
		if c == r {
			return true
		}
	}
	return false
}
