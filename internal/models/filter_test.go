package models

import "testing"

func TestActiveFilterCount(t *testing.T) {
	min := 0.5
	cases := []struct {
		f    ProductFilter
		want int
	}{
		{ProductFilter{}, 0},
		{ProductFilter{Availability: "in_stock"}, 1},
		{ProductFilter{MinWeightKg: &min}, 1},
		{ProductFilter{Availability: "out_of_stock", MaxWeightKg: &min}, 2},
	}
	for _, c := range cases {
		if got := c.f.ActiveFilterCount(); got != c.want {
			t.Errorf("ActiveFilterCount(%+v) = %d, want %d", c.f, got, c.want)
		}
	}
}
