package middleware

import (
	"testing"
	"time"
)

func TestLimiterSlidingWindow(t *testing.T) {
	lim := NewLimiter(3, time.Minute)
	start := time.Date(2026, 9, 29, 12, 0, 0, 0, time.UTC)

	for i := 0; i < 3; i++ {
		if !lim.AllowAt("1.2.3.4", start.Add(time.Duration(i)*time.Second)) {
			t.Fatalf("attempt %d should pass", i+1)
		}
	}
	if lim.AllowAt("1.2.3.4", start.Add(4*time.Second)) {
		t.Fatal("fourth attempt should be blocked")
	}
	if !lim.AllowAt("5.6.7.8", start.Add(4*time.Second)) {
		t.Fatal("a different visitor should still pass")
	}
	if !lim.AllowAt("1.2.3.4", start.Add(time.Minute+time.Second)) {
		t.Fatal("window should reopen after a minute")
	}
}

func TestNilLimiterAllows(t *testing.T) {
	var lim *Limiter
	if !lim.Allow("x") {
		t.Fatal("nil limiter should allow")
	}
}
