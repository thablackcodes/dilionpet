package handlers

import (
	"testing"
	"time"
)

func TestOrderHubDelivers(t *testing.T) {
	hub := NewOrderHub()
	notes, cancel := hub.Subscribe()
	defer cancel()

	hub.Publish(orderNote{Reference: "DP-TEST", Name: "Ada", Total: 12000})

	select {
	case got := <-notes:
		if got.Reference != "DP-TEST" || got.Name != "Ada" {
			t.Fatalf("got %+v", got)
		}
	case <-time.After(time.Second):
		t.Fatal("order was not delivered")
	}
}
