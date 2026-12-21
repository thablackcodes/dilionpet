package services

import (
	"testing"

	"github.com/pipthablack/dilionpet/internal/models"
)

func floatPtr(v float64) *float64 { return &v }

func TestWeightFacetMatches(t *testing.T) {
	cases := []struct {
		name string
		f    models.ProductFilter
		b    models.WeightFacet
		want bool
	}{
		{"under 100g inactive", models.ProductFilter{}, models.WeightFacet{Max: 0.1}, false},
		{"under 100g active", models.ProductFilter{MaxWeightKg: floatPtr(0.1)}, models.WeightFacet{Max: 0.1}, true},
		{"100g-500g inactive", models.ProductFilter{MaxWeightKg: floatPtr(0.5)}, models.WeightFacet{Min: 0.1, Max: 0.5}, false},
		{"100g-500g active", models.ProductFilter{MinWeightKg: floatPtr(0.1), MaxWeightKg: floatPtr(0.5)}, models.WeightFacet{Min: 0.1, Max: 0.5}, true},
		{"15kg+ inactive", models.ProductFilter{}, models.WeightFacet{Min: 15}, false},
		{"15kg+ active", models.ProductFilter{MinWeightKg: floatPtr(15)}, models.WeightFacet{Min: 15}, true},
	}
	for _, tc := range cases {
		if got := weightFacetMatches(tc.f, tc.b); got != tc.want {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
}
