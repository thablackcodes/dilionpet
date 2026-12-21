package handlers

import (
	"testing"

	"github.com/pipthablack/dilionpet/internal/models"
)

func TestAnnotatePackValue(t *testing.T) {
	packs := []models.ProductPack{
		{Cans: 3, Price: 4500},   // ₦1,500 / can
		{Cans: 24, Price: 37200}, // ₦1,550 / can
		{Cans: 2, Price: 3300},   // ₦1,650 / can, no saving
	}
	annotatePackValue(packs, 1583)

	if packs[0].SavePercent != 5 {
		t.Errorf("3-pack save = %d, want 5", packs[0].SavePercent)
	}
	if !packs[0].BestValue {
		t.Error("3-pack should be marked best value")
	}
	if packs[1].SavePercent != 2 {
		t.Errorf("24-pack save = %d, want 2", packs[1].SavePercent)
	}
	if packs[1].BestValue {
		t.Error("24-pack is not the cheapest per unit")
	}
	if packs[2].SavePercent != 0 || packs[2].BestValue {
		t.Errorf("overpriced pack got save=%d best=%v, want 0 false", packs[2].SavePercent, packs[2].BestValue)
	}
}

func TestAnnotatePackValueWithoutUnitPrice(t *testing.T) {
	packs := []models.ProductPack{{Cans: 6, Price: 9000}}
	annotatePackValue(packs, 0)
	if packs[0].SavePercent != 0 || packs[0].BestValue {
		t.Errorf("got save=%d best=%v, want 0 false", packs[0].SavePercent, packs[0].BestValue)
	}
}
