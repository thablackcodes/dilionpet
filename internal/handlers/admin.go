package handlers

import (
	"context"
	"fmt"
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
	Title         string
	Active        string
	Flash         string
	Error         string
	Products      []models.Product
	Product       *models.Product
	Orders        []models.Order
	Order         *models.Order
	Filter        models.ProductFilter
	OrderFilter   services.AdminOrderFilter
	Categories    []models.PetCategory
	Statuses      []models.ProductStatus
	OrderStatuses []models.OrderStatus
	PayStatuses   []models.PaymentStatus
	Total         int
	TotalPages    int
	Page          int
	Stats         adminStats
	FormEmail     string
	Contact       models.ContactInfo
}

type dayBar struct {
	Label string
	Title string
	Count int
	Pct   int
}

type mixBar struct {
	Label string
	Count int
	Pct   int
}

type adminStats struct {
	Products      int
	LowStock      int
	PendingOrders int
	UnpaidOrders  int
	PaidOrders    int
	PaidRevenue   float64
	Days          []dayBar
	OrderMix      []mixBar
	PayMix        []mixBar
	LowItems      []services.StockRow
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
	if h.LoginLimit != nil && !h.LoginLimit.Allow(middleware.ClientIP(r)) {
		h.adminRender(w, r, "admin-login.html", adminData{
			Title:     "Admin login — DPK Petstore",
			Error:     "Too many sign-in attempts. Wait a few minutes and try again.",
			FormEmail: email,
		})
		return
	}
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
	ctx := r.Context()
	products, _ := h.Products.Count(ctx)
	low, _ := h.Products.CountLowStock(ctx, 5)
	lowItems, err := h.Products.LowStockList(ctx, 5, 6)
	if err != nil {
		h.Logger.Error("admin low stock", "err", err)
		lowItems = nil
	}
	pending, _ := h.Orders.CountByStatus(ctx, models.OrderPending)
	accepted, _ := h.Orders.CountByStatus(ctx, models.OrderAccepted)
	transit, _ := h.Orders.CountByStatus(ctx, models.OrderInTransit)
	delivered, _ := h.Orders.CountByStatus(ctx, models.OrderDelivered)
	unpaid, _ := h.Orders.CountByPayment(ctx, models.PaymentUnpaid)
	paid, revenue, err := h.Orders.PaidSummary(ctx)
	if err != nil {
		h.Logger.Error("admin paid summary", "err", err)
		paid, revenue = 0, 0
	}
	refunded, _ := h.Orders.CountByPayment(ctx, models.PaymentRefunded)
	days, err := h.Orders.OrdersLastDays(ctx, 14)
	if err != nil {
		h.Logger.Error("admin order days", "err", err)
		days = nil
	}
	recent, err := h.Orders.Recent(ctx, 8)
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
			PaidOrders:    paid,
			PaidRevenue:   revenue,
			Days:          dayBars(days),
			OrderMix: mixBars([]mixBar{
				{Label: "Pending", Count: pending},
				{Label: "Accepted", Count: accepted},
				{Label: "In transit", Count: transit},
				{Label: "Delivered", Count: delivered},
			}),
			PayMix: mixBars([]mixBar{
				{Label: "Unpaid", Count: unpaid},
				{Label: "Paid", Count: paid},
				{Label: "Refunded", Count: refunded},
			}),
			LowItems: lowItems,
		},
	})
}

func dayBars(days []services.DayCount) []dayBar {
	max := 1
	for _, d := range days {
		if d.Count > max {
			max = d.Count
		}
	}
	out := make([]dayBar, 0, len(days))
	for _, d := range days {
		pct := 0
		if d.Count > 0 {
			pct = d.Count * 100 / max
			if pct < 8 {
				pct = 8
			}
		}
		out = append(out, dayBar{
			Label: d.Day.Format("Mon"),
			Title: d.Day.Format("2 Jan"),
			Count: d.Count,
			Pct:   pct,
		})
	}
	return out
}

func mixBars(rows []mixBar) []mixBar {
	total := 0
	for _, row := range rows {
		total += row.Count
	}
	for i := range rows {
		if total > 0 {
			rows[i].Pct = rows[i].Count * 100 / total
		}
	}
	return rows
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
	data := adminData{
		Title:      "Products — Admin",
		Active:     "products",
		Products:   products,
		Filter:     f,
		Total:      total,
		TotalPages: pages,
		Page:       f.Page,
		Flash:      r.URL.Query().Get("flash"),
	}
	if h.isHTMX(r) {
		h.adminRender(w, r, "admin-products-body.html", data)
		return
	}
	h.adminRender(w, r, "admin-products.html", data)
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
			Error:   productSaveError(err),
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
	images, err := h.Products.Images(r.Context(), id)
	if err != nil {
		h.Logger.Error("admin product images", "err", err)
	} else {
		p.Images = images
	}
	packs, err := h.Products.Packs(r.Context(), id)
	if err != nil {
		h.Logger.Error("admin product packs", "err", err)
	} else {
		p.Packs = packs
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
		h.adminRender(w, r, "admin-product-form.html", adminData{
			Title:   "Edit product — Admin",
			Active:  "products",
			Product: h.productFormSnapshot(r.Context(), id, in),
			Error:   errMsg,
		})
		return
	}
	p, err := h.Products.Update(r.Context(), id, in)
	if err != nil {
		h.adminRender(w, r, "admin-product-form.html", adminData{
			Title:   "Edit product — Admin",
			Active:  "products",
			Product: h.productFormSnapshot(r.Context(), id, in),
			Error:   productSaveError(err),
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

func productSaveError(err error) string {
	msg := err.Error()
	lower := strings.ToLower(msg)
	for _, s := range []string{"broken pipe", "connection reset", "conn closed", "unexpected eof", "connection refused", "i/o timeout", "closed pool"} {
		if strings.Contains(lower, s) {
			return "The connection to the database dropped while saving. Please try again."
		}
	}
	return msg
}

func parseProductForm(h *Handlers, r *http.Request) (services.ProductInput, string) {
	if err := r.ParseMultipartForm(10 * maxUploadBytes); err != nil {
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

	// Kept existing photos come in as hidden fields; new ones as files.
	var images []services.ProductImageInput
	for _, id := range r.Form["keep_image"] {
		id = strings.TrimSpace(id)
		if id != "" {
			images = append(images, services.ProductImageInput{ExistingID: id})
		}
	}
	if r.MultipartForm != nil {
		for _, fh := range r.MultipartForm.File["images"] {
			saved, upErr := h.saveProductImage(fh)
			if upErr != nil {
				return services.ProductInput{}, upErr.Error()
			}
			images = append(images, services.ProductImageInput{Data: saved.Data, MIME: saved.MIME, URL: saved.URL})
		}
	}
	if len(images) > services.MaxProductImages {
		return services.ProductInput{}, fmt.Sprintf("you can add up to %d photos", services.MaxProductImages)
	}

	var packs []services.ProductPackInput
	for _, cans := range []int{3, 6, 12} {
		raw := strings.TrimSpace(r.FormValue(fmt.Sprintf("pack_price_%d", cans)))
		if raw == "" {
			continue
		}
		price, perr := strconv.ParseFloat(raw, 64)
		if perr != nil {
			return services.ProductInput{}, fmt.Sprintf("price for the %d-can pack must be a number", cans)
		}
		if price < 0 {
			return services.ProductInput{}, fmt.Sprintf("price for the %d-can pack must be ≥ 0", cans)
		}
		packs = append(packs, services.ProductPackInput{Cans: cans, Price: price})
	}

	in := services.ProductInput{
		Name:          strings.TrimSpace(r.FormValue("name")),
		Description:   strings.TrimSpace(r.FormValue("description")),
		Price:         price,
		Quantity:      qty,
		Category:      models.PetCategory(r.FormValue("category")),
		PerKg:         r.FormValue("per_kg") == "1" || r.FormValue("per_kg") == "on",
		Images:        images,
		Packs:         packs,
		Featured:      r.FormValue("featured") == "1" || r.FormValue("featured") == "on",
		ProductStatus: models.ProductStatus(r.FormValue("status")),
	}
	if in.ProductStatus == "" {
		in.ProductStatus = models.StatusAvailable
	}
	return in, ""
}

func productFromInput(in services.ProductInput) *models.Product {
	p := &models.Product{
		Name:          in.Name,
		Description:   in.Description,
		Price:         in.Price,
		Quantity:      in.Quantity,
		Category:      in.Category,
		PerKg:         in.PerKg,
		Featured:      in.Featured,
		ProductStatus: in.ProductStatus,
	}
	for _, pk := range in.Packs {
		p.Packs = append(p.Packs, models.ProductPack{Cans: pk.Cans, Price: pk.Price})
	}
	return p
}

func (h *Handlers) productFormSnapshot(ctx context.Context, id string, in services.ProductInput) *models.Product {
	p := productFromInput(in)
	p.ID = id
	if cur, err := h.Products.GetByID(ctx, id); err == nil && cur != nil {
		if images, ierr := h.Products.Images(ctx, id); ierr == nil {
			p.Images = images
		}
	}
	return p
}
