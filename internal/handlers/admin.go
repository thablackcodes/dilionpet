package handlers

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/pipthablack/dilionpet/internal/config"
	"github.com/pipthablack/dilionpet/internal/middleware"
	"github.com/pipthablack/dilionpet/internal/models"
	"github.com/pipthablack/dilionpet/internal/pagination"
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
	Title               string
	Active              string
	Flash               string
	Error               string
	Products            []models.Product
	Product             *models.Product
	Puppies             []models.Puppy
	Puppy               *models.Puppy
	PuppiesBannerKicker string
	PuppiesBannerTitle  string
	PuppiesBannerEmph   string
	PuppiesBannerLede   string
	Orders              []models.Order
	Order               *models.Order
	Filter              models.ProductFilter
	OrderFilter         services.AdminOrderFilter
	Categories          []models.PetCategory
	CategoryChoices     []categoryChoice
	ShopGroups          []models.ShopGroup
	CategoryGroup       string
	CustomCategory      string
	// CatOptions are the resolved option flags for the selected category.
	CatOptions    models.CategoryOptions
	CatOptionsSet bool
	// Categories page data.
	CategoryList  []services.CustomCategory
	CategoryForm  *categoryFormData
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

type categoryChoice struct {
	Category models.PetCategory
	Options  models.CategoryOptions
	// Group is the shop section stored for a custom category, so the form can
	// prefill it instead of asking again.
	Group string
}

// categoryFormData backs the create/edit form on the admin Categories page.
type categoryFormData struct {
	Token   string
	Name    string
	Group   string
	Options models.CategoryOptions
	Editing bool
	Error   string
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
	categories := models.AllCategories()
	groups, err := h.Products.CategoryGroups(r.Context())
	if err != nil {
		h.Logger.Error("admin category groups", "err", err)
		groups = nil
	}
	if len(groups) > 0 {
		extra := make([]string, 0, len(groups))
		for category := range groups {
			extra = append(extra, category)
		}
		categories = models.CategoriesWithExtra(categories, extra)
	}
	data.Categories = categories
	options, err := h.Products.CategoryOptions(r.Context())
	if err != nil {
		h.Logger.Error("admin category options", "err", err)
		options = nil
	}
	data.CategoryChoices = make([]categoryChoice, 0, len(categories))
	for _, category := range categories {
		data.CategoryChoices = append(data.CategoryChoices, categoryChoice{
			Category: category,
			Options:  models.ResolveCategoryOptions(category, options),
			Group:    groups[string(category)],
		})
	}
	if data.Product != nil && !data.CatOptionsSet {
		data.CatOptions = models.ResolveCategoryOptions(data.Product.Category, options)
	}
	data.ShopGroups = models.ShopGroups()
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
	// Render fully before sending headers, so failures cannot masquerade as
	// successful searches with missing product rows.
	var rendered bytes.Buffer
	if err := tmpl.ExecuteTemplate(&rendered, name, data); err != nil {
		h.Logger.Error("admin template", "name", name, "err", err)
		http.Error(w, "Could not load this admin page. Please try again.", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if _, err := w.Write(rendered.Bytes()); err != nil {
		h.Logger.Error("admin response", "err", err)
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
	if err := h.Sessions.RenewToken(r.Context()); err != nil {
		h.Logger.Error("renew admin session", "err", err)
		http.Error(w, "could not start admin session", http.StatusInternalServerError)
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
	page := pagination.Page{Number: f.Page, Limit: f.PerPage}.Clamp(total)
	if page.Number != f.Page {
		f.Page = page.Number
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
		TotalPages: page.TotalPages(total),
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
			Title:          "New product — Admin",
			Active:         "products",
			Product:        productFromInput(in),
			CategoryGroup:  in.CategoryGroup,
			CustomCategory: customCategoryFor(in.Category),
			CatOptions:     in.Options,
			CatOptionsSet:  in.OptionsSet,
			Error:          errMsg,
		})
		return
	}
	p, err := h.Products.Create(r.Context(), in)
	if err != nil {
		h.adminRender(w, r, "admin-product-form.html", adminData{
			Title:          "New product — Admin",
			Active:         "products",
			Product:        productFromInput(in),
			CategoryGroup:  in.CategoryGroup,
			CustomCategory: customCategoryFor(in.Category),
			CatOptions:     in.Options,
			CatOptionsSet:  in.OptionsSet,
			Error:          productSaveError(err),
		})
		return
	}
	h.saveCategoryGroup(r, in)
	h.saveCategoryOptions(r, in)
	h.pingIndexNow(h.SiteURL + "/products/" + p.ID)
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
	weights, err := h.Products.Weights(r.Context(), id)
	if err != nil {
		h.Logger.Error("admin product weights", "err", err)
	} else {
		p.Weights = weights
	}
	// Legacy per-kg products used a toggle plus a price-per-kg. Show that as a
	// 1 kg option so the admin can add bigger sizes without losing the price.
	if p.PerKg && len(p.Weights) == 0 {
		p.Weights = []models.ProductWeight{{Kg: 1, Price: p.Price}}
		p.WeightStockKg = float64(p.Quantity)
	}
	h.adminRender(w, r, "admin-product-form.html", adminData{
		Title:          "Edit product — Admin",
		Active:         "products",
		Product:        p,
		CategoryGroup:  h.categoryGroupFor(r, p.Category),
		CustomCategory: customCategoryFor(p.Category),
	})
}

func (h *Handlers) AdminProductUpdate(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	in, errMsg := parseProductForm(h, r)
	if errMsg != "" {
		h.adminRender(w, r, "admin-product-form.html", adminData{
			Title:          "Edit product — Admin",
			Active:         "products",
			Product:        h.productFormSnapshot(r.Context(), id, in),
			CategoryGroup:  in.CategoryGroup,
			CustomCategory: customCategoryFor(in.Category),
			CatOptions:     in.Options,
			CatOptionsSet:  in.OptionsSet,
			Error:          errMsg,
		})
		return
	}
	p, err := h.Products.Update(r.Context(), id, in)
	if err != nil {
		h.adminRender(w, r, "admin-product-form.html", adminData{
			Title:          "Edit product — Admin",
			Active:         "products",
			Product:        h.productFormSnapshot(r.Context(), id, in),
			CategoryGroup:  in.CategoryGroup,
			CustomCategory: customCategoryFor(in.Category),
			CatOptions:     in.Options,
			CatOptionsSet:  in.OptionsSet,
			Error:          productSaveError(err),
		})
		return
	}
	if p == nil {
		http.NotFound(w, r)
		return
	}
	h.saveCategoryGroup(r, in)
	h.saveCategoryOptions(r, in)
	h.pingIndexNow(h.SiteURL + "/products/" + p.ID)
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
	h.pingIndexNow(h.SiteURL + "/products/" + id)
	http.Redirect(w, r, "/admin/products?flash="+url.QueryEscape("Product deleted."), http.StatusSeeOther)
}

func (h *Handlers) AdminCategories(w http.ResponseWriter, r *http.Request) {
	cats, err := h.Products.CustomCategories(r.Context())
	if err != nil {
		h.Logger.Error("admin categories", "err", err)
		http.Error(w, "something went wrong", http.StatusInternalServerError)
		return
	}
	h.adminRender(w, r, "admin-categories.html", adminData{
		Title:        "Categories — Admin",
		Active:       "categories",
		CategoryList: cats,
		Flash:        r.URL.Query().Get("flash"),
	})
}

func (h *Handlers) AdminCategoryNew(w http.ResponseWriter, r *http.Request) {
	h.adminRender(w, r, "admin-category-form.html", adminData{
		Title:        "New category — Admin",
		Active:       "categories",
		CategoryForm: &categoryFormData{},
	})
}

func (h *Handlers) AdminCategoryEdit(w http.ResponseWriter, r *http.Request) {
	token := models.PetCategory(chi.URLParam(r, "token"))
	if token == "" || token.IsBuiltin() || !token.Valid() {
		http.NotFound(w, r)
		return
	}
	rows, err := h.Products.CategoryRows(r.Context())
	if err != nil {
		h.Logger.Error("admin category rows", "err", err)
		http.Error(w, "something went wrong", http.StatusInternalServerError)
		return
	}
	group := ""
	for _, row := range rows {
		if row.Token == string(token) {
			group = row.Group
			break
		}
	}
	if group == "" {
		http.NotFound(w, r)
		return
	}
	options, err := h.Products.CategoryOptions(r.Context())
	if err != nil {
		h.Logger.Error("admin category options", "err", err)
		options = nil
	}
	h.adminRender(w, r, "admin-category-form.html", adminData{
		Title:  "Edit category — Admin",
		Active: "categories",
		CategoryForm: &categoryFormData{
			Token:   string(token),
			Name:    token.Label(),
			Group:   group,
			Options: models.ResolveCategoryOptions(token, options),
			Editing: true,
		},
	})
}

func (h *Handlers) AdminCategoryCreate(w http.ResponseWriter, r *http.Request) {
	token, group, opts, errMsg := parseCategoryForm(r, "")
	if errMsg != "" {
		h.adminRender(w, r, "admin-category-form.html", adminData{
			Title:        "New category — Admin",
			Active:       "categories",
			CategoryForm: &categoryFormData{Name: strings.TrimSpace(r.FormValue("name")), Group: group, Options: opts, Error: errMsg},
		})
		return
	}
	if err := h.Products.CreateCategory(r.Context(), token, group, opts); err != nil {
		h.adminRender(w, r, "admin-category-form.html", adminData{
			Title:        "New category — Admin",
			Active:       "categories",
			CategoryForm: &categoryFormData{Name: token.Label(), Group: group, Options: opts, Error: err.Error()},
		})
		return
	}
	http.Redirect(w, r, "/admin/categories?flash="+url.QueryEscape("Created "+token.Label()), http.StatusSeeOther)
}

func (h *Handlers) AdminCategoryUpdate(w http.ResponseWriter, r *http.Request) {
	token := models.PetCategory(chi.URLParam(r, "token"))
	if token == "" || token.IsBuiltin() || !token.Valid() {
		http.NotFound(w, r)
		return
	}
	parsed, group, opts, errMsg := parseCategoryForm(r, token)
	if errMsg != "" {
		h.adminRender(w, r, "admin-category-form.html", adminData{
			Title:        "Edit category — Admin",
			Active:       "categories",
			CategoryForm: &categoryFormData{Token: string(token), Name: token.Label(), Group: group, Options: opts, Editing: true, Error: errMsg},
		})
		return
	}
	// Keep any custom option names that were added from the product form; the
	// Categories page only edits the six built-in option sets.
	if stored, err := h.Products.CategoryOptions(r.Context()); err == nil {
		opts.Extras = stored[string(parsed)].Extras
	}
	if err := h.Products.UpdateCategory(r.Context(), parsed, group, opts); err != nil {
		h.adminRender(w, r, "admin-category-form.html", adminData{
			Title:        "Edit category — Admin",
			Active:       "categories",
			CategoryForm: &categoryFormData{Token: string(token), Name: token.Label(), Group: group, Options: opts, Editing: true, Error: err.Error()},
		})
		return
	}
	http.Redirect(w, r, "/admin/categories?flash="+url.QueryEscape("Updated "+token.Label()), http.StatusSeeOther)
}

func (h *Handlers) AdminCategoryDelete(w http.ResponseWriter, r *http.Request) {
	token := models.PetCategory(chi.URLParam(r, "token"))
	if token == "" || token.IsBuiltin() || !token.Valid() {
		http.NotFound(w, r)
		return
	}
	err := h.Products.DeleteCategory(r.Context(), token)
	if err == services.ErrCategoryInUse {
		http.Redirect(w, r, "/admin/categories?flash="+url.QueryEscape("Can’t delete — move or delete the products in this category first."), http.StatusSeeOther)
		return
	}
	if err != nil {
		h.Logger.Error("admin delete category", "err", err)
		http.Redirect(w, r, "/admin/categories?flash="+url.QueryEscape("Delete failed."), http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, "/admin/categories?flash="+url.QueryEscape("Category deleted."), http.StatusSeeOther)
}

func parseCategoryForm(r *http.Request, token models.PetCategory) (models.PetCategory, string, models.CategoryOptions, string) {
	opts := models.CategoryOptions{
		Sizes:   r.FormValue("opt_sizes") != "",
		Colors:  r.FormValue("opt_colors") != "",
		Weights: r.FormValue("opt_weights") != "",
		Cans:    r.FormValue("opt_cans") != "",
		Flavors: r.FormValue("opt_flavors") != "",
		Volume:  r.FormValue("opt_volume") != "",
	}
	if token == "" {
		raw := strings.TrimSpace(r.FormValue("name"))
		if raw == "" {
			return "", "", opts, "give the category a name"
		}
		if models.ContainsMarkup(raw) {
			return "", "", opts, "HTML and scripts are not allowed in the category name"
		}
		token = models.PetCategory(normalizeCategoryToken(raw))
	}
	if !token.Valid() {
		return "", "", opts, "category names can use letters, numbers, spaces, hyphens and underscores (40 characters max)"
	}
	if token.IsBuiltin() {
		return "", "", opts, "that is a built-in category — edit its options on a product instead"
	}
	group := strings.TrimSpace(r.FormValue("category_group"))
	if models.ShopGroupByID(group).ID == "" {
		return "", "", opts, "choose a shop section for this category"
	}
	return token, group, opts, ""
}

func (h *Handlers) AdminOrders(w http.ResponseWriter, r *http.Request) {
	page := pagination.Parse(r.URL.Query(), "", 12, 12)
	f := services.AdminOrderFilter{
		Status:  r.URL.Query().Get("status"),
		Payment: r.URL.Query().Get("payment"),
		Search:  strings.TrimSpace(r.URL.Query().Get("q")),
		Page:    page.Number,
		PerPage: page.Limit,
	}
	orders, total, err := h.Orders.AdminList(r.Context(), f)
	if err != nil {
		h.Logger.Error("admin orders", "err", err)
		http.Error(w, "something went wrong", http.StatusInternalServerError)
		return
	}
	page = pagination.Page{Number: f.Page, Limit: f.PerPage}.Clamp(total)
	if page.Number != f.Page {
		f.Page = page.Number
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
		TotalPages:  page.TotalPages(total),
		Page:        f.Page,
		Flash:       r.URL.Query().Get("flash"),
	})
}

func (h *Handlers) AdminOrderDetail(w http.ResponseWriter, r *http.Request) {
	ref := chi.URLParam(r, "ref")
	o, err := h.Orders.GetByKey(r.Context(), ref)
	if err != nil || o == nil || o.Status == models.OrderAwaitingPayment {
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

func (h *Handlers) AdminOrderDelete(w http.ResponseWriter, r *http.Request) {
	ref := chi.URLParam(r, "ref")
	err := h.Orders.DeletePending(r.Context(), ref)
	if err != nil {
		msg := "Could not delete order."
		switch {
		case errors.Is(err, services.ErrOrderNotFound):
			msg = "Order not found."
		case errors.Is(err, services.ErrOrderNotPending):
			msg = "Only pending orders can be deleted."
		}
		http.Redirect(w, r, "/admin/orders/"+url.PathEscape(ref)+"?flash="+url.QueryEscape(msg), http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, "/admin/orders?flash="+url.QueryEscape("Pending order "+ref+" deleted and stock restored."), http.StatusSeeOther)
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
	price, priceErr := strconv.ParseFloat(strings.TrimSpace(r.FormValue("price")), 64)
	discount := 0
	if r.FormValue("discount_enabled") != "" {
		d, err := strconv.Atoi(strings.TrimSpace(r.FormValue("discount_percent")))
		if err != nil || d < 1 || d > 90 {
			return services.ProductInput{}, "enter a discount between 1 and 90, or uncheck Discount on"
		}
		discount = d
	}
	qtyValue, qtyErr := strconv.ParseFloat(strings.TrimSpace(r.FormValue("quantity")), 64)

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
			images = append(images, services.ProductImageInput{
				Data:      saved.Data,
				MIME:      saved.MIME,
				URL:       saved.URL,
				WebData:   saved.WebData,
				WebMIME:   saved.WebMIME,
				ThumbData: saved.ThumbData,
				ThumbMIME: saved.ThumbMIME,
			})
		}
	}
	if len(images) > services.MaxProductImages {
		return services.ProductInput{}, fmt.Sprintf("you can add up to %d photos", services.MaxProductImages)
	}

	var packs []services.ProductPackInput
	category := models.PetCategory(r.FormValue("category"))
	groupID := ""
	if custom := strings.TrimSpace(r.FormValue("new_category")); custom != "" {
		if models.ContainsMarkup(custom) {
			return services.ProductInput{}, "HTML and scripts are not allowed in the category name"
		}
		category = models.PetCategory(normalizeCategoryToken(custom))
		if !category.Valid() {
			return services.ProductInput{}, "category names can use letters, numbers, spaces, hyphens and underscores (40 characters max)"
		}
		if !category.IsBuiltin() {
			groupID = strings.TrimSpace(r.FormValue("category_group"))
			if models.ShopGroupByID(groupID).ID == "" {
				return services.ProductInput{}, "choose a shop section for this new category so customers can find it"
			}
		}
	}
	opts := models.CategoryOptions{
		Sizes:   r.FormValue("opt_sizes") != "",
		Colors:  r.FormValue("opt_colors") != "",
		Weights: r.FormValue("opt_weights") != "",
		Cans:    r.FormValue("opt_cans") != "",
		Flavors: r.FormValue("opt_flavors") != "",
		Volume:  r.FormValue("opt_volume") != "",
	}
	var extraNames []string
	seenExtraName := map[string]bool{}
	for _, raw := range r.Form["opt_extra"] {
		name, nerr := models.NormalizeExtraName(raw)
		if nerr != "" {
			return services.ProductInput{}, nerr
		}
		key := strings.ToLower(name)
		if seenExtraName[key] {
			continue
		}
		seenExtraName[key] = true
		extraNames = append(extraNames, name)
	}
	if len(extraNames) > 8 {
		return services.ProductInput{}, "you can add up to 8 extra options"
	}
	opts.Extras = extraNames
	cannedCategory := opts.Cans
	if cannedCategory {
		canSizes := r.Form["pack_cans"]
		canPrices := r.Form["pack_price"]
		for i, rawCans := range canSizes {
			rawCans = strings.TrimSpace(rawCans)
			rawPrice := ""
			if i < len(canPrices) {
				rawPrice = strings.TrimSpace(canPrices[i])
			}
			if rawCans == "" && rawPrice == "" {
				continue
			}
			cans, cerr := strconv.Atoi(rawCans)
			if cerr != nil || cans <= 0 {
				return services.ProductInput{}, "each pack needs a whole number of units (1 or more)"
			}
			price, perr := strconv.ParseFloat(rawPrice, 64)
			if perr != nil {
				return services.ProductInput{}, fmt.Sprintf("price for the %d-unit pack must be a number", cans)
			}
			if price < 0 {
				return services.ProductInput{}, fmt.Sprintf("price for the %d-unit pack must be ≥ 0", cans)
			}
			packs = append(packs, services.ProductPackInput{Cans: cans, Price: price})
		}
	}

	bagSizeKg := 0.0
	if opts.Weights {
		if raw := strings.TrimSpace(r.FormValue("bag_size_kg")); raw != "" {
			parsed, err := strconv.ParseFloat(raw, 64)
			if err != nil || math.IsNaN(parsed) || math.IsInf(parsed, 0) || parsed < 0 {
				return services.ProductInput{}, "bag size must be a number ≥ 0 kg"
			}
			bagSizeKg = parsed
		}
	}
	var weights []services.ProductWeightInput
	if opts.Weights {
		kgs := r.Form["weight_kg"]
		kgPrices := r.Form["weight_price"]
		kinds := r.Form["weight_kind"]
		bags := r.Form["weight_bag"]
		labels := r.Form["weight_label"]
		formAt := func(ss []string, i int) string {
			if i < len(ss) {
				return strings.TrimSpace(ss[i])
			}
			return ""
		}
		n := len(kgPrices)
		if len(kgs) > n {
			n = len(kgs)
		}
		if len(kinds) > n {
			n = len(kinds)
		}
		for i := 0; i < n; i++ {
			rawKg := formAt(kgs, i)
			rawPrice := formAt(kgPrices, i)
			kind := strings.ToLower(formAt(kinds, i))
			if kind == "" {
				kind = "kg"
			}
			if rawKg == "" && rawPrice == "" && kind != "bag" {
				continue
			}
			price, perr := strconv.ParseFloat(rawPrice, 64)
			if rawPrice == "" || perr != nil {
				return services.ProductInput{}, "price for each pack must be a number"
			}
			if price < 0 {
				return services.ProductInput{}, "price for each pack must be ≥ 0"
			}
			label := ""
			var kg float64
			if kind == "bag" {
				bag := formAt(bags, i)
				if bag == "__custom__" {
					label = formAt(labels, i)
				} else {
					label = bag
				}
				if label == "" {
					return services.ProductInput{}, "each bag option needs a name, for example 1 bag or Half bag"
				}
				if len([]rune(label)) > 40 {
					return services.ProductInput{}, "pack names must be 40 characters or fewer"
				}
				if bagSizeKg <= 0 {
					return services.ProductInput{}, "set the bag size (kg) before adding a named bag"
				}
				kg = bagSizeKg * models.BagStockUnits(label)
			} else {
				parsed, kerr := strconv.ParseFloat(rawKg, 64)
				if kerr != nil || parsed <= 0 {
					return services.ProductInput{}, "each kg option needs a size in kg (greater than 0)"
				}
				kg = parsed
			}
			weights = append(weights, services.ProductWeightInput{Kg: kg, Label: label, Price: price})
		}
	}
	var volumes []models.ProductVolume
	if opts.Volume {
		mls, prices, stocks := r.Form["volume_ml"], r.Form["volume_price"], r.Form["volume_quantity"]
		for i, raw := range mls {
			if i >= len(prices) || i >= len(stocks) {
				return services.ProductInput{}, "each bottle size needs a price and stock"
			}
			raw = strings.TrimSpace(raw)
			if raw == "" && strings.TrimSpace(prices[i]) == "" && strings.TrimSpace(stocks[i]) == "" {
				continue
			}
			ml, err := strconv.Atoi(raw)
			if err != nil || ml <= 0 || ml > 1000000 {
				return services.ProductInput{}, "each volume must be a whole number between 1 and 1,000,000 ml"
			}
			price, err := strconv.ParseFloat(prices[i], 64)
			if err != nil {
				return services.ProductInput{}, "each bottle size needs a valid price"
			}
			stock, err := strconv.Atoi(stocks[i])
			if err != nil {
				return services.ProductInput{}, "each bottle size needs whole-number stock"
			}
			volumes = append(volumes, models.ProductVolume{ML: ml, Price: price, Quantity: stock})
		}
	}
	var flavors []string
	if opts.Flavors {
		seen := map[string]bool{}
		for _, raw := range r.Form["flavor"] {
			name := strings.TrimSpace(raw)
			if name == "" {
				continue
			}
			key := strings.ToLower(name)
			if seen[key] {
				return services.ProductInput{}, "each flavour must be unique"
			}
			seen[key] = true
			flavors = append(flavors, name)
		}
	}
	var colors []string
	if opts.Colors {
		seen := map[string]bool{}
		for _, raw := range r.Form["color"] {
			name := strings.TrimSpace(raw)
			if name == "" {
				continue
			}
			key := strings.ToLower(name)
			if seen[key] {
				return services.ProductInput{}, "each color must be unique"
			}
			seen[key] = true
			colors = append(colors, name)
		}
	}
	var extraChoices []models.ExtraChoice
	for _, extraName := range extraNames {
		seen := map[string]bool{}
		var values []string
		for _, raw := range r.Form["extra_value:"+extraName] {
			value := strings.TrimSpace(raw)
			if value == "" {
				continue
			}
			key := strings.ToLower(value)
			if seen[key] {
				return services.ProductInput{}, "each " + extraName + " choice must be unique"
			}
			seen[key] = true
			values = append(values, value)
		}
		extraChoices = append(extraChoices, models.ExtraChoice{Name: extraName, Values: values})
	}

	var sizes []models.ProductSize
	if opts.Sizes {
		labels, prices, stocks := r.Form["size_label"], r.Form["size_price"], r.Form["size_quantity"]
		for i, label := range labels {
			if i >= len(prices) || i >= len(stocks) {
				return services.ProductInput{}, "each size needs a price and stock"
			}
			label = strings.TrimSpace(label)
			if label == "" && strings.TrimSpace(prices[i]) == "" && strings.TrimSpace(stocks[i]) == "" {
				continue
			}
			price, err := strconv.ParseFloat(prices[i], 64)
			if err != nil {
				return services.ProductInput{}, "each size needs a valid price"
			}
			stock, err := strconv.Atoi(stocks[i])
			if err != nil {
				return services.ProductInput{}, "each size needs whole-number stock"
			}
			sizes = append(sizes, models.ProductSize{Label: label, Price: price, Quantity: stock})
		}
	}
	// Weight and dimension options own their prices; the base fields are hidden.
	if len(weights) > 0 {
		price = weights[0].Price
		for _, weight := range weights[1:] {
			if weight.Price < price {
				price = weight.Price
			}
		}
	} else if len(sizes) > 0 {
		price = sizes[0].Price
		qtyValue = 0
		for _, size := range sizes {
			if size.Price < price {
				price = size.Price
			}
			qtyValue += float64(size.Quantity)
		}
	} else if len(volumes) > 0 {
		price = volumes[0].Price
		qtyValue = 0
		for _, vol := range volumes {
			if vol.Price < price {
				price = vol.Price
			}
			qtyValue += float64(vol.Quantity)
		}
	} else if priceErr != nil {
		return services.ProductInput{}, "price must be a number"
	}
	if len(sizes) == 0 && len(volumes) == 0 && qtyErr != nil {
		return services.ProductInput{}, "quantity must be a number"
	}
	qty := 0
	weightStockKg := 0.0
	piecesPerPack := 0
	if category.SupportsCans() {
		if raw := strings.TrimSpace(r.FormValue("pieces_per_pack")); raw != "" {
			n, err := strconv.Atoi(raw)
			if err != nil || n <= 0 {
				return services.ProductInput{}, "pieces per pack must be a whole number (1 or more)"
			}
			piecesPerPack = n
		}
	}
	if len(weights) > 0 {
		if math.IsNaN(qtyValue) || math.IsInf(qtyValue, 0) || qtyValue < 0 {
			return services.ProductInput{}, "stock must be a valid number ≥ 0"
		}
		if bagSizeKg > 0 {
			// The form asks for bags; stock is stored in kg.
			weightStockKg = qtyValue * bagSizeKg
		} else {
			weightStockKg = qtyValue
		}
		qty = int(math.Ceil(weightStockKg))
	} else if piecesPerPack > 0 {
		// The admin enters packs; stock is stored as pieces so single pieces
		// and packs can both be sold.
		if math.IsNaN(qtyValue) || math.IsInf(qtyValue, 0) || qtyValue < 0 {
			return services.ProductInput{}, "number of packs must be a valid number ≥ 0"
		}
		qty = int(math.Round(qtyValue * float64(piecesPerPack)))
	} else {
		if math.Trunc(qtyValue) != qtyValue || qtyValue > float64(math.MaxInt) || qtyValue < 0 {
			return services.ProductInput{}, "quantity must be a whole number ≥ 0"
		}
		qty = int(qtyValue)
	}

	in := services.ProductInput{
		Name:            strings.TrimSpace(r.FormValue("name")),
		Description:     strings.TrimSpace(r.FormValue("description")),
		Sizes:           sizes,
		Flavors:         flavors,
		Colors:          colors,
		ExtraChoices:    extraChoices,
		CategoryGroup:   groupID,
		Volumes:         volumes,
		VolumeML:        0,
		Price:           price,
		DiscountPercent: discount,
		Quantity:        qty,
		WeightStockKg:   weightStockKg,
		BagSizeKg:       bagSizeKg,
		PiecesPerPack:   piecesPerPack,
		Category:        category,
		Options:         opts,
		OptionsSet:      r.FormValue("opts") != "",
		PerKg:           r.FormValue("per_kg") == "1" || r.FormValue("per_kg") == "on",
		Images:          images,
		Packs:           packs,
		Weights:         weights,
		Featured:        r.FormValue("featured") == "1" || r.FormValue("featured") == "on",
		ProductStatus:   models.ProductStatus(r.FormValue("status")),
	}
	if in.ProductStatus == "" {
		in.ProductStatus = models.StatusAvailable
	}
	return in, ""
}

func normalizeCategoryToken(raw string) string {
	raw = strings.ToUpper(strings.TrimSpace(raw))
	raw = strings.ReplaceAll(raw, " ", "_")
	raw = strings.ReplaceAll(raw, "-", "_")
	for strings.Contains(raw, "__") {
		raw = strings.ReplaceAll(raw, "__", "_")
	}
	return strings.Trim(raw, "_")
}

// customCategoryFor returns the raw custom category when editing a product so
// the admin form can prefill the "new category" input. Built-in categories
// return an empty string and use the dropdown instead.
func customCategoryFor(category models.PetCategory) string {
	if category == "" || category.IsBuiltin() {
		return ""
	}
	return string(category)
}

func (h *Handlers) saveCategoryGroup(r *http.Request, in services.ProductInput) {
	if in.CategoryGroup == "" || in.Category.IsBuiltin() {
		return
	}
	if err := h.Products.SetCategoryGroup(r.Context(), string(in.Category), in.CategoryGroup); err != nil {
		h.Logger.Error("save category group", "err", err)
	}
}

// saveCategoryOptions remembers which option sets a category offers. It runs
// after the product is saved so a brand-new custom category has a product and
// survives the orphan cleanup.
func (h *Handlers) saveCategoryOptions(r *http.Request, in services.ProductInput) {
	if !in.OptionsSet || in.Category == "" {
		return
	}
	if err := h.Products.SetCategoryOptions(r.Context(), in.Category, in.Options); err != nil {
		h.Logger.Error("save category options", "err", err)
	}
}

func (h *Handlers) categoryGroupFor(r *http.Request, category models.PetCategory) string {
	if category == "" || category.IsBuiltin() {
		return ""
	}
	groups, err := h.Products.CategoryGroups(r.Context())
	if err != nil {
		h.Logger.Error("load category groups", "err", err)
		return ""
	}
	return groups[string(category)]
}

func productFromInput(in services.ProductInput) *models.Product {
	p := &models.Product{
		Name:          in.Name,
		Description:   in.Description,
		Size:          in.Size,
		Sizes:         in.Sizes,
		Flavors:       in.Flavors,
		Colors:        in.Colors,
		ExtraChoices:  in.ExtraChoices,
		Volumes:       in.Volumes,
		VolumeML:      in.VolumeML,
		Price:         in.Price,
		Quantity:      in.Quantity,
		WeightStockKg: in.WeightStockKg,
		BagSizeKg:     in.BagSizeKg,
		PiecesPerPack: in.PiecesPerPack,
		Category:      in.Category,
		PerKg:         in.PerKg,
		Featured:      in.Featured,
		ProductStatus: in.ProductStatus,
	}
	for _, pk := range in.Packs {
		p.Packs = append(p.Packs, models.ProductPack{Cans: pk.Cans, Price: pk.Price})
	}
	for _, w := range in.Weights {
		p.Weights = append(p.Weights, models.ProductWeight{Kg: w.Kg, Label: w.Label, Price: w.Price})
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
