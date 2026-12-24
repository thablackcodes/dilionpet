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
		"puppies.html", "puppy.html", "puppy-card",
		"admin-puppies.html", "admin-puppy-form.html",
		"product-grid.html", "cart-panel.html", "toast.html", "cart-badge.html",
		"cart-feedback.html", "rating-widget", "stores.html", "store.html", "404.html",
		"admin-login.html", "admin-dashboard.html", "admin-products.html",
		"admin-product-form.html", "admin-orders.html", "admin-order.html",
		"admin-categories.html", "admin-category-form.html",
		"admin-pagination-products", "admin-pagination-orders",
		"admin-shell-start", "admin-nav", "admin-shell-end",
		"nav", "footer", "head", "close", "shop-groups", "social-icon",
	} {
		if tmpl.Lookup(name) == nil {
			t.Fatalf("missing template %s", name)
		}
	}
}
