package handlers

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html/template"
	"log/slog"
	"math"
	"net/http"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/alexedwards/scs/v2"
	"github.com/go-chi/chi/v5"

	"github.com/pipthablack/dilionpet/internal/middleware"
	"github.com/pipthablack/dilionpet/internal/models"
	"github.com/pipthablack/dilionpet/internal/pagination"
	"github.com/pipthablack/dilionpet/internal/services"
)

type Handlers struct {
	Products  *services.ProductService
	Carts     *services.CartService
	Orders    *services.OrderService
	Sessions  *scs.SessionManager
	Tmpl      *template.Template
	TmplDir   string
	UploadDir string
	Reload    bool
	Logger    *slog.Logger

	LookupIP      *middleware.Limiter
	LookupEmail   *middleware.Limiter
	CheckoutLimit *middleware.Limiter
	RateLimit     *middleware.Limiter
	LoginLimit    *middleware.Limiter
	OrdersLive    *OrderHub
}

type pageData struct {
	Title           string
	ActiveNav       string
	CartCount       int
	Cart            *models.Cart
	Products        []models.Product
	Product         *models.Product
	Order           *models.Order
	Filter          models.ProductFilter
	ShopGroup       models.ShopGroup
	Featured        []models.Product
	Categories      []models.PetCategory
	Total           int
	TotalPages      int
	FromItem        int
	ToItem          int
	Flash           string
	Error           string
	FormName        string
	FormEmail       string
	FormPhone       string
	FormAddress     string
	ClearCart       bool
	Orders          []models.Order
	Testimonials    []models.Testimonial
	TransferAccount models.TransferAccount
	Contact         models.ContactInfo
	Year            int
}

func LoadTemplates(dir string) (*template.Template, error) {
	funcMap := template.FuncMap{
		"money": func(v float64) string {
			n := int64(math.Round(v))
			s := strconv.FormatInt(n, 10)
			if n < 0 {
				s = s[1:]
			}
			var b strings.Builder
			if n < 0 {
				b.WriteByte('-')
			}
			b.WriteString("₦")
			for i, c := range s {
				if i > 0 && (len(s)-i)%3 == 0 {
					b.WriteByte(',')
				}
				b.WriteRune(c)
			}
			return b.String()
		},
		"mul": func(a int, b float64) float64 {
			return float64(a) * b
		},
		"add": func(a, b int) int { return a + b },
		"sub": func(a, b int) int { return a - b },
		"seq": func(n int) []int {
			if n < 1 {
				return nil
			}
			out := make([]int, n)
			for i := range out {
				out[i] = i + 1
			}
			return out
		},
		"shopQuery": func(f models.ProductFilter, page int) string {
			return buildShopQuery(f, page)
		},
		"adminProductQuery": func(f models.ProductFilter, page int) string {
			return buildAdminProductQuery(f, page)
		},
		"adminOrderQuery": func(f services.AdminOrderFilter, page int) string {
			return buildAdminOrderQuery(f, page)
		},
		"lower": strings.ToLower,
		"initial": func(s string) string {
			s = strings.TrimSpace(s)
			if s == "" {
				return "?"
			}
			r := []rune(s)
			return strings.ToUpper(string(r[0]))
		},
		"stars": func(avg float64) string {
			n := int(math.Round(avg))
			if n < 0 {
				n = 0
			}
			if n > 5 {
				n = 5
			}
			return strings.Repeat("★", n) + strings.Repeat("☆", 5-n)
		},
		"ratingLabel": func(count int) string {
			if count == 1 {
				return "1 rating"
			}
			return fmt.Sprintf("%d ratings", count)
		},
		"shortID": func(id string) string {
			id = strings.TrimSpace(id)
			if len(id) > 8 {
				return strings.ToUpper(id[:8])
			}
			return strings.ToUpper(id)
		},
		"fmtTime": func(t time.Time) string {
			if t.IsZero() {
				return ""
			}
			return t.Local().Format("2 Jan 2006 · 3:04pm")
		},
		"waMe": func(phone string) string {
			d := digitsOnly(phone)
			if d == "" {
				return ""
			}
			if strings.HasPrefix(d, "0") && len(d) == 11 {
				d = "234" + d[1:]
			}
			if strings.HasPrefix(d, "234") {
				return "https://wa.me/" + d
			}
			return "https://wa.me/" + d
		},
		"telLink": func(phone string) string {
			d := digitsOnly(phone)
			if d == "" {
				return ""
			}
			if strings.HasPrefix(d, "0") && len(d) == 11 {
				d = "234" + d[1:]
			}
			return "tel:+" + d
		},
		"categoryLabel": func(c models.PetCategory) string {
			return c.Label()
		},
		// imgThumb asks the photo endpoint for the card-sized copy. Remote URLs
		// (and anything not served by us) are left untouched.
		"imgThumb": func(u string) string {
			if strings.HasPrefix(u, "/media/products/") {
				return u + "?size=thumb"
			}
			return u
		},
		"shopGroups": func() []models.ShopGroup {
			return models.ShopGroups()
		},
		"stockLabel": func(s models.ProductStatus) string {
			return s.Label()
		},
		"orderLabel": func(s models.OrderStatus) string {
			return s.Label()
		},
		"payLabel": func(s models.PaymentStatus) string {
			return s.Label()
		},
		"statusClass": func(s models.OrderStatus) string {
			switch s {
			case models.OrderAccepted:
				return "pill-accepted"
			case models.OrderInTransit:
				return "pill-transit"
			case models.OrderDelivered:
				return "pill-done"
			default:
				return "pill-pending"
			}
		},
		"payClass": func(s models.PaymentStatus) string {
			switch s {
			case models.PaymentPaid:
				return "pill-ok"
			case models.PaymentRefunded:
				return "pill-oos"
			default:
				return "pill-unpaid"
			}
		},
		"orderStep": func(current models.OrderStatus, step string) string {
			order := []models.OrderStatus{
				models.OrderPending, models.OrderAccepted, models.OrderInTransit, models.OrderDelivered,
			}
			ci, si := -1, -1
			for i, s := range order {
				if s == current {
					ci = i
				}
				if string(s) == step {
					si = i
				}
			}
			if ci < 0 || si < 0 {
				return ""
			}
			if si < ci {
				return "is-done"
			}
			if si == ci {
				return "is-on"
			}
			return ""
		},
		"packPrice": func(packs []models.ProductPack, cans int) string {
			for _, p := range packs {
				if p.Cans == cans {
					return fmt.Sprintf("%.0f", p.Price)
				}
			}
			return ""
		},
		"dict": func(values ...any) (map[string]any, error) {
			if len(values)%2 != 0 {
				return nil, fmt.Errorf("dict requires even args")
			}
			m := make(map[string]any, len(values)/2)
			for i := 0; i < len(values); i += 2 {
				key, ok := values[i].(string)
				if !ok {
					return nil, fmt.Errorf("dict keys must be strings")
				}
				m[key] = values[i+1]
			}
			return m, nil
		},
	}

	pattern := filepath.Join(dir, "*.html")
	partials := filepath.Join(dir, "partials", "*.html")
	admin := filepath.Join(dir, "admin", "*.html")
	tmpl, err := template.New("").Funcs(funcMap).ParseGlob(pattern)
	if err != nil {
		return nil, err
	}
	if _, err = tmpl.ParseGlob(partials); err != nil {
		return nil, err
	}
	if _, err = tmpl.ParseGlob(admin); err != nil {
		return nil, err
	}
	return tmpl, nil
}

func digitsOnly(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func (h *Handlers) render(w http.ResponseWriter, r *http.Request, name string, data pageData) {
	data.Year = time.Now().Year()
	data.Categories = models.AllCategories()
	data.Contact = models.DefaultContact()
	data.TransferAccount = models.DefaultTransferAccount()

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

	// Render fully before sending headers. Streaming straight to the response
	// left half a page plus a literal "template error" when a template failed
	// midway, which looked like a working page with a corrupted footer.
	var rendered bytes.Buffer
	if err := tmpl.ExecuteTemplate(&rendered, name, data); err != nil {
		h.Logger.Error("template render", "name", name, "err", err)
		http.Error(w, "template error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if _, err := w.Write(rendered.Bytes()); err != nil {
		h.Logger.Error("template response", "err", err)
	}
}

func (h *Handlers) isHTMX(r *http.Request) bool {
	return r.Header.Get("HX-Request") == "true"
}

func (h *Handlers) Home(w http.ResponseWriter, r *http.Request) {
	featured, err := h.Products.Featured(r.Context(), 5)
	if err != nil {
		h.Logger.Error("featured products", "err", err)
		http.Error(w, "something went wrong", http.StatusInternalServerError)
		return
	}
	h.render(w, r, "home.html", pageData{
		Title:        "DPK Petstore",
		ActiveNav:    "home",
		Products:     featured,
		Testimonials: defaultTestimonials(),
	})
}

func (h *Handlers) Shop(w http.ResponseWriter, r *http.Request) {
	f := parseFilter(r)

	// Custom categories live in category_groups. Resolve the aisle before the
	// product query so browsing a whole section (?group=cages) also lists
	// products that belong to custom categories mapped into that section.
	group := models.ShopGroupAll()
	groups := models.ShopGroups()
	if extra, mapErr := h.Products.CategoryGroups(r.Context()); mapErr != nil {
		h.Logger.Error("category groups", "err", mapErr)
	} else {
		groups = models.ShopGroupsWithExtra(extra)
	}
	if f.Category != "" {
		if g := models.ShopGroupForCategoryIn(groups, f.Category); g.ID != "" {
			group = g
		}
	} else if f.Group != "" {
		for _, g := range groups {
			if g.ID == f.Group {
				group = g
				break
			}
		}
		if group.ID != "" {
			f.GroupCategories = group.CategoryStrings()
		}
	}

	products, total, err := h.Products.List(r.Context(), f)
	if err != nil {
		h.Logger.Error("list products", "err", err)
		http.Error(w, "something went wrong", http.StatusInternalServerError)
		return
	}
	page := pagination.Page{Number: f.Page, Limit: f.PerPage}.Clamp(total)
	if page.Number != f.Page {
		f.Page = page.Number
		products, total, err = h.Products.List(r.Context(), f)
		if err != nil {
			h.Logger.Error("list products", "err", err)
			http.Error(w, "something went wrong", http.StatusInternalServerError)
			return
		}
	}
	from, to := 0, 0
	if total > 0 {
		from = (f.Page-1)*f.PerPage + 1
		to = from + len(products) - 1
	}
	var featured []models.Product
	if f.Search == "" && f.Category == "" && f.Group == "" {
		featured, err = h.Products.Featured(r.Context(), 4)
		if err != nil {
			h.Logger.Error("shop featured", "err", err)
			featured = nil
		}
	}
	data := pageData{
		Title:      "Shop — DPK Petstore",
		ActiveNav:  "shop",
		Products:   products,
		Filter:     f,
		ShopGroup:  group,
		Featured:   featured,
		Total:      total,
		TotalPages: page.TotalPages(total),
		FromItem:   from,
		ToItem:     to,
	}
	if h.isHTMX(r) {
		h.render(w, r, "product-grid.html", data)
		return
	}
	h.render(w, r, "shop.html", data)
}

func (h *Handlers) SearchSuggest(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	var products []models.Product
	if q != "" {
		list, _, err := h.Products.List(r.Context(), models.ProductFilter{
			Search:  q,
			Page:    1,
			PerPage: 6,
		})
		if err != nil {
			h.Logger.Error("search suggest", "err", err)
			http.Error(w, "something went wrong", http.StatusInternalServerError)
			return
		}
		products = list
	}
	h.render(w, r, "search-suggest.html", pageData{
		Products: products,
		Filter:   models.ProductFilter{Search: q},
	})
}

func (h *Handlers) ProductDetail(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	p, err := h.Products.GetByID(r.Context(), id)
	if err != nil || p == nil {
		http.NotFound(w, r)
		return
	}
	images, err := h.Products.Images(r.Context(), id)
	if err != nil {
		h.Logger.Error("product images", "err", err)
	} else {
		p.Images = images
	}
	packs, err := h.Products.Packs(r.Context(), id)
	if err != nil {
		h.Logger.Error("product packs", "err", err)
	} else {
		p.Packs = packs
	}
	weights, err := h.Products.Weights(r.Context(), id)
	if err != nil {
		h.Logger.Error("product weights", "err", err)
	} else {
		selected := false
		for i := range weights {
			weights[i].Available = p.ProductStatus == models.StatusAvailable && p.WeightStockKg >= weights[i].Kg
			weights[i].Selected = weights[i].Available && !selected
			selected = selected || weights[i].Selected
		}
		p.Weights = weights
	}
	selectedSize := false
	for i := range p.Sizes {
		p.Sizes[i].Selected = !selectedSize && p.Sizes[i].Quantity > 0
		selectedSize = selectedSize || p.Sizes[i].Selected
	}
	selectedVolume := false
	for i := range p.Volumes {
		p.Volumes[i].Selected = !selectedVolume && p.Volumes[i].Quantity > 0
		selectedVolume = selectedVolume || p.Volumes[i].Selected
	}
	my, err := h.Products.GetMyRating(r.Context(), id, middleware.GuestID(r))
	if err != nil {
		h.Logger.Error("my rating", "err", err)
	} else {
		p.MyRating = my
	}
	h.render(w, r, "product.html", pageData{
		Title:     p.Name + " — DPK Petstore",
		ActiveNav: "shop",
		Product:   p,
	})
}

func (h *Handlers) RateProduct(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if h.RateLimit != nil && !h.RateLimit.Allow(middleware.ClientIP(r)) {
		p, _ := h.Products.GetByID(r.Context(), id)
		if p == nil {
			http.Error(w, "Too many ratings. Wait a few minutes and try again.", http.StatusTooManyRequests)
			return
		}
		h.render(w, r, "rating-widget", pageData{
			Product: p,
			Error:   "Too many ratings. Wait a few minutes and try again.",
		})
		return
	}
	stars, _ := strconv.Atoi(r.FormValue("stars"))
	p, err := h.Products.Rate(r.Context(), id, middleware.GuestID(r), stars)
	if err == services.ErrInvalidRating {
		http.Error(w, "invalid rating", http.StatusBadRequest)
		return
	}
	if err != nil {
		h.Logger.Error("rate product", "err", err)
		http.Error(w, "something went wrong", http.StatusInternalServerError)
		return
	}
	if p == nil {
		http.NotFound(w, r)
		return
	}
	if h.isHTMX(r) {
		h.render(w, r, "rating-widget", pageData{Product: p})
		return
	}
	http.Redirect(w, r, "/products/"+id, http.StatusSeeOther)
}

func (h *Handlers) About(w http.ResponseWriter, r *http.Request) {
	h.render(w, r, "about.html", pageData{
		Title:     "About — DPK Petstore",
		ActiveNav: "about",
	})
}

func (h *Handlers) Testimonials(w http.ResponseWriter, r *http.Request) {
	h.render(w, r, "testimonials.html", pageData{
		Title:        "Reviews — DPK Petstore",
		ActiveNav:    "reviews",
		Testimonials: defaultTestimonials(),
	})
}

func (h *Handlers) PetTips(w http.ResponseWriter, r *http.Request) {
	h.render(w, r, "tips.html", pageData{
		Title:     "Pet Care Tips — DPK Petstore",
		ActiveNav: "tips",
	})
}

func (h *Handlers) CartPage(w http.ResponseWriter, r *http.Request) {
	h.render(w, r, "cart.html", pageData{
		Title:     "Cart — DPK Petstore",
		ActiveNav: "cart",
	})
}

func (h *Handlers) CheckoutPage(w http.ResponseWriter, r *http.Request) {
	h.render(w, r, "checkout.html", pageData{
		Title:     "Checkout — DPK Petstore",
		ActiveNav: "cart",
	})
}

func (h *Handlers) PlaceOrder(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if h.CheckoutLimit != nil && !h.CheckoutLimit.Allow(middleware.ClientIP(r)) {
		h.render(w, r, "checkout.html", pageData{
			Title:       "Checkout — DPK Petstore",
			ActiveNav:   "cart",
			Error:       "Too many checkout attempts. Wait a few minutes and try again.",
			FormName:    strings.TrimSpace(r.FormValue("name")),
			FormEmail:   strings.TrimSpace(r.FormValue("email")),
			FormPhone:   strings.TrimSpace(r.FormValue("phone")),
			FormAddress: strings.TrimSpace(r.FormValue("address")),
		})
		return
	}
	in := services.CheckoutInput{
		Name:    strings.TrimSpace(r.FormValue("name")),
		Email:   strings.TrimSpace(r.FormValue("email")),
		Phone:   strings.TrimSpace(r.FormValue("phone")),
		Address: strings.TrimSpace(r.FormValue("address")),
	}
	clientTotal, _ := strconv.ParseFloat(r.FormValue("client_total"), 64)
	in.ClientTotal = clientTotal

	var items []services.CheckoutItem
	if raw := r.FormValue("cart_items"); raw != "" {
		if err := json.Unmarshal([]byte(raw), &items); err != nil {
			h.render(w, r, "checkout.html", pageData{
				Title:       "Checkout — DPK Petstore",
				ActiveNav:   "cart",
				Error:       "Could not read your cart. Please try again.",
				FormName:    in.Name,
				FormEmail:   in.Email,
				FormPhone:   in.Phone,
				FormAddress: in.Address,
			})
			return
		}
	}
	in.Items = items

	if in.Name == "" || in.Email == "" || in.Phone == "" || in.Address == "" {
		h.render(w, r, "checkout.html", pageData{
			Title:       "Checkout — DPK Petstore",
			ActiveNav:   "cart",
			Error:       "Please fill in all fields.",
			FormName:    in.Name,
			FormEmail:   in.Email,
			FormPhone:   in.Phone,
			FormAddress: in.Address,
		})
		return
	}

	order, err := h.Orders.Checkout(r.Context(), middleware.GuestID(r), in)
	if err != nil {
		msg := "Could not place order."
		switch err {
		case services.ErrEmptyCart:
			msg = "Your cart is empty."
		case services.ErrTooManyItems:
			msg = "Your cart has too many different items. Please remove a few and try again."
		case services.ErrOutOfStock:
			msg = "An item ran out of stock. Update your cart and try again."
		case services.ErrProductMissing:
			msg = "A product in your cart is no longer available."
		case services.ErrPriceMismatch:
			msg = "Prices changed since you added items. Open your cart and try checkout again."
		case services.ErrInvalidVariant:
			msg = "An option in your cart (size, flavour, or colour) is no longer available. Open your cart and update it."
		}
		h.render(w, r, "checkout.html", pageData{
			Title:       "Checkout — DPK Petstore",
			ActiveNav:   "cart",
			Error:       msg,
			FormName:    in.Name,
			FormEmail:   in.Email,
			FormPhone:   in.Phone,
			FormAddress: in.Address,
		})
		return
	}

	http.Redirect(w, r, "/order/"+order.Reference+"?payment=1", http.StatusSeeOther)
}

func (h *Handlers) OrderConfirm(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	order, err := h.Orders.GetByKey(r.Context(), id)
	if err != nil || order == nil {
		http.NotFound(w, r)
		return
	}
	flash, message := "", ""
	if order.PaymentReported && r.URL.Query().Get("submitted") == "1" {
		flash = "Your payment claim has been sent. The store will verify your transfer before confirming payment."
	}
	if r.URL.Query().Get("report_error") == "1" {
		message = "Could not submit your payment claim. Please try again."
	}
	h.render(w, r, "order.html", pageData{
		Title:     "Your order — DPK Petstore",
		Flash:     flash,
		Error:     message,
		ActiveNav: "orders",
		Order:     order,
		ClearCart: r.URL.Query().Get("payment") == "1",
	})
}

func (h *Handlers) OrdersPage(w http.ResponseWriter, r *http.Request) {
	orders, err := h.Orders.ListBySession(r.Context(), middleware.GuestID(r))
	if err != nil {
		h.Logger.Error("list orders", "err", err)
		http.Error(w, "something went wrong", http.StatusInternalServerError)
		return
	}
	h.render(w, r, "orders.html", pageData{
		Title:     "Your orders — DPK Petstore",
		ActiveNav: "orders",
		Orders:    orders,
	})
}

func (h *Handlers) OrderLookup(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	email := strings.TrimSpace(r.FormValue("email"))
	ip := middleware.ClientIP(r)
	emailKey := strings.ToLower(email)
	ipBlocked := h.LookupIP != nil && !h.LookupIP.Allow(ip)
	emailBlocked := h.LookupEmail != nil && !h.LookupEmail.Allow(emailKey)
	if ipBlocked || emailBlocked {
		h.render(w, r, "orders.html", pageData{
			Title:     "Your orders — DPK Petstore",
			ActiveNav: "orders",
			Error:     "Too many lookups. Wait a minute and try again.",
			FormEmail: email,
		})
		return
	}
	found, err := h.Orders.LookupByEmail(r.Context(), email)
	if err != nil {
		h.Logger.Error("lookup order", "err", err)
		http.Error(w, "something went wrong", http.StatusInternalServerError)
		return
	}
	if len(found) == 0 {
		sessionOrders, listErr := h.Orders.ListBySession(r.Context(), middleware.GuestID(r))
		if listErr != nil {
			h.Logger.Error("list orders", "err", listErr)
		}
		h.render(w, r, "orders.html", pageData{
			Title:     "Your orders — DPK Petstore",
			ActiveNav: "orders",
			Orders:    sessionOrders,
			Error:     "No orders found for that email. Double-check the address you used at checkout.",
			FormEmail: email,
		})
		return
	}
	if h.Sessions != nil {
		h.Sessions.Put(r.Context(), "recovered_order_email", strings.ToLower(email))
	}
	if len(found) == 1 {
		http.Redirect(w, r, "/order/"+found[0].Reference, http.StatusSeeOther)
		return
	}
	h.render(w, r, "orders.html", pageData{
		Title:     "Your orders — DPK Petstore",
		ActiveNav: "orders",
		Orders:    found,
		Flash:     "Showing orders for " + email + ".",
		FormEmail: email,
	})
}

func parseFilter(r *http.Request) models.ProductFilter {
	q := r.URL.Query()
	page := pagination.Parse(q, "per_page", 15, 48)
	category := q.Get("category")
	groupID := q.Get("group")
	f := models.ProductFilter{
		Category: category,
		Search:   strings.TrimSpace(q.Get("q")),
		Page:     page.Number,
		PerPage:  page.Limit,
	}
	if category != "" {
		if g := models.ShopGroupForCategory(category); g.ID != "" {
			f.Group = g.ID
		}
	} else if groupID != "" {
		if g := models.ShopGroupByID(groupID); g.ID != "" {
			f.Group = g.ID
			f.GroupCategories = g.CategoryStrings()
		}
	}
	if min := q.Get("min_price"); min != "" {
		if v, err := strconv.ParseFloat(min, 64); err == nil {
			f.MinPrice = &v
		}
	}
	if max := q.Get("max_price"); max != "" {
		if v, err := strconv.ParseFloat(max, 64); err == nil {
			f.MaxPrice = &v
		}
	}
	return f
}

func buildShopQuery(f models.ProductFilter, page int) string {
	q := url.Values{}
	if page > 1 {
		q.Set("page", strconv.Itoa(page))
	}
	if f.Category != "" {
		q.Set("category", f.Category)
	} else if f.Group != "" {
		q.Set("group", f.Group)
	}
	if f.Search != "" {
		q.Set("q", f.Search)
	}
	if f.MinPrice != nil {
		q.Set("min_price", strconv.FormatFloat(*f.MinPrice, 'f', 0, 64))
	}
	if f.MaxPrice != nil {
		q.Set("max_price", strconv.FormatFloat(*f.MaxPrice, 'f', 0, 64))
	}
	if f.PerPage != 15 && f.PerPage > 0 {
		q.Set("per_page", strconv.Itoa(f.PerPage))
	}
	encoded := q.Encode()
	if encoded == "" {
		return "/shop"
	}
	return "/shop?" + encoded
}

func buildAdminProductQuery(f models.ProductFilter, page int) string {
	q := url.Values{}
	if page > 1 {
		q.Set("page", strconv.Itoa(page))
	}
	if f.Category != "" {
		q.Set("category", f.Category)
	}
	if f.Search != "" {
		q.Set("q", f.Search)
	}
	encoded := q.Encode()
	if encoded == "" {
		return "/admin/products"
	}
	return "/admin/products?" + encoded
}

func buildAdminOrderQuery(f services.AdminOrderFilter, page int) string {
	q := url.Values{}
	if page > 1 {
		q.Set("page", strconv.Itoa(page))
	}
	if f.Status != "" {
		q.Set("status", f.Status)
	}
	if f.Payment != "" {
		q.Set("payment", f.Payment)
	}
	if f.Search != "" {
		q.Set("q", f.Search)
	}
	encoded := q.Encode()
	if encoded == "" {
		return "/admin/orders"
	}
	return "/admin/orders?" + encoded
}

func defaultTestimonials() []models.Testimonial {
	return []models.Testimonial{
		{Quote: "The Trail Fit harness finally stopped the chafing on our morning loops around Mayfair. Luna actually leans into walks now.", Name: "Tunde Adebayo", Detail: "Luna · Border Collie · Ile-Ife"},
		{Quote: "DPK's kibble switched without tummy drama. Coat looks richer after three weeks — worth every naira.", Name: "Ngozi Okonkwo", Detail: "Otto · Labrador · Parakin"},
		{Quote: "The Cedar Nest is the only bed he doesn't drag across the floor. We bought it at the Aladanla store.", Name: "Ibrahim Yusuf", Detail: "Biscuit · Mixed breed · Ede Road"},
		{Quote: "Clicker kit made training feel calm instead of chaotic. Clear cues, happier dog, happier house.", Name: "Funke Adeyemi", Detail: "Nala · Shepherd mix · Mayfair"},
	}
}

// ReportOrderPayment records an explicit customer action, never a verified payment.
func (h *Handlers) ReportOrderPayment(w http.ResponseWriter, r *http.Request) {
	order, err := h.Orders.GetByKey(r.Context(), chi.URLParam(r, "id"))
	if err != nil || order == nil {
		http.NotFound(w, r)
		return
	}
	recoveredEmail := ""
	if h.Sessions != nil {
		recoveredEmail = h.Sessions.GetString(r.Context(), "recovered_order_email")
	}
	if order.SessionID != middleware.GuestID(r) && (recoveredEmail == "" || !strings.EqualFold(recoveredEmail, order.CustomerEmail)) {
		http.Error(w, "Find this order using your checkout email before submitting payment.", http.StatusForbidden)
		return
	}
	submitted, err := h.Orders.ReportPayment(r.Context(), order.ID)
	if err != nil {
		h.Logger.Error("report order payment", "err", err)
		http.Redirect(w, r, "/order/"+order.Reference+"?report_error=1", http.StatusSeeOther)
		return
	}
	if submitted && h.OrdersLive != nil {
		h.OrdersLive.Publish(orderNote{Reference: order.Reference, Name: order.CustomerName, Total: order.TotalAmount})
	}
	http.Redirect(w, r, "/order/"+order.Reference+"?submitted=1", http.StatusSeeOther)
}
