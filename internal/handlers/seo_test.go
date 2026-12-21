package handlers

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCanonicalURLKeepsUsefulFilters(t *testing.T) {
	r := httptest.NewRequest("GET", "/shop?category=CANNED_FOOD&page=2&sort=price_asc&utm_source=newsletter&fbclid=abc", nil)
	got := canonicalURL("https://dilionpet.com.ng", r)
	want := "https://dilionpet.com.ng/shop?category=CANNED_FOOD&page=2"
	if got != want {
		t.Fatalf("canonical = %q, want %q", got, want)
	}
}

func TestCanonicalURLNoQuery(t *testing.T) {
	r := httptest.NewRequest("GET", "/about", nil)
	if got := canonicalURL("https://dilionpet.com.ng", r); got != "https://dilionpet.com.ng/about" {
		t.Fatalf("canonical = %q", got)
	}
}

func TestAbsoluteMediaURL(t *testing.T) {
	base := "https://dilionpet.com.ng"
	cases := map[string]string{
		"":                          "",
		"/media/products/abc":       base + "/media/products/abc",
		"media/products/abc":        base + "/media/products/abc",
		"https://cdn.example.com/x": "https://cdn.example.com/x",
	}
	for input, want := range cases {
		if got := absoluteMediaURL(base, input); got != want {
			t.Errorf("absoluteMediaURL(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestTruncateText(t *testing.T) {
	if got := truncateText("  wet   food\ncan  ", 160); got != "wet food can" {
		t.Fatalf("collapsed = %q", got)
	}
	long := strings.Repeat("good food ", 30)
	got := truncateText(long, 40)
	if len([]rune(got)) > 41 {
		t.Fatalf("truncated length = %d: %q", len([]rune(got)), got)
	}
	if !strings.HasSuffix(got, "…") {
		t.Fatalf("expected ellipsis, got %q", got)
	}
}
