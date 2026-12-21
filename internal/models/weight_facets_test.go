package models

import "testing"

func TestWeightFacetsRanges(t *testing.T) {
	facets := WeightFacets()
	want := []struct {
		label string
		min   float64
		max   float64
	}{
		{"Under 100 g", 0, 0.1},
		{"100 g – 500 g", 0.1, 0.5},
		{"500 g – 2 kg", 0.5, 2},
		{"2 – 5 kg", 2, 5},
		{"5 – 15 kg", 5, 15},
		{"15 kg & up", 15, 0},
	}
	if len(facets) != len(want) {
		t.Fatalf("got %d facets, want %d", len(facets), len(want))
	}
	for i, tc := range want {
		if facets[i].Label != tc.label || facets[i].Min != tc.min || facets[i].Max != tc.max {
			t.Errorf("facet %d = {%s %g %g}, want {%s %g %g}", i, facets[i].Label, facets[i].Min, facets[i].Max, tc.label, tc.min, tc.max)
		}
	}
}

func TestAvailabilityFacets(t *testing.T) {
	facets := AvailabilityFacets()
	want := []struct {
		label string
		value string
	}{
		{"In stock", "in_stock"},
		{"Out of stock", "out_of_stock"},
	}
	if len(facets) != len(want) {
		t.Fatalf("got %d facets, want %d", len(facets), len(want))
	}
	for i, tc := range want {
		if facets[i].Label != tc.label || facets[i].Value != tc.value {
			t.Errorf("facet %d = {%s %s}, want {%s %s}", i, facets[i].Label, facets[i].Value, tc.label, tc.value)
		}
	}
}
