package pagination

import (
	"net/url"
	"testing"
)

func TestParseDefaultsAndValidValues(t *testing.T) {
	page := Parse(url.Values{}, "per_page", 15, 48)
	if page.Number != 1 || page.Limit != 15 {
		t.Fatalf("Parse(empty) = %+v, want page 1 limit 15", page)
	}

	page = Parse(url.Values{"page": {"3"}, "per_page": {"24"}}, "per_page", 15, 48)
	if page.Number != 3 || page.Limit != 24 {
		t.Fatalf("Parse(valid) = %+v, want page 3 limit 24", page)
	}
}

func TestParseInvalidAndCappedValues(t *testing.T) {
	page := Parse(url.Values{"page": {"bad"}, "per_page": {"0"}}, "per_page", 15, 48)
	if page.Number != 1 || page.Limit != 15 {
		t.Fatalf("Parse(invalid) = %+v, want page 1 limit 15", page)
	}

	page = Parse(url.Values{"page": {"-2"}, "per_page": {"100"}}, "per_page", 15, 48)
	if page.Number != 1 || page.Limit != 48 {
		t.Fatalf("Parse(capped) = %+v, want page 1 limit 48", page)
	}
}

func TestOffsetTotalPagesAndClamp(t *testing.T) {
	page := Page{Number: 3, Limit: 12}
	if got := page.Offset(); got != 24 {
		t.Fatalf("Offset() = %d, want 24", got)
	}
	if got := page.TotalPages(25); got != 3 {
		t.Fatalf("TotalPages(25) = %d, want 3", got)
	}
	if got := (Page{Number: 9, Limit: 12}).Clamp(25).Number; got != 3 {
		t.Fatalf("Clamp(25).Number = %d, want 3", got)
	}
	if got := (Page{Number: 9, Limit: 12}).Clamp(0).Number; got != 1 {
		t.Fatalf("Clamp(0).Number = %d, want 1", got)
	}
}
