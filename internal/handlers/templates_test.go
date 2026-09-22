package handlers_test

import (
	"path/filepath"
	"testing"

	"github.com/pipthablack/dilionpet/internal/handlers"
)

func TestLoadTemplates(t *testing.T) {
	dir := filepath.Join("..", "..", "web", "templates")
	tmpl, err := handlers.LoadTemplates(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{
		"home.html", "shop.html", "about.html", "product.html",
		"cart.html", "checkout.html", "order.html", "orders.html", "testimonials.html",
		"product-grid.html", "cart-panel.html", "toast.html", "cart-badge.html",
		"cart-feedback.html", "rating-widget",
		"nav", "footer", "head", "close",
	} {
		if tmpl.Lookup(name) == nil {
			t.Fatalf("missing template %s", name)
		}
	}
}
