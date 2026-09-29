package handlers

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/pipthablack/dilionpet/internal/config"
	"github.com/pipthablack/dilionpet/internal/middleware"
	"github.com/pipthablack/dilionpet/internal/models"
	"github.com/pipthablack/dilionpet/internal/services"
)

type adminCfgKey struct{}

func WithAdminConfig(cfg *config.Config) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx := context.WithValue(r.Context(), adminCfgKey{}, cfg)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func adminCfg(r *http.Request) *config.Config {
	cfg, _ := r.Context().Value(adminCfgKey{}).(*config.Config)
	return cfg
}

type adminData struct {
	Title        string
	Active       string
	Flash        string
	Error        string
	Products     []models.Product
	Product      *models.Product
	Orders       []models.Order
	Order        *models.Order
	Filter       models.ProductFilter
	OrderFilter  services.AdminOrderFilter
	Categories   []models.PetCategory
	Statuses     []models.ProductStatus
	OrderStatuses []models.OrderStatus
	PayStatuses   []models.PaymentStatus
	Total        int
	TotalPages   int
	Page         int
	Stats        adminStats
	FormEmail    string
	Contact      models.ContactInfo
}

type adminStats struct {
	Products      int
	LowStock      int
	PendingOrders int
	UnpaidOrders  int
}

func (h *Handlers) adminRender(w http.ResponseWriter, r *http.Request, name string, data adminData) {
	data.Categories = models.AllCategories()
	data.Statuses = []models.ProductStatus{
		models.StatusAvailable, models.StatusOutOfStock, models.StatusSold,
	}
	data.OrderStatuses = []models.OrderStatus{
		models.OrderPending, models.OrderAccepted, models.OrderInTransit, models.OrderDelivered,
	}
	data.PayStatuses = []models.PaymentStatus{
		models.PaymentUnpaid, models.PaymentPaid, models.PaymentRefunded,
	}
	data.Contact = models.DefaultContact()

	tmpl := h.Tmpl
	if h.Reload && h.TmplDir != "" {
		fresh, err := LoadTemplates(h.TmplDir)
		if err != nil {
			h.Logger.Error("template reload", "err", err)
			http.Error(w, "template error", http.StatusInternalServerError)
			return
		}
		tmpl = fresh
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := tmpl.ExecuteTemplate(w, name, data); err != nil {
		h.Logger.Error("admin template", "name", name, "err", err)
		http.Error(w, "template error", http.StatusInternalServerError)
	}
}

func (h *Handlers) AdminLoginPage(w http.ResponseWriter, r *http.Request) {
	if middleware.IsAdmin(h.Sessions, r) {
		http.Redirect(w, r, "/admin", http.StatusSeeOther)
		return
	}
	h.adminRender(w, r, "admin-login.html", adminData{Title: "Admin login — DPK Petstore"})
}

func (h *Handlers) AdminLogin(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	email := strings.TrimSpace(r.FormValue("email"))
	pass := r.FormValue("password")
	cfg := adminCfg(r)
	if cfg == nil || !cfg.CheckAdmin(email, pass) {
		h.adminRender(w, r, "admin-login.html", adminData{
			Title:     "Admin login — DPK Petstore",
			Error:     "Wrong email or password.",
			FormEmail: email,
		})
		return
	}
	middleware.SetAdmin(h.Sessions, r, true)
	http.Redirect(w, r, "/admin", http.StatusSeeOther)
}

func (h *Handlers) AdminLogout(w http.ResponseWriter, r *http.Request) {
	middleware.SetAdmin(h.Sessions, r, false)
	http.Redirect(w, r, "/admin/login", http.StatusSeeOther)
}

func (h *Handlers) AdminDashboard(w http.ResponseWriter, r *http.Request) {
	products, _ := h.Products.Count(r.Context())
	low, _ := h.Products.CountLowStock(r.Context(), 5)
	pending, _ := h.Orders.CountByStatus(r.Context(), models.OrderPending)
	unpaid, _ := h.Orders.CountByPayment(r.Context(), models.PaymentUnpaid)
	recent, err := h.Orders.Recent(r.Context(), 10)
	if err != nil {
		h.Logger.Error("admin recent orders", "err", err)
		http.Error(w, "something went wrong", http.StatusInternalServerError)
		return
	}
	h.adminRender(w, r, "admin-dashboard.html", adminData{
		Title:  "Admin — DPK Petstore",
		Active: "dash",
		Orders: recent,
		Stats: adminStats{
			Products:      products,
			LowStock:      low,
			PendingOrders: pending,
			UnpaidOrders:  unpaid,
		},
	})
}

func (h *Handlers) AdminProducts(w http.ResponseWriter, r *http.Request) {
	f := parseFilter(r)
	f.PerPage = 12
	products, total, err := h.Products.List(r.Context(), f)
	if err != nil {
		h.Logger.Error("admin products", "err", err)
		http.Error(w, "something went wrong", http.StatusInternalServerError)
		return
	}
	pages := (total + f.PerPage - 1) / f.PerPage
	if pages < 1 {
		pages = 1
	}
	if f.Page > pages {
		f.Page = pages
		products, total, err = h.Products.List(r.Context(), f)
		if err != nil {
			h.Logger.Error("admin products", "err", err)
			http.Error(w, "something went wrong", http.StatusInternalServerError)
			return
		}
	}
	h.adminRender(w, r, "admin-products.html", adminData{
		Title:      "Products — Admin",
		Active:     "products",
		Products:   products,
		Filter:     f,
		Total:      total,
		TotalPages: pages,
		Page:       f.Page,
		Flash:      r.URL.Query().Get("flash"),
	})
}

func (h *Handlers) AdminProductNew(w http.ResponseWriter, r *http.Request) {
	h.adminRender(w, r, "admin-product-form.html", adminData{
		Title:  "New product — Admin",
		Active: "products",
		Product: &models.Product{
			ProductStatus: models.StatusAvailable,
			Quantity:      1,
			Category:      models.CategoryFood,
		},
	})
}

func (h *Handlers) AdminProductCreate(w http.ResponseWriter, r *http.Request) {
	in, errMsg := parseProductForm(h, r)
	if errMsg != "" {
		h.adminRender(w, r, "admin-product-form.html", adminData{
			Title:   "New product — Admin",
			Active:  "products",
			Product: productFromInput(in),
			Error:   errMsg,
		})
		return
	}
	p, err := h.Products.Create(r.Context(), in)
	if err != nil {
		h.adminRender(w, r, "admin-product-form.html", adminData{
			Title:   "New product — Admin",
			Active:  "products",
			Product: productFromInput(in),
			Error:   err.Error(),
		})
		return
	}
	http.Redirect(w, r, "/admin/products?flash="+url.QueryEscape("Created "+p.Name), http.StatusSeeOther)
}

func (h *Handlers) AdminProductEdit(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	p, err := h.Products.GetByID(r.Context(), id)
	if err != nil || p == nil {
		http.NotFound(w, r)
		return
	}
	h.adminRender(w, r, "admin-product-form.html", adminData{
		Title:   "Edit product — Admin",
		Active:  "products",
		Product: p,
	})
}

func (h *Handlers) AdminProductUpdate(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	in, errMsg := parseProductForm(h, r)
	if errMsg != "" {
		p := productFromInput(in)
		p.ID = id
		h.adminRender(w, r, "admin-product-form.html", adminData{
			Title:   "Edit product — Admin",
			Active:  "products",
			Product: p,
			Error:   errMsg,
		})
		return
	}
	p, err := h.Products.Update(r.Context(), id, in)
	if err != nil {
		prod := productFromInput(in)
		prod.ID = id
		h.adminRender(w, r, "admin-product-form.html", adminData{
			Title:   "Edit product — Admin",
			Active:  "products",
			Product: prod,
			Error:   err.Error(),
		})
		return
	}
	if p == nil {
		http.NotFound(w, r)
		return
	}
	http.Redirect(w, r, "/admin/products?flash="+url.QueryEscape("Updated "+p.Name), http.StatusSeeOther)
}

func (h *Handlers) AdminProductDelete(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	err := h.Products.Delete(r.Context(), id)
	if err == services.ErrProductInOrders {
		http.Redirect(w, r, "/admin/products?flash="+url.QueryEscape("Can’t delete — product is on past orders. Mark it out of stock instead."), http.StatusSeeOther)
		return
	}
	if err != nil {
		h.Logger.Error("admin delete product", "err", err)
		http.Redirect(w, r, "/admin/products?flash="+url.QueryEscape("Delete failed."), http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, "/admin/products?flash="+url.QueryEscape("Product deleted."), http.StatusSeeOther)
}

func (h *Handlers) AdminOrders(w http.ResponseWriter, r *http.Request) {
	f := services.AdminOrderFilter{
		Status:  r.URL.Query().Get("status"),
		Payment: r.URL.Query().Get("payment"),
		Search:  strings.TrimSpace(r.URL.Query().Get("q")),
		Page:    1,
		PerPage: 12,
	}
	if p, err := strconv.Atoi(r.URL.Query().Get("page")); err == nil && p > 0 {
		f.Page = p
	}
	orders, total, err := h.Orders.AdminList(r.Context(), f)
	if err != nil {
		h.Logger.Error("admin orders", "err", err)
		http.Error(w, "something went wrong", http.StatusInternalServerError)
		return
	}
	pages := (total + f.PerPage - 1) / f.PerPage
	if pages < 1 {
		pages = 1
	}
	if f.Page > pages {
		f.Page = pages
		orders, total, err = h.Orders.AdminList(r.Context(), f)
		if err != nil {
			h.Logger.Error("admin orders", "err", err)
			http.Error(w, "something went wrong", http.StatusInternalServerError)
			return
		}
	}
	h.adminRender(w, r, "admin-orders.html", adminData{
		Title:       "Orders — Admin",
		Active:      "orders",
		Orders:      orders,
		OrderFilter: f,
		Total:       total,
		TotalPages:  pages,
		Page:        f.Page,
		Flash:       r.URL.Query().Get("flash"),
	})
}

func (h *Handlers) AdminOrderDetail(w http.ResponseWriter, r *http.Request) {
	ref := chi.URLParam(r, "ref")
	o, err := h.Orders.GetByKey(r.Context(), ref)
	if err != nil || o == nil {
		http.NotFound(w, r)
		return
	}
	h.adminRender(w, r, "admin-order.html", adminData{
		Title:  o.Reference + " — Admin",
		Active: "orders",
		Order:  o,
		Flash:  r.URL.Query().Get("flash"),
	})
}

func (h *Handlers) AdminOrderStatus(w http.ResponseWriter, r *http.Request) {
	ref := chi.URLParam(r, "ref")
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	status := models.OrderStatus(r.FormValue("status"))
	o, err := h.Orders.UpdateStatus(r.Context(), ref, status)
	if err != nil || o == nil {
		http.Redirect(w, r, "/admin/orders/"+url.PathEscape(ref)+"?flash="+url.QueryEscape("Could not update status."), http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, "/admin/orders/"+url.PathEscape(o.Reference)+"?flash="+url.QueryEscape("Status → "+string(o.Status)), http.StatusSeeOther)
}

func (h *Handlers) AdminOrderPayment(w http.ResponseWriter, r *http.Request) {
	ref := chi.URLParam(r, "ref")
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	pay := models.PaymentStatus(r.FormValue("payment"))
	o, err := h.Orders.UpdatePayment(r.Context(), ref, pay)
	if err != nil || o == nil {
		http.Redirect(w, r, "/admin/orders/"+url.PathEscape(ref)+"?flash="+url.QueryEscape("Could not update payment."), http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, "/admin/orders/"+url.PathEscape(o.Reference)+"?flash="+url.QueryEscape("Payment → "+string(o.PaymentStatus)), http.StatusSeeOther)
}

func parseProductForm(h *Handlers, r *http.Request) (services.ProductInput, string) {
	if err := r.ParseMultipartForm(maxUploadBytes); err != nil {
		// fall back for non-multipart
		if err2 := r.ParseForm(); err2 != nil {
			return services.ProductInput{}, "bad form"
		}
	}
	price, err := strconv.ParseFloat(strings.TrimSpace(r.FormValue("price")), 64)
	if err != nil {
		return services.ProductInput{}, "price must be a number"
	}
	qty, err := strconv.Atoi(strings.TrimSpace(r.FormValue("quantity")))
	if err != nil {
		return services.ProductInput{}, "quantity must be a whole number"
	}
	imageURL := strings.TrimSpace(r.FormValue("existing_image"))
	if file, hdr, err := r.FormFile("image"); err == nil {
		_ = file.Close()
		url, upErr := h.saveProductImage(hdr)
		if upErr != nil {
			return services.ProductInput{}, upErr.Error()
		}
		if url != "" {
			imageURL = url
		}
	}
	in := services.ProductInput{
		Name:          strings.TrimSpace(r.FormValue("name")),
		Description:   strings.TrimSpace(r.FormValue("description")),
		Price:         price,
		Quantity:      qty,
		Category:      models.PetCategory(r.FormValue("category")),
		ImageURL:      imageURL,
		Featured:      r.FormValue("featured") == "1" || r.FormValue("featured") == "on",
		ProductStatus: models.ProductStatus(r.FormValue("status")),
	}
	if in.ProductStatus == "" {
		in.ProductStatus = models.StatusAvailable
	}
	if in.ImageURL == "" {
		return in, "add a product photo"
	}
	return in, ""
}

func productFromInput(in services.ProductInput) *models.Product {
	return &models.Product{
		Name:          in.Name,
		Description:   in.Description,
		Price:         in.Price,
		Quantity:      in.Quantity,
		Category:      in.Category,
		ImageURL:      in.ImageURL,
		Featured:      in.Featured,
		ProductStatus: in.ProductStatus,
	}
}
