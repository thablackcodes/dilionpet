package models

import "testing"

func TestResolveCategoryOptionsUsesBuiltinDefaults(t *testing.T) {
	opts := ResolveCategoryOptions(CategoryFood, nil)
	if !opts.Weights || opts.Sizes || opts.Colors {
		t.Fatalf("FOOD defaults = %+v, want weights only", opts)
	}
	if !ResolveCategoryOptions(CategoryCannedFood, nil).Flavors {
		t.Fatal("canned food should offer flavours by default")
	}
	if !ResolveCategoryOptions(CategoryCages, nil).RequiresSizes {
		t.Fatal("cages should require a size by default")
	}
}

func TestResolveCategoryOptionsOverride(t *testing.T) {
	stored := map[string]CategoryOptions{
		string(CategoryFood): {Sizes: true, Colors: true},
	}
	opts := ResolveCategoryOptions(CategoryFood, stored)
	if !opts.Sizes || !opts.Colors {
		t.Fatalf("stored flags not applied: %+v", opts)
	}
	if opts.Weights {
		t.Fatal("overridden FOOD should lose weights when the row says so")
	}
}

func TestResolveCategoryOptionsCustomCategory(t *testing.T) {
	custom := PetCategory("BIRD_CAGES")
	opts := ResolveCategoryOptions(custom, nil)
	if opts.Sizes || opts.Colors || opts.Weights || opts.Cans || opts.Flavors || opts.Volume {
		t.Fatalf("custom category should start empty: %+v", opts)
	}
	stored := map[string]CategoryOptions{
		string(custom): {Sizes: true, Colors: true},
	}
	opts = ResolveCategoryOptions(custom, stored)
	if !opts.Sizes || !opts.Colors {
		t.Fatalf("custom flags not applied: %+v", opts)
	}
	if opts.RequiresSizes {
		t.Fatal("custom categories must not force a size")
	}
	if !opts.AccessorySizing {
		t.Fatal("custom categories should use optional size wording")
	}
}

func TestSafeChoiceLabelRejectsMarkup(t *testing.T) {
	if _, err := SafeChoiceLabel(`<script>alert(1)</script>`, 40); err == "" {
		t.Fatal("expected script tag to be rejected")
	}
	if _, err := SafeChoiceLabel("javascript:alert(1)", 40); err == "" {
		t.Fatal("expected javascript URL to be rejected")
	}
	got, err := SafeChoiceLabel("  Rose gold ", 40)
	if err != "" || got != "Rose gold" {
		t.Fatalf("got %q %q", got, err)
	}
}

func TestSafeShopTextRejectsMarkup(t *testing.T) {
	if _, err := SafeShopText(`Cute <script>alert(1)</script> bed`, 120, false); err == "" {
		t.Fatal("expected product name markup to be rejected")
	}
	got, err := SafeShopText("  Soft crate  ", 120, false)
	if err != "" || got != "Soft crate" {
		t.Fatalf("got %q %q", got, err)
	}
}

func TestNormalizeExtraName(t *testing.T) {
	name, err := NormalizeExtraName("  Material ")
	if err != "" || name != "Material" {
		t.Fatalf("got %q %q", name, err)
	}
	if _, err := NormalizeExtraName("Colour"); err == "" {
		t.Fatal("expected reserved colour name")
	}
}

func TestStoredDropsDerivedFlags(t *testing.T) {
	opts := CategoryOptions{Sizes: true, RequiresSizes: true, AccessorySizing: true}
	stored := opts.Stored()
	if stored.RequiresSizes || stored.AccessorySizing {
		t.Fatalf("stored options kept derived flags: %+v", stored)
	}
	if !stored.Sizes {
		t.Fatal("stored options lost a real flag")
	}
}

func TestProductWeightDisplayLabel(t *testing.T) {
	kg := ProductWeight{Kg: 2.5}
	if kg.DisplayLabel() != "2.5 kg" || kg.SoldAsBag() {
		t.Fatalf("kg option = %+v", kg)
	}
	bag := ProductWeight{Kg: 2, Label: "1 bag"}
	if bag.DisplayLabel() != "1 bag" || bag.BagPreset() != "1 bag" {
		t.Fatalf("1 bag option = %+v preset %q", bag, bag.BagPreset())
	}
	custom := ProductWeight{Kg: 1, Label: "2 bags"}
	if custom.BagPreset() != "__custom__" {
		t.Fatalf("custom preset = %q", custom.BagPreset())
	}
}

func TestBagStockUnits(t *testing.T) {
	cases := map[string]float64{
		"1 bag": 1, "Half bag": 0.5, "Quarter bag": 0.25, "2 bags": 2, "Family pack": 1,
	}
	for label, want := range cases {
		if got := BagStockUnits(label); got != want {
			t.Fatalf("%q = %g, want %g", label, got, want)
		}
	}
}

func TestProductVolumeDisplayLabel(t *testing.T) {
	if (ProductVolume{ML: 10}).DisplayLabel() != "10 ml" {
		t.Fatal("expected 10 ml")
	}
}

func TestOrderItemDisplayWeight(t *testing.T) {
	if (OrderItem{WeightKg: 15}).DisplayWeight() != "15 kg" {
		t.Fatal("kg fallback")
	}
	if (OrderItem{WeightKg: 2, WeightLabel: "Half bag"}).DisplayWeight() != "Half bag" {
		t.Fatal("stored bag name")
	}
}

func TestPackUnitByCategory(t *testing.T) {
	if CategoryCannedFood.PackUnit() != "can" || CategoryCatCannedFood.PackUnitPlural() != "cans" {
		t.Fatal("canned food should keep can wording")
	}
	if CategoryFood.PackUnit() != "piece" || PetCategory("TABLET").PackUnitPlural() != "pieces" {
		t.Fatal("other categories should use piece wording")
	}
	product := Product{Category: PetCategory("TABLET")}
	if product.PackUnit() != "piece" || product.PackUnitPlural() != "pieces" {
		t.Fatalf("product pack unit = %q / %q", product.PackUnit(), product.PackUnitPlural())
	}
}

func TestOrderItemDisplayPack(t *testing.T) {
	tablet := OrderItem{PackCans: 10, Product: &Product{Category: PetCategory("TABLET")}}
	if tablet.DisplayPack() != "10-piece pack" {
		t.Fatalf("tablet pack = %q", tablet.DisplayPack())
	}
	cans := OrderItem{PackCans: 6, Product: &Product{Category: CategoryCannedFood}}
	if cans.DisplayPack() != "6-can pack" {
		t.Fatalf("canned pack = %q", cans.DisplayPack())
	}
	if (OrderItem{PackCans: 6}).DisplayPack() != "6-pack" {
		t.Fatal("missing product should fall back to a generic pack name")
	}
	if (OrderItem{}).DisplayPack() != "" {
		t.Fatal("single units have no pack name")
	}
}

func TestProductWeightStockKg(t *testing.T) {
	plain := ProductWeight{Kg: 3}
	if got := plain.StockKg(15); got != 3 {
		t.Fatalf("3 kg portion = %g kg, want 3", got)
	}
	if got := plain.StockKg(0); got != 3 {
		t.Fatalf("without a bag size = %g kg, want 3", got)
	}
	if got := (ProductWeight{Label: "Half bag", Kg: 0.5}).StockKg(15); got != 7.5 {
		t.Fatalf("half of a 15 kg bag = %g kg, want 7.5", got)
	}
	if got := (ProductWeight{Label: "Half bag", Kg: 0.5}).StockKg(0); got != 0.5 {
		t.Fatalf("half bag without a bag size = %g, want 0.5", got)
	}
	if got := (ProductWeight{Label: "2 bags", Kg: 2}).StockKg(15); got != 30 {
		t.Fatalf("2 bags of 15 kg = %g kg, want 30", got)
	}
}

func TestProductStockSummary(t *testing.T) {
	cases := []struct {
		name    string
		product Product
		want    string
	}{
		{"dry food with bag size", Product{HasWeights: true, WeightStockKg: 1000, BagSizeKg: 15, Category: CategoryDryFood}, "1000 kg (66.67 bags)"},
		{"dry food without bag size", Product{HasWeights: true, WeightStockKg: 15, Category: CategoryDryFood}, "15 kg"},
		{"canned with pack size", Product{Category: CategoryCannedFood, Quantity: 48, PiecesPerPack: 12}, "48 pieces (4 packs)"},
		{"canned without pack size", Product{Category: CategoryCannedFood, Quantity: 48}, "48 pieces"},
		{"tablet pieces", Product{Category: PetCategory("TABLET"), HasPacks: true, Quantity: 40}, "40 pieces"},
		{"loose kg", Product{Category: CategoryFood, PerKg: true, Quantity: 5}, "5 kg"},
		{"plain count", Product{Quantity: 12}, "12"},
	}
	for _, tc := range cases {
		if got := tc.product.StockSummary(); got != tc.want {
			t.Errorf("%s: StockSummary() = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestCategoryOptionsLabels(t *testing.T) {
	labels := CategoryOptions{Cans: true, Extras: []string{"Material"}}.Labels()
	if len(labels) != 2 || labels[0] != "Pieces & packs" || labels[1] != "Material" {
		t.Fatalf("labels = %v", labels)
	}
}

func TestCategoryOptionsSizeCopy(t *testing.T) {
	standard := CategoryOptions{Sizes: true}
	if standard.SizeLegend() != "Product sizes" {
		t.Fatalf("standard legend = %q", standard.SizeLegend())
	}
	accessory := CategoryOptions{Sizes: true, AccessorySizing: true}
	if accessory.SizeLegend() != "Sizes (optional)" {
		t.Fatalf("accessory legend = %q", accessory.SizeLegend())
	}
}
