package auth

import (
	"testing"
	"time"
)

func TestTokens(t *testing.T) {
	secret, err := RandomToken()
	if err != nil {
		t.Fatal(err)
	}
	tokens := NewTokens(secret, time.Minute)
	signed, err := tokens.Issue(42)
	if err != nil {
		t.Fatal(err)
	}
	if id, err := tokens.Verify(signed); err != nil || id != 42 {
		t.Fatalf("verify: %d %v", id, err)
	}
	another, err := RandomToken()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := NewTokens(another, time.Minute).Verify(signed); err == nil {
		t.Fatal("accepted wrong signing key")
	}
	expired, err := NewTokens(secret, -time.Minute).Issue(42)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = tokens.Verify(expired); err == nil {
		t.Fatal("accepted expired token")
	}
	if hash, ok := RefreshHash(secret); !ok || len(hash) != 32 {
		t.Fatal("invalid refresh digest")
	}
	if _, ok := RefreshHash(secret + "="); ok {
		t.Fatal("accepted noncanonical token")
	}
}
