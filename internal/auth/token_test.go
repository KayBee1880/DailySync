package auth

import (
	"bytes"
	"encoding/base64"
	"testing"
)

func TestNewSessionToken(t *testing.T) {
	token, hash, err := newSessionToken()
	if err != nil {
		t.Fatalf("newSessionToken: %v", err)
	}

	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil {
		t.Fatalf("token is not base64url: %v", err)
	}
	if len(raw) != sessionTokenBytes {
		t.Fatalf("token has %d random bytes, want %d", len(raw), sessionTokenBytes)
	}

	if !bytes.Equal(hash, hashToken(token)) {
		t.Fatal("returned hash does not match hashToken(token)")
	}
	if len(hash) != 32 {
		t.Fatalf("hash is %d bytes, want 32 (SHA-256)", len(hash))
	}
}

func TestNewSessionTokenIsUnique(t *testing.T) {
	a, _, err := newSessionToken()
	if err != nil {
		t.Fatal(err)
	}
	b, _, err := newSessionToken()
	if err != nil {
		t.Fatal(err)
	}

	if a == b {
		t.Fatal("two generated tokens are identical")
	}
}
