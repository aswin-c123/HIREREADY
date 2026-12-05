package httpx

import (
	"testing"
	"time"
)

func TestLimiter(t *testing.T) {
	l := NewLimiter(2, time.Hour)
	if !l.Allow("a") || !l.Allow("a") {
		t.Fatal("first two hits should pass")
	}
	if l.Allow("a") {
		t.Fatal("third hit should be refused")
	}
	if !l.Allow("b") {
		t.Fatal("keys are independent")
	}
	l.Reset("a")
	if !l.Allow("a") {
		t.Fatal("reset clears the key")
	}
}
