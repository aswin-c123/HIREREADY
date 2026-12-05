package auth

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestPasswordRoundTrip(t *testing.T) {
	h, err := HashPassword("correct horse")
	if err != nil {
		t.Fatal(err)
	}
	if ok, _ := CheckPassword("correct horse", h); !ok {
		t.Fatal("expected match")
	}
	if ok, _ := CheckPassword("wrong", h); ok {
		t.Fatal("expected mismatch")
	}
}

func TestTokenRoundTrip(t *testing.T) {
	secret := []byte("0123456789abcdef0123456789abcdef")
	id := uuid.New()
	tok, _ := Mint(secret, id, time.Minute)
	got, err := Verify(secret, tok)
	if err != nil || got != id {
		t.Fatalf("got %v %v", got, err)
	}
	if _, err := Verify([]byte("another-secret-another-secret-xx"), tok); err == nil {
		t.Fatal("wrong secret must fail")
	}
	old, _ := Mint(secret, id, -time.Minute)
	if _, err := Verify(secret, old); err == nil {
		t.Fatal("expired token must fail")
	}
}
