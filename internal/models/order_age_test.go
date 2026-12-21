package models

import (
	"testing"
	"time"
)

func TestOrderAgeLabel(t *testing.T) {
	now := time.Now()
	cases := []struct {
		ago  time.Duration
		want string
	}{
		{30 * time.Second, "just now"},
		{5 * time.Minute, "5m"},
		{2 * time.Hour, "2h"},
		{3*time.Hour + 20*time.Minute, "3h 20m"},
		{26 * time.Hour, "1d 2h"},
		{48 * time.Hour, "2d"},
	}
	for _, c := range cases {
		o := Order{PlacedAt: now.Add(-c.ago)}
		if got := o.AgeLabel(); got != c.want {
			t.Errorf("AgeLabel(%v) = %q, want %q", c.ago, got, c.want)
		}
	}
}

func TestIsStalePending(t *testing.T) {
	now := time.Now()
	if !(Order{Status: OrderPending, PlacedAt: now.Add(-25 * time.Hour)}).IsStalePending() {
		t.Error("25h-old pending order should be stale")
	}
	if (Order{Status: OrderPending, PlacedAt: now.Add(-time.Hour)}).IsStalePending() {
		t.Error("1h-old pending order should not be stale")
	}
	if (Order{Status: OrderAccepted, PlacedAt: now.Add(-25 * time.Hour)}).IsStalePending() {
		t.Error("accepted order should never be stale pending")
	}
}
