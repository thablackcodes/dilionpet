package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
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
	Puppies   *services.PuppyService
	Settings  *services.SettingsService
	Carts     *services.CartService
	Orders    *services.OrderService
	Sessions  *scs.SessionManager
	Tmpl      *template.Template
	TmplDir   string
	UploadDir string
	Reload    bool
	Logger    *slog.Logger
	// SiteURL is the public origin (https://www.dilionpet.com.ng). When empty the
	// request host is used instead.
	SiteURL string
	// GoogleVerification is the Search Console HTML-tag token, if configured.
	GoogleVerification string
	// GAMeasurementID enables the Google Analytics 4 snippet when set.
	GAMeasurementID string
	// IndexNowKey enables Bing/Yandex instant indexing when set.
	IndexNowKey string
	// Production gates outbound search-engine pings.
	Production bool

	LookupIP      *middleware.Limiter
	LookupEmail   *middleware.Limiter
	CheckoutLimit *middleware.Limiter
	RateLimit     *middleware.Limiter
	LoginLimit    *middleware.Limiter
	OrdersLive    *OrderHub
}

type pageData struct {
	Title               string
	ActiveNav           string
	CartCount           int
	Cart                *models.Cart
	Products            []models.Product
	Product             *models.Product
	Puppies             []models.Puppy
	Puppy               *models.Puppy
	AvailablePupCount   int
	PuppiesBannerKicker string
	PuppiesBannerTitle  string
	PuppiesBannerEmph   string
	PuppiesBannerLede   string
	Order               *models.Order
	Filter              models.ProductFilter
	WeightFacets        []models.WeightFacet
	AvailabilityFacets  []models.AvailabilityFacet
	ShopGroup           models.ShopGroup
	Featured            []models.Product
	Categories          []models.PetCategory
	Total               int
	TotalPages          int
	FromItem            int
	ToItem              int
	Flash               string
	Error               string
	FormName            string
	FormEmail           string
	FormPhone           string
	FormAddress         string
	ClearCart           bool
	Orders              []models.Order
	Testimonials        []models.Testimonial
	TransferAccount     models.TransferAccount
	Contact             models.ContactInfo
	Stores              []models.StoreLocation
	Store               models.StoreLocation
	Related             []models.Product
	Year                int

	// SEO metadata. Handlers may override any of these; render fills the rest.
	Description        string
	Canonical          string
	OGImage            string
	OGType             string
	NoIndex            bool
	JSONLD             []template.JS
	SiteURL            string
	GoogleVerification string
	GAMeasurementID    string
}

const defaultDescription = "DPK Petstore — pet food, gear, and everyday care in Ile-Ife, Osun State. Shop online or visit our Mayfair and Aladanla stores."

// baseURL returns the public origin used for canonical links, sitemaps and
// structured data. The configured SITE_URL wins; otherwise the request host is
// used so local development still produces working absolute URLs.
func (h *Handlers) baseURL(r *http.Request) string {
	if h.SiteURL != "" {
		return strings.TrimRight(h.SiteURL, "/")
	}
	scheme := "http"
	if r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
		scheme = "https"
	}
	if proto := strings.TrimSpace(strings.Split(r.Header.Get("X-Forwarded-Proto"), ",")[0]); proto != "" {
		scheme = strings.ToLower(proto)
	}
	host := r.Host
	if forwarded := strings.TrimSpace(strings.Split(r.Header.Get("X-Forwarded-Host"), ",")[0]); forwarded != "" {
		host = forwarded
	}
	if host == "" {
		host = "localhost"
	}
	return scheme + "://" + host
}

// canonicalURL keeps only the filters that change which products are listed and
// drops sort order and tracking parameters, so the same page is not indexed
// under several URLs.
func canonicalURL(base string, r *http.Request) string {
	query := url.Values{}
	for _, key := range []string{"group", "category", "q", "page", "min_price", "max_price", "min_weight", "max_weight", "availability"} {
		if value := strings.TrimSpace(r.URL.Query().Get(key)); value != "" {
			query.Set(key, value)
		}
	}
	path := r.URL.Path
	if path == "" {
		path = "/"
	}
	if encoded := query.Encode(); encoded != "" {
		return base + path + "?" + encoded
	}
	return base + path
}

// absoluteMediaURL turns a stored image path into a full URL for Open Graph and
// structured data.
func absoluteMediaURL(base, image string) string {
	image = strings.TrimSpace(image)
	if image == "" {
		return ""
	}
	if strings.HasPrefix(image, "http://") || strings.HasPrefix(image, "https://") {
		return image
	}
	if strings.HasPrefix(image, "/") {
		return base + image
	}
	return base + "/" + image
}

// jsonLD marshals a value for a JSON-LD script tag. json.Marshal escapes HTML
// characters, so product text cannot break out of the script element.
func jsonLD(v any) template.JS {
	encoded, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	return template.JS(encoded)
}

// siteJSONLD is the store identity and site search markup included on every
// page: it helps Google connect the domain, business name and two shop
// locations, and enables the sitelinks search box where Google chooses to show
// it.
func whatsappPhone(contact models.ContactInfo) string {
	phone := strings.TrimSpace(contact.WhatsApp)
	if strings.HasPrefix(phone, "0") {
		return "+234" + strings.TrimPrefix(phone, "0")
	}
	return phone
}

func postalAddress(raw string) map[string]any {
	return map[string]any{
		"@type":           "PostalAddress",
		"streetAddress":   raw,
		"addressLocality": "Ile-Ife",
		"addressRegion":   "Osun State",
		"addressCountry":  "NG",
	}
}

func siteJSONLD(base string, contact models.ContactInfo) []template.JS {
	logo := base + "/static/img/logo.png"
	phone := whatsappPhone(contact)
	address := postalAddress
	// Each shop is a LocalBusiness in its own right, so Google can match the
	// two physical stores. The first one doubles as the main business address.
	departments := make([]map[string]any, 0, len(contact.Locations))
	for _, loc := range contact.Locations {
		storeURL := base + "/stores/" + loc.Slug
		department := map[string]any{
			"@type":     "PetStore",
			"@id":       base + "/#store-" + loc.Slug,
			"name":      "DPK Petstore " + loc.Name,
			"address":   address(loc.Address),
			"telephone": phone,
			"url":       storeURL,
			"image":     logo,
			"parentOrganization": map[string]any{
				"@id": base + "/#store",
			},
		}
		if len(loc.OpeningHours) > 0 {
			department["openingHours"] = loc.OpeningHours
		}
		departments = append(departments, department)
	}
	store := map[string]any{
		"@context":           "https://schema.org",
		"@type":              "PetStore",
		"@id":                base + "/#store",
		"name":               "DPK Petstore",
		"alternateName":      "Dilion Pet Store & Kennel",
		"url":                base + "/",
		"logo":               logo,
		"image":              logo,
		"description":        defaultDescription,
		"email":              contact.Email,
		"telephone":          phone,
		"priceRange":         "₦₦",
		"currenciesAccepted": "NGN",
		"paymentAccepted":    "Cash, Bank Transfer",
		"areaServed":         "Ile-Ife, Osun State, Nigeria",
		"department":         departments,
	}
	if len(contact.Locations) > 0 {
		store["address"] = address(contact.Locations[0].Address)
	}
	site := map[string]any{
		"@context":  "https://schema.org",
		"@type":     "WebSite",
		"@id":       base + "/#website",
		"url":       base + "/",
		"name":      "DPK Petstore",
		"publisher": map[string]any{"@id": base + "/#store"},
		"potentialAction": map[string]any{
			"@type": "SearchAction",
			"target": map[string]any{
				"@type":       "EntryPoint",
				"urlTemplate": base + "/shop?q={search_term_string}",
			},
			"query-input": "required name=search_term_string",
		},
	}
	return []template.JS{jsonLD(store), jsonLD(site)}
}

func roundMoney(v float64) float64 {
	return math.Round(v*100) / 100
}

// annotatePackValue marks the cheapest per-unit bundle and how much each pack
// saves against buying single units, so the picker can show "Best value" and
// "Save N%" badges.
func annotatePackValue(packs []models.ProductPack, unitPrice float64) {
	if len(packs) == 0 || unitPrice <= 0 {
		return
	}
	best := 0.0
	for _, pack := range packs {
		per := pack.PerCan()
		if per <= 0 || per >= unitPrice {
			continue
		}
		if best == 0 || per < best {
			best = per
		}
	}
	for i := range packs {
		per := packs[i].PerCan()
		if per <= 0 || per >= unitPrice {
			continue
		}
		packs[i].SavePercent = int(math.Round((1 - per/unitPrice) * 100))
		if best > 0 && math.Abs(per-best) < 0.01 {
			packs[i].BestValue = true
		}
	}
}

// truncateText collapses whitespace and cuts text to a meta-description length
// without splitting a multi-byte character.
func truncateText(s string, limit int) string {
	s = strings.Join(strings.Fields(s), " ")
	runes := []rune(s)
	if limit <= 0 || len(runes) <= limit {
		return s
	}
	cut := runes[:limit]
	// Prefer ending on a word boundary.
	if idx := strings.LastIndex(string(cut), " "); idx > limit/2 {
		return strings.TrimRight(string(cut[:idx]), " ,.;:") + "…"
	}
	return strings.TrimRight(string(cut), " ,.;:") + "…"
}

func productListJSONLD(base string, products []models.Product) template.JS {
	if len(products) == 0 {
		return ""
	}
	items := make([]map[string]any, 0, len(products))
	for i, p := range products {
		items = append(items, map[string]any{
			"@type":    "ListItem",
			"position": i + 1,
			"url":      base + "/products/" + p.ID,
			"name":     p.Name,
		})
	}
	return jsonLD(map[string]any{
		"@context":        "https://schema.org",
		"@type":           "ItemList",
		"itemListElement": items,
	})
}

func productJSONLD(base, canonical string, p *models.Product) template.JS {
	if p == nil {
		return ""
	}
	images := make([]string, 0, len(p.Images)+1)
	addImage := func(raw string) {
		u := absoluteMediaURL(base, raw)
		if u == "" {
			return
		}
		for _, existing := range images {
			if existing == u {
				return
			}
		}
		images = append(images, u)
	}
	addImage(p.ImageURL)
	for _, img := range p.Images {
		addImage(img.ImageURL)
	}

	prices := []float64{p.SalePrice()}
	for _, size := range p.Sizes {
		prices = append(prices, p.Discounted(size.Price))
	}
	for _, vol := range p.Volumes {
		prices = append(prices, p.Discounted(vol.Price))
	}
	for _, pack := range p.Packs {
		prices = append(prices, p.Discounted(pack.Price))
	}
	for _, weight := range p.Weights {
		prices = append(prices, p.Discounted(weight.Price))
	}
	low, high := prices[0], prices[0]
	for _, price := range prices[1:] {
		if price < low {
			low = price
		}
		if price > high {
			high = price
		}
	}
	low, high = roundMoney(low), roundMoney(high)

	availability := "https://schema.org/OutOfStock"
	if p.InStock {
		availability = "https://schema.org/InStock"
	}
	seller := map[string]any{"@type": "Organization", "name": "DPK Petstore"}
	var offers map[string]any
	if high > low {
		offers = map[string]any{
			"@type":         "AggregateOffer",
			"priceCurrency": "NGN",
			"lowPrice":      low,
			"highPrice":     high,
			"offerCount":    len(prices),
			"availability":  availability,
			"url":           canonical,
			"seller":        seller,
		}
	} else {
		offers = map[string]any{
			"@type":         "Offer",
			"priceCurrency": "NGN",
			"price":         low,
			"availability":  availability,
			"itemCondition": "https://schema.org/NewCondition",
			"url":           canonical,
			"seller":        seller,
		}
	}
	product := map[string]any{
		"@context": "https://schema.org",
		"@type":    "Product",
		"@id":      canonical + "#product",
		"name":     p.Name,
		"sku":      p.ID,
		"url":      canonical,
		"category": p.Category.Label(),
		"brand":    map[string]any{"@type": "Brand", "name": "DPK Petstore"},
		"offers":   offers,
	}
	if p.Description != "" {
		product["description"] = p.Description
	}
	if len(images) > 0 {
		product["image"] = images
	}
	if p.RatingCount > 0 {
		product["aggregateRating"] = map[string]any{
			"@type":       "AggregateRating",
			"ratingValue": math.Round(p.RatingAvg*10) / 10,
			"reviewCount": p.RatingCount,
			"bestRating":  5,
			"worstRating": 1,
		}
	}
	return jsonLD(product)
}

func productBreadcrumbJSONLD(base, canonical string, p *models.Product) template.JS {
	if p == nil {
		return ""
	}
	return jsonLD(map[string]any{
		"@context": "https://schema.org",
		"@type":    "BreadcrumbList",
		"itemListElement": []map[string]any{
			{"@type": "ListItem", "position": 1, "name": "Home", "item": base + "/"},
			{"@type": "ListItem", "position": 2, "name": "Shop", "item": base + "/shop"},
			{"@type": "ListItem", "position": 3, "name": p.Category.Label(), "item": base + "/shop?category=" + url.QueryEscape(string(p.Category))},
			{"@type": "ListItem", "position": 4, "name": p.Name, "item": canonical},
		},
	})
}

func storeJSONLD(base string, loc models.StoreLocation, phone string) template.JS {
	storeURL := base + "/stores/" + loc.Slug
	store := map[string]any{
		"@context":  "https://schema.org",
		"@type":     "PetStore",
		"@id":       base + "/#store-" + loc.Slug,
		"name":      "DPK Petstore " + loc.Name,
		"url":       storeURL,
		"image":     base + "/static/img/logo.png",
		"telephone": phone,
		"address":   postalAddress(loc.Address),
		"parentOrganization": map[string]any{
			"@id": base + "/#store",
		},
	}
	if loc.MapURL != "" {
		store["hasMap"] = loc.MapURL
	}
	if len(loc.OpeningHours) > 0 {
		store["openingHours"] = loc.OpeningHours
	}
	return jsonLD(store)
}

func storeBreadcrumbJSONLD(base, canonical string, loc models.StoreLocation) template.JS {
	return jsonLD(map[string]any{
		"@context": "https://schema.org",
		"@type":    "BreadcrumbList",
		"itemListElement": []map[string]any{
			{"@type": "ListItem", "position": 1, "name": "Home", "item": base + "/"},
			{"@type": "ListItem", "position": 2, "name": "Stores", "item": base + "/stores"},
			{"@type": "ListItem", "position": 3, "name": "DPK Petstore " + loc.Name, "item": canonical},
		},
	})
}

func storeListJSONLD(base string, contact models.ContactInfo) template.JS {
	items := make([]map[string]any, 0, len(contact.Locations))
	for i, loc := range contact.Locations {
		items = append(items, map[string]any{
			"@type":    "ListItem",
			"position": i + 1,
			"url":      base + "/stores/" + loc.Slug,
			"name":     "DPK Petstore " + loc.Name,
		})
	}
	return jsonLD(map[string]any{
		"@context":        "https://schema.org",
		"@type":           "ItemList",
		"itemListElement": items,
	})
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
		"weightQuery": func(f models.ProductFilter, min, max float64) string {
			if min > 0 {
				f.MinWeightKg = &min
			} else {
				f.MinWeightKg = nil
			}
			if max > 0 {
				f.MaxWeightKg = &max
			} else {
				f.MaxWeightKg = nil
			}
			return buildShopQuery(f, 1)
		},
		"weightClearQuery": func(f models.ProductFilter) string {
			f.MinWeightKg, f.MaxWeightKg = nil, nil
			return buildShopQuery(f, 1)
		},
		"availabilityQuery": func(f models.ProductFilter, value string) string {
			f.Availability = value
			return buildShopQuery(f, 1)
		},
		"availabilityClearQuery": func(f models.ProductFilter) string {
			f.Availability = ""
			return buildShopQuery(f, 1)
		},
		"clearFiltersQuery": func(f models.ProductFilter) string {
			f.Availability = ""
			f.MinWeightKg, f.MaxWeightKg = nil, nil
			return buildShopQuery(f, 1)
		},
		// waLink builds a WhatsApp chat link with a pre-filled message so any
		// template (even ones that only receive a product) can offer help.
		"waLink": func(msg string) string {
			return models.DefaultContact().WhatsAppLink + "?text=" + url.QueryEscape(msg)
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
		"shopGroupLabel": func(id string) string {
			return models.ShopGroupByID(id).Label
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

	// SEO defaults. Page handlers can override the description, canonical and
	// Open Graph image; everything else is derived here.
	base := h.baseURL(r)
	data.SiteURL = base
	if data.Description == "" {
		data.Description = defaultDescription
	}
	if data.Canonical == "" {
		data.Canonical = canonicalURL(base, r)
	}
	if data.OGType == "" {
		data.OGType = "website"
	}
	if data.OGImage == "" {
		data.OGImage = base + "/static/img/sofa-pets.jpg?v=7"
	}
	// Private or transactional pages should never appear in search results.
	switch name {
	case "cart.html", "checkout.html", "order.html", "orders.html":
		data.NoIndex = true
	}
	data.GAMeasurementID = h.GAMeasurementID
	data.GoogleVerification = h.GoogleVerification
	// Store + WebSite markup belongs on every page; page-specific markup (for
	// example a Product) is appended by the handler.
	data.JSONLD = append(siteJSONLD(base, data.Contact), data.JSONLD...)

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

// Robots tells crawlers what to index and points them at the sitemap.
func (h *Handlers) Robots(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	fmt.Fprintf(w, `User-agent: *
Allow: /
Disallow: /admin
Disallow: /cart
Disallow: /checkout
Disallow: /orders
Disallow: /order/
Disallow: /search/
Disallow: /*?q=

Sitemap: %s/sitemap.xml
`, h.baseURL(r))
}

type sitemapEntry struct {
	Loc        string `xml:"loc"`
	LastMod    string `xml:"lastmod,omitempty"`
	ChangeFreq string `xml:"changefreq,omitempty"`
	Priority   string `xml:"priority,omitempty"`
}

type sitemapURLSet struct {
	XMLName xml.Name       `xml:"urlset"`
	XMLNS   string         `xml:"xmlns,attr"`
	URLs    []sitemapEntry `xml:"url"`
}

// Sitemap lists the pages Google should crawl: the main pages, shop sections,
// categories and every product.
func (h *Handlers) Sitemap(w http.ResponseWriter, r *http.Request) {
	base := h.baseURL(r)
	latest := time.Time{}
	if t, err := h.Products.LatestProductUpdate(r.Context()); err != nil {
		h.Logger.Error("sitemap lastmod", "err", err)
	} else {
		latest = t
	}
	lastmod := ""
	if !latest.IsZero() {
		lastmod = latest.Format("2006-01-02")
	}
	entries := []sitemapEntry{
		{Loc: base + "/", LastMod: lastmod, ChangeFreq: "daily", Priority: "1.0"},
		{Loc: base + "/shop", LastMod: lastmod, ChangeFreq: "daily", Priority: "0.9"},
		{Loc: base + "/stores", ChangeFreq: "monthly", Priority: "0.7"},
		{Loc: base + "/about", ChangeFreq: "monthly", Priority: "0.5"},
		{Loc: base + "/tips", ChangeFreq: "monthly", Priority: "0.6"},
		{Loc: base + "/reviews", ChangeFreq: "monthly", Priority: "0.5"},
	}
	for _, loc := range models.DefaultContact().Locations {
		entries = append(entries, sitemapEntry{
			Loc:        base + "/stores/" + loc.Slug,
			ChangeFreq: "monthly",
			Priority:   "0.7",
		})
	}
	seen := make(map[string]bool, len(entries))
	for _, entry := range entries {
		seen[entry.Loc] = true
	}
	add := func(loc, freq, priority string) {
		if loc == "" || seen[loc] {
			return
		}
		seen[loc] = true
		entries = append(entries, sitemapEntry{Loc: loc, ChangeFreq: freq, Priority: priority})
	}
	for _, group := range models.ShopGroups() {
		add(base+"/shop?group="+url.QueryEscape(group.ID), "weekly", "0.7")
	}
	categories, err := h.Products.SitemapCategories(r.Context())
	if err != nil {
		h.Logger.Error("sitemap categories", "err", err)
	}
	for _, category := range categories {
		add(base+"/shop?category="+url.QueryEscape(category), "weekly", "0.6")
	}
	products, err := h.Products.SitemapProducts(r.Context())
	if err != nil {
		h.Logger.Error("sitemap products", "err", err)
	}
	for _, product := range products {
		loc := base + "/products/" + product.ID
		if seen[loc] {
			continue
		}
		seen[loc] = true
		entry := sitemapEntry{Loc: loc, ChangeFreq: "weekly", Priority: "0.8"}
		modified := product.UpdatedAt
		if modified.IsZero() {
			modified = product.CreatedAt
		}
		if !modified.IsZero() {
			entry.LastMod = modified.Format("2006-01-02")
		}
		entries = append(entries, entry)
	}

	doc := sitemapURLSet{XMLNS: "http://www.sitemaps.org/schemas/sitemap/0.9", URLs: entries}
	body, err := xml.MarshalIndent(doc, "", "  ")
	if err != nil {
		h.Logger.Error("sitemap encode", "err", err)
		http.Error(w, "something went wrong", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	_, _ = w.Write([]byte(xml.Header))
	_, _ = w.Write(body)
}

func (h *Handlers) NotFound(w http.ResponseWriter, r *http.Request) {
	w.WriteHeader(http.StatusNotFound)
	h.render(w, r, "404.html", pageData{
		Title:       "Page not found — DPK Petstore",
		Description: "That page does not exist. Browse the DPK Petstore shop for pet food, supplies and everyday care in Ile-Ife.",
		NoIndex:     true,
	})
}

func (h *Handlers) Stores(w http.ResponseWriter, r *http.Request) {
	contact := models.DefaultContact()
	h.render(w, r, "stores.html", pageData{
		Title:       "Pet Shops in Ile-Ife — Mayfair & Aladanla | DPK Petstore",
		Description: "DPK Petstore has two shops in Ile-Ife, Osun State: Mayfair and Aladanla. Get directions, find the address, or chat on WhatsApp about stock.",
		ActiveNav:   "stores",
		Stores:      contact.Locations,
		JSONLD:      []template.JS{storeListJSONLD(h.baseURL(r), contact)},
	})
}

func (h *Handlers) StoreDetail(w http.ResponseWriter, r *http.Request) {
	slug := chi.URLParam(r, "id")
	contact := models.DefaultContact()
	loc, ok := contact.Store(slug)
	if !ok {
		h.NotFound(w, r)
		return
	}
	base := h.baseURL(r)
	canonical := base + "/stores/" + loc.Slug
	description := strings.TrimSpace(loc.Blurb)
	if description == "" {
		description = "Visit the DPK Petstore " + loc.Name + " store in Ile-Ife, Osun State for pet food, supplies and care."
	}
	h.render(w, r, "store.html", pageData{
		Title:       "DPK Petstore " + loc.Name + " — Pet Shop in Ile-Ife",
		Description: truncateText(description, 160),
		Canonical:   canonical,
		OGImage:     absoluteMediaURL(base, loc.MapURL),
		ActiveNav:   "stores",
		Store:       loc,
		Stores:      contact.Locations,
		JSONLD: []template.JS{
			storeJSONLD(base, loc, whatsappPhone(contact)),
			storeBreadcrumbJSONLD(base, canonical, loc),
		},
	})
}

func (h *Handlers) IndexNowKeyFile(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	_, _ = fmt.Fprint(w, h.IndexNowKey)
}

// pingIndexNow notifies Bing/Yandex instant indexing about the product URL
// after it is created or changed. It is a fire-and-forget POST with a timeout;
// failures are logged and never block the admin response.
func (h *Handlers) pingIndexNow(urls ...string) {
	if !h.Production || h.IndexNowKey == "" || h.SiteURL == "" || len(urls) == 0 {
		return
	}
	payload := map[string]any{
		"host":        strings.TrimSuffix(h.SiteURL, "/"),
		"key":         h.IndexNowKey,
		"keyLocation": strings.TrimSuffix(h.SiteURL, "/") + "/" + h.IndexNowKey + ".txt",
		"urlList":     urls,
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.indexnow.org/indexnow", bytes.NewReader(body))
		if err != nil {
			return
		}
		req.Header.Set("Content-Type", "application/json; charset=utf-8")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			h.Logger.Warn("indexnow ping", "err", err)
			return
		}
		defer resp.Body.Close()
		if resp.StatusCode >= 400 {
			h.Logger.Warn("indexnow ping status", "status", resp.StatusCode)
		}
	}()
}

func (h *Handlers) Home(w http.ResponseWriter, r *http.Request) {
	featured, err := h.Products.Featured(r.Context(), 5)
	if err != nil {
		h.Logger.Error("featured products", "err", err)
		http.Error(w, "something went wrong", http.StatusInternalServerError)
		return
	}
	h.render(w, r, "home.html", pageData{
		Title:        "DPK Petstore — Pet Food, Supplies & Care in Ile-Ife",
		Description:  "Shop pet food, toys, cages, grooming and health care in Ile-Ife, Osun State. DPK Petstore has two stores — Mayfair and Aladanla — plus online ordering.",
		ActiveNav:    "home",
		Products:     featured,
		Testimonials: defaultTestimonials(),
		OGImage:      h.baseURL(r) + "/static/img/sofa-pets.jpg?v=7",
		JSONLD:       []template.JS{productListJSONLD(h.baseURL(r), featured)},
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
	weightFacets, err := h.Products.WeightFacets(r.Context(), f)
	if err != nil {
		h.Logger.Error("weight facets", "err", err)
		weightFacets = nil
	}
	// Show every range once at least one weighted product exists, so the
	// choices do not jump around; empty ranges render disabled.
	hasWeighted := false
	for _, facet := range weightFacets {
		if facet.Count > 0 {
			hasWeighted = true
			break
		}
	}
	if !hasWeighted {
		weightFacets = nil
	}
	availabilityFacets, err := h.Products.AvailabilityFacets(r.Context(), f)
	if err != nil {
		h.Logger.Error("availability facets", "err", err)
		availabilityFacets = nil
	}
	hasAvailable := false
	for _, facet := range availabilityFacets {
		if facet.Count > 0 {
			hasAvailable = true
			break
		}
	}
	if !hasAvailable {
		availabilityFacets = nil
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
	title := "Shop Pet Food & Supplies in Ile-Ife"
	description := "Browse pet food, toys, cages, grooming, health care and accessories at DPK Petstore in Ile-Ife, Osun State. Order online or visit our Mayfair and Aladanla stores."
	if f.Search != "" {
		title = "Search results for “" + f.Search + "”"
		description = "Products matching “" + f.Search + "” at DPK Petstore in Ile-Ife."
	} else if f.Category != "" {
		categoryLabel := models.PetCategory(f.Category).Label()
		title = categoryLabel + " in Ile-Ife"
		description = "Shop " + strings.ToLower(categoryLabel) + " at DPK Petstore in Ile-Ife, Osun State. Order online or visit our Mayfair and Aladanla stores."
	} else if group.ID != "" {
		title = group.Label + " for Pets in Ile-Ife"
		if group.Lede != "" {
			description = group.Lede + " Shop " + strings.ToLower(group.Label) + " at DPK Petstore in Ile-Ife."
		}
	}
	data := pageData{
		Title:              title + " — DPK Petstore",
		Description:        description,
		ActiveNav:          "shop",
		Products:           products,
		Filter:             f,
		WeightFacets:       weightFacets,
		AvailabilityFacets: availabilityFacets,
		ShopGroup:          group,
		Featured:           featured,
		Total:              total,
		TotalPages:         page.TotalPages(total),
		FromItem:           from,
		ToItem:             to,
		// Internal search results are useful to shoppers but thin for Google;
		// keep them out of the index and let the real category pages rank.
		NoIndex: f.Search != "",
		JSONLD:  []template.JS{productListJSONLD(h.baseURL(r), products)},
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
		annotatePackValue(packs, p.SalePrice())
		p.Packs = packs
	}
	weights, err := h.Products.Weights(r.Context(), id)
	if err != nil {
		h.Logger.Error("product weights", "err", err)
	} else {
		selected := false
		for i := range weights {
			weights[i].Available = p.ProductStatus == models.StatusAvailable && p.WeightStockKg >= weights[i].StockKg(p.BagSizeKg)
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
	base := h.baseURL(r)
	canonical := base + "/products/" + p.ID
	description := strings.TrimSpace(p.Description)
	if description == "" {
		description = p.Name + " from DPK Petstore in Ile-Ife. Shop " + strings.ToLower(p.Category.Label()) + " online or visit our Mayfair and Aladanla stores."
	}
	ogImage := absoluteMediaURL(base, p.ImageURL)
	if ogImage == "" && len(p.Images) > 0 {
		ogImage = absoluteMediaURL(base, p.Images[0].ImageURL)
	}
	related, err := h.Products.Related(r.Context(), p.ID, p.Category, 4)
	if err != nil {
		h.Logger.Error("related products", "err", err)
	}
	h.render(w, r, "product.html", pageData{
		Title:       p.Name + " — " + p.Category.Label() + " | DPK Petstore",
		Description: truncateText(description, 160),
		Canonical:   canonical,
		OGImage:     ogImage,
		OGType:      "product",
		ActiveNav:   "shop",
		Product:     p,
		Related:     related,
		JSONLD: []template.JS{
			productJSONLD(base, canonical, p),
			productBreadcrumbJSONLD(base, canonical, p),
		},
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
		Title:       "About DPK Petstore — Pet Shop in Ile-Ife",
		Description: "Meet DPK Petstore, a family-run pet shop with stores in Mayfair and Aladanla, Ile-Ife. Pet food, supplies, grooming and friendly care advice.",
		ActiveNav:   "about",
	})
}

func (h *Handlers) Testimonials(w http.ResponseWriter, r *http.Request) {
	h.render(w, r, "testimonials.html", pageData{
		Title:        "Customer Reviews — DPK Petstore",
		Description:  "Read what pet owners in Ile-Ife say about DPK Petstore pet food, supplies and service.",
		ActiveNav:    "reviews",
		Testimonials: defaultTestimonials(),
	})
}

func (h *Handlers) PetTips(w http.ResponseWriter, r *http.Request) {
	h.render(w, r, "tips.html", pageData{
		Title:       "Pet Care Tips — DPK Petstore",
		Description: "Practical pet care guides from DPK Petstore in Ile-Ife: feeding, grooming, health and everyday care for dogs and cats.",
		ActiveNav:   "tips",
	})
}

func (h *Handlers) CartPage(w http.ResponseWriter, r *http.Request) {
	// Recommendations under the cart keep an empty cart from being a dead end.
	featured, err := h.Products.Featured(r.Context(), 4)
	if err != nil {
		h.Logger.Error("cart recommendations", "err", err)
		featured = nil
	}
	h.render(w, r, "cart.html", pageData{
		Title:     "Cart — DPK Petstore",
		ActiveNav: "cart",
		Products:  featured,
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
	if min := q.Get("min_weight"); min != "" {
		if v, err := strconv.ParseFloat(min, 64); err == nil && v >= 0 {
			f.MinWeightKg = &v
		}
	}
	if max := q.Get("max_weight"); max != "" {
		if v, err := strconv.ParseFloat(max, 64); err == nil && v > 0 {
			f.MaxWeightKg = &v
		}
	}
	if v := q.Get("availability"); v == "in_stock" || v == "out_of_stock" {
		f.Availability = v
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
	if f.MinWeightKg != nil {
		q.Set("min_weight", strconv.FormatFloat(*f.MinWeightKg, 'g', -1, 64))
	}
	if f.MaxWeightKg != nil {
		q.Set("max_weight", strconv.FormatFloat(*f.MaxWeightKg, 'g', -1, 64))
	}
	if f.Availability != "" {
		q.Set("availability", f.Availability)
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
