package domain

import (
	"crypto/rand"
	"strings"
)

// Alphabet without 0/O/1/I so a code is readable from a TV screen.
const codeAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"

const PollCodeLen = 6

func NewPollCode() (string, error) {
	raw := make([]byte, PollCodeLen)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	out := make([]byte, PollCodeLen)
	for i, b := range raw {
		out[i] = codeAlphabet[int(b)%len(codeAlphabet)]
	}
	return string(out), nil
}

func NormalizeCode(raw string) string {
	return strings.ToUpper(strings.TrimSpace(raw))
}
