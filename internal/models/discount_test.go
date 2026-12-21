package models

import "testing"

func TestProductDiscount(t *testing.T) {
	p := Product{Price: 2000, DiscountPercent: 15}
	if !p.HasDiscount() {
		t.Fatal("expected product to have a discount")
	}
	if got, want := p.SalePrice(), 1700.0; got != want {
		t.Errorf("SalePrice = %v, want %v", got, want)
	}
	if got, want := p.Discounted(1000), 850.0; got != want {
		t.Errorf("Discounted(1000) = %v, want %v", got, want)
	}
}

func TestProductDiscountRoundsToNaira(t *testing.T) {
	p := Product{Price: 1583, DiscountPercent: 10}
	if got, want := p.SalePrice(), 1425.0; got != want { // 1424.7 rounds up
		t.Errorf("SalePrice = %v, want %v", got, want)
	}
}

func TestProductWithoutDiscount(t *testing.T) {
	p := Product{Price: 2000}
	if p.HasDiscount() {
		t.Error("expected no discount")
	}
	if got := p.SalePrice(); got != 2000 {
		t.Errorf("SalePrice = %v, want 2000", got)
	}
	if got := p.Discounted(500); got != 500 {
		t.Errorf("Discounted(500) = %v, want 500", got)
	}
}

func TestProductDiscountLeavesZeroPrice(t *testing.T) {
	p := Product{Price: 0, DiscountPercent: 50}
	if got := p.SalePrice(); got != 0 {
		t.Errorf("SalePrice = %v, want 0", got)
	}
}
