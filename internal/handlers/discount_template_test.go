package handlers_test

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pipthablack/dilionpet/internal/handlers"
	"github.com/pipthablack/dilionpet/internal/models"
)

func TestProductCardShowsDiscount(t *testing.T) {
	tmpl, err := handlers.LoadTemplates(filepath.Join("..", "..", "web", "templates"))
	if err != nil {
		t.Fatal(err)
	}
	p := models.Product{
		ID:              "test-product",
		Name:            "Test Kibble",
		Price:           2000,
		DiscountPercent: 15,
		Quantity:        5,
		InStock:         true,
		ProductStatus:   models.StatusAvailable,
	}
	var buf bytes.Buffer
	if err := tmpl.ExecuteTemplate(&buf, "product-card", p); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	for _, want := range []string{"−15%", `class="price-was"`, "₦1,700", `data-price="1700"`} {
		if !strings.Contains(out, want) {
			t.Errorf("product card missing %q:\n%s", want, out)
		}
	}
}
