package handlers

import (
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
	"github.com/pipthablack/dilionpet/internal/services"
)

type Handlers struct {
	Products *services.ProductService
	Carts    *services.CartService
	Orders   *services.OrderService
	Sessions *scs.SessionManager
	Tmpl     *template.Template
	TmplDir  string
	Reload   bool
	Logger   *slog.Logger
}

type pageData struct {
	Title        string
	ActiveNav    string
	CartCount    int
	Cart         *models.Cart
	Products     []models.Product
	Product      *models.Product
	Order        *models.Order
	Filter       models.ProductFilter
	Categories   []models.PetCategory
	Total        int
	TotalPages   int
	FromItem     int
	ToItem       int
	Flash        string
	Error        string
	FormName     string
	FormEmail    string
	FormPhone    string
	FormAddress  string
	ClearCart    bool
	Testimonials []models.Testimonial
	Contact      models.ContactInfo
	Year         int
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
		"lower": strings.ToLower,
		"initial": func(s string) string {
			s = strings.TrimSpace(s)
			if s == "" {
				return "?"
			}
			r := []rune(s)
			return strings.ToUpper(string(r[0]))
		},
		"categoryLabel": func(c models.PetCategory) string {
			return c.Label()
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
	tmpl, err := template.New("").Funcs(funcMap).ParseGlob(pattern)
	if err != nil {
		return nil, err
	}
	_, err = tmpl.ParseGlob(partials)
	return tmpl, err
}

func (h *Handlers) render(w http.ResponseWriter, r *http.Request, name string, data pageData) {
	data.Year = time.Now().Year()
	data.Categories = models.AllCategories()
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
		h.Logger.Error("template render", "name", name, "err", err)
		http.Error(w, "template error", http.StatusInternalServerError)
	}
}

func (h *Handlers) isHTMX(r *http.Request) bool {
	return r.Header.Get("HX-Request") == "true"
}

func (h *Handlers) Home(w http.ResponseWriter, r *http.Request) {
	featured, err := h.Products.Featured(r.Context(), 4)
	if err != nil {
		h.Logger.Error("featured products", "err", err)
		http.Error(w, "something went wrong", http.StatusInternalServerError)
		return
	}
	h.render(w, r, "home.html", pageData{
		Title:        "Dilion Pet",
		ActiveNav:    "home",
		Products:     featured,
		Testimonials: defaultTestimonials(),
	})
}

func (h *Handlers) Shop(w http.ResponseWriter, r *http.Request) {
	f := parseFilter(r)
	products, total, err := h.Products.List(r.Context(), f)
	if err != nil {
		h.Logger.Error("list products", "err", err)
		http.Error(w, "something went wrong", http.StatusInternalServerError)
		return
	}
	pages := int(math.Ceil(float64(total) / float64(f.PerPage)))
	if pages < 1 {
		pages = 1
	}
	if f.Page > pages {
		f.Page = pages
	}
	from, to := 0, 0
	if total > 0 {
		from = (f.Page-1)*f.PerPage + 1
		to = from + len(products) - 1
	}
	data := pageData{
		Title:      "Shop — Dilion Pet",
		ActiveNav:  "shop",
		Products:   products,
		Filter:     f,
		Total:      total,
		TotalPages: pages,
		FromItem:   from,
		ToItem:     to,
	}
	if h.isHTMX(r) {
		h.render(w, r, "product-grid.html", data)
		return
	}
	h.render(w, r, "shop.html", data)
}

func (h *Handlers) ProductDetail(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	p, err := h.Products.GetByID(r.Context(), id)
	if err != nil || p == nil {
		http.NotFound(w, r)
		return
	}
	h.render(w, r, "product.html", pageData{
		Title:     p.Name + " — Dilion Pet",
		ActiveNav: "shop",
		Product:   p,
	})
}

func (h *Handlers) About(w http.ResponseWriter, r *http.Request) {
	h.render(w, r, "about.html", pageData{
		Title:     "About — Dilion Pet",
		ActiveNav: "about",
	})
}

func (h *Handlers) Testimonials(w http.ResponseWriter, r *http.Request) {
	h.render(w, r, "testimonials.html", pageData{
		Title:        "Stories — Dilion Pet",
		ActiveNav:    "stories",
		Testimonials: defaultTestimonials(),
	})
}

func (h *Handlers) CartPage(w http.ResponseWriter, r *http.Request) {
	h.render(w, r, "cart.html", pageData{
		Title:     "Cart — Dilion Pet",
		ActiveNav: "cart",
	})
}

func (h *Handlers) CheckoutPage(w http.ResponseWriter, r *http.Request) {
	h.render(w, r, "checkout.html", pageData{
		Title:     "Checkout — Dilion Pet",
		ActiveNav: "cart",
	})
}

func (h *Handlers) PlaceOrder(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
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
				Title:       "Checkout — Dilion Pet",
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
			Title:       "Checkout — Dilion Pet",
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
		case services.ErrOutOfStock:
			msg = "An item ran out of stock. Update your cart and try again."
		case services.ErrProductMissing:
			msg = "A product in your cart is no longer available."
		case services.ErrPriceMismatch:
			msg = "Prices changed since you added items. Open your cart and try checkout again."
		}
		h.render(w, r, "checkout.html", pageData{
			Title:       "Checkout — Dilion Pet",
			ActiveNav:   "cart",
			Error:       msg,
			FormName:    in.Name,
			FormEmail:   in.Email,
			FormPhone:   in.Phone,
			FormAddress: in.Address,
		})
		return
	}
	http.Redirect(w, r, "/order/"+order.ID, http.StatusSeeOther)
}

func (h *Handlers) OrderConfirm(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	order, err := h.Orders.GetByID(r.Context(), id)
	if err != nil || order == nil {
		http.NotFound(w, r)
		return
	}
	h.render(w, r, "order.html", pageData{
		Title:     "Order confirmed — Dilion Pet",
		Order:     order,
		ClearCart: true,
	})
}

func parseFilter(r *http.Request) models.ProductFilter {
	q := r.URL.Query()
	f := models.ProductFilter{
		Category: q.Get("category"),
		Search:   strings.TrimSpace(q.Get("q")),
		Page:     1,
		PerPage:  12,
	}
	if p, err := strconv.Atoi(q.Get("page")); err == nil && p > 0 {
		f.Page = p
	}
	if pp, err := strconv.Atoi(q.Get("per_page")); err == nil && pp > 0 && pp <= 48 {
		f.PerPage = pp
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
	if f.PerPage != 12 && f.PerPage > 0 {
		q.Set("per_page", strconv.Itoa(f.PerPage))
	}
	encoded := q.Encode()
	if encoded == "" {
		return "/shop"
	}
	return "/shop?" + encoded
}

func defaultTestimonials() []models.Testimonial {
	return []models.Testimonial{
		{Quote: "The Trail Fit harness finally stopped the chafing on our morning loops around Mayfair. Luna actually leans into walks now.", Name: "Tunde Adebayo", Detail: "Luna · Border Collie · Ile-Ife"},
		{Quote: "Dilion's kibble switched without tummy drama. Coat looks richer after three weeks — worth every naira.", Name: "Ngozi Okonkwo", Detail: "Otto · Labrador · Parakin"},
		{Quote: "The Cedar Nest is the only bed he doesn't drag across the floor. We bought it at the Aladanla store.", Name: "Ibrahim Yusuf", Detail: "Biscuit · Mixed breed · Ede Road"},
		{Quote: "Clicker kit made training feel calm instead of chaotic. Clear cues, happier dog, happier house.", Name: "Funke Adeyemi", Detail: "Nala · Shepherd mix · Mayfair"},
	}
}
