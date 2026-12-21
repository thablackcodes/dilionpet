package models

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
)

type PetCategory string

const (
	CategoryFood           PetCategory = "FOOD"
	CategoryToys           PetCategory = "TOYS"
	CategoryAccessories    PetCategory = "ACCESSORIES"
	CategoryGrooming       PetCategory = "GROOMING"
	CategoryHealthcare     PetCategory = "HEALTHCARE"
	CategoryBedding        PetCategory = "BEDDING"
	CategoryTraining       PetCategory = "TRAINING"
	CategorySupplement     PetCategory = "SUPPLEMENT"
	CategoryMultivitamin   PetCategory = "MULTIVITAMIN"
	CategoryTickTablet     PetCategory = "TICK_TABLET"
	CategoryTickSpray      PetCategory = "TICK_SPRAY"
	CategorySponge         PetCategory = "SPONGE"
	CategoryCannedFood     PetCategory = "CANNED_FOOD"
	CategoryDryFood        PetCategory = "DRY_FOOD"
	CategoryDogCarrier     PetCategory = "DOG_CARRIER"
	CategoryCages          PetCategory = "CAGES"
	CategoryCatLitterSand  PetCategory = "CAT_LITTER_SAND"
	CategoryCatLitterBox   PetCategory = "CAT_LITTER_BOX"
	CategoryCatAccessories PetCategory = "CAT_ACCESSORIES"
	CategoryCatDryFood     PetCategory = "CAT_DRY_FOOD"
	CategoryCatCannedFood  PetCategory = "CAT_CANNED_FOOD"
	CategoryDentalCare     PetCategory = "DENTAL_CARE"
	CategoryPetShampoo     PetCategory = "PET_SHAMPOO"
	CategoryPetsPerfume    PetCategory = "PETS_PERFUME"
	CategoryPetsSpray      PetCategory = "PETS_SPRAY"
)

func AllCategories() []PetCategory {
	return []PetCategory{
		CategoryFood, CategoryToys, CategoryAccessories,
		CategoryGrooming, CategoryHealthcare, CategoryBedding, CategoryTraining,
		CategorySupplement, CategoryMultivitamin, CategoryTickTablet, CategoryTickSpray,
		CategorySponge, CategoryCannedFood, CategoryDryFood,
		CategoryDogCarrier, CategoryCages,
		CategoryCatLitterSand, CategoryCatLitterBox, CategoryCatAccessories,
		CategoryCatDryFood, CategoryCatCannedFood, CategoryDentalCare, CategoryPetShampoo, CategoryPetsPerfume, CategoryPetsSpray,
	}
}

func (c PetCategory) Label() string {
	switch c {
	case CategoryFood:
		return "Food"
	case CategoryToys:
		return "Toys"
	case CategoryAccessories:
		return "Accessories"
	case CategoryGrooming:
		return "Grooming Kit"
	case CategoryHealthcare:
		return "Healthcare"
	case CategoryBedding:
		return "Bedding"
	case CategoryTraining:
		return "Training"
	case CategorySupplement:
		return "Supplement"
	case CategoryMultivitamin:
		return "Multivitamin"
	case CategoryTickTablet:
		return "Tick tablet"
	case CategoryTickSpray:
		return "Tick spray"
	case CategorySponge:
		return "Sponge"
	case CategoryCannedFood:
		return "Canned food"
	case CategoryDryFood:
		return "Dry food"
	case CategoryDogCarrier:
		return "Dogs carrier"
	case CategoryCages:
		return "Cages"
	case CategoryCatLitterSand:
		return "Cat litter sand"
	case CategoryCatLitterBox:
		return "Cat litter box"
	case CategoryCatAccessories:
		return "Cat accessories"
	case CategoryCatDryFood:
		return "Cat dry food"
	case CategoryCatCannedFood:
		return "Cat canned food"
	case CategoryDentalCare:
		return "Dental care"
	case CategoryPetShampoo:
		return "Pet shampoo"
	case CategoryPetsPerfume:
		return "Pets perfume"
	case CategoryPetsSpray:
		return "Pets spray"
	default:
		return prettifyCategory(string(c))
	}
}

// prettifyCategory turns a stored category token such as BIRD_CAGES into the
// shopper-facing label "Bird cages".
func prettifyCategory(raw string) string {
	s := strings.ToLower(strings.TrimSpace(strings.ReplaceAll(raw, "_", " ")))
	if s == "" {
		return ""
	}
	r := []rune(s)
	r[0] = unicode.ToUpper(r[0])
	return string(r)
}

func (c PetCategory) SupportsWeights() bool {
	return c == CategoryFood || c == CategoryDryFood || c == CategoryCatDryFood || c == CategoryCatLitterSand
}

func (c PetCategory) SupportsSizes() bool {
	return c == CategoryCages || c == CategoryBedding || c == CategoryAccessories || c == CategoryCatAccessories
}

func (c PetCategory) RequiresSizes() bool {
	return c == CategoryCages || c == CategoryBedding
}

func (c PetCategory) AccessorySizing() bool {
	return c == CategoryAccessories || c == CategoryCatAccessories
}

func (c PetCategory) SizeLegend() string {
	if c.AccessorySizing() {
		return "Sizes (optional)"
	}
	return "Product sizes"
}

func (c PetCategory) SizeHint() string {
	if c.AccessorySizing() {
		return "Add options only when this item comes in more than one size. Use millimetres for chains (3 mm, 4 mm), clothing sizes (M, L, XL), pack names (1 bag, half bag) or weights in kg (2.5 kg). Each option has its own price and stock. Leave this empty for one-size items."
	}
	return "Add each size with its own price and stock. Customers choose a size before adding to cart."
}

func (c PetCategory) SizePlaceholder() string {
	if c.AccessorySizing() {
		return "e.g. 3 mm, XL, 1 bag or 2.5 kg"
	}
	return "e.g. Medium · 90 × 60 cm"
}

func (c PetCategory) SupportsCans() bool {
	return c == CategoryCannedFood || c == CategoryCatCannedFood
}

// PackUnit is the word shoppers see for one unit inside a multi-unit pack.
// Canned food keeps the familiar "can"; every other category (tablets, treats,
// sachets) is sold as a "piece".
func (c PetCategory) PackUnit() string {
	if c.SupportsCans() {
		return "can"
	}
	return "piece"
}

func (c PetCategory) PackUnitPlural() string {
	if c.SupportsCans() {
		return "cans"
	}
	return "pieces"
}

func (c PetCategory) SupportsFlavors() bool {
	return c.SupportsCans()
}

func (c PetCategory) SupportsVolume() bool {
	return c == CategoryTickSpray || c == CategoryPetShampoo || c == CategoryPetsPerfume || c == CategoryPetsSpray
}

func (c PetCategory) Valid() bool {
	return c.IsBuiltin() || (len(c) <= 40 && regexp.MustCompile(`^[A-Z][A-Z0-9_]*$`).MatchString(string(c)))
}

// IsBuiltin reports whether the category ships with the store (as opposed to a
// custom category typed in by the admin).
func (c PetCategory) IsBuiltin() bool {
	return slices.Contains(AllCategories(), c)
}

type ProductStatus string

const (
	StatusAvailable  ProductStatus = "AVAILABLE"
	StatusSold       ProductStatus = "SOLD"
	StatusOutOfStock ProductStatus = "OUT_OF_STOCK"
)

func (s ProductStatus) Label() string {
	switch s {
	case StatusAvailable:
		return "In stock"
	case StatusSold:
		return "Sold"
	default:
		return "Out of stock"
	}
}

func (s ProductStatus) CanSell(qty int) bool {
	return s == StatusAvailable && qty > 0
}

type OrderStatus string

const (
	OrderAwaitingPayment OrderStatus = "AWAITING_PAYMENT"
	OrderPending         OrderStatus = "PENDING"
	OrderAccepted        OrderStatus = "ACCEPTED"
	OrderInTransit       OrderStatus = "IN_TRANSIT"
	OrderDelivered       OrderStatus = "DELIVERED"
)

func (s OrderStatus) Label() string {
	switch s {
	case OrderAwaitingPayment:
		return "Awaiting payment"
	case OrderPending:
		return "Pending"
	case OrderAccepted:
		return "Accepted"
	case OrderInTransit:
		return "In transit"
	case OrderDelivered:
		return "Delivered"
	default:
		return string(s)
	}
}

type PaymentStatus string

const (
	PaymentUnpaid   PaymentStatus = "UNPAID"
	PaymentPaid     PaymentStatus = "PAID"
	PaymentRefunded PaymentStatus = "REFUNDED"
)

func (s PaymentStatus) Label() string {
	switch s {
	case PaymentUnpaid:
		return "Unpaid"
	case PaymentPaid:
		return "Paid"
	case PaymentRefunded:
		return "Refunded"
	default:
		return string(s)
	}
}

type ProductImage struct {
	ID        string
	ProductID string
	Position  int
	ImageURL  string
}

// ProductPack is an optional multi-unit bundle (for example 6 cans or 10
// tablets) with its own price. Products without packs are sold at the base
// per-unit price.
type ProductPack struct {
	ID        string
	ProductID string
	Cans      int
	Price     float64
	// SavePercent and BestValue are filled in for the product page so the
	// picker can highlight the bundle that saves the most per unit.
	SavePercent int
	BestValue   bool
}

// PerCan returns the effective price of one unit inside the pack.
func (p ProductPack) PerCan() float64 {
	if p.Cans <= 0 {
		return 0
	}
	return p.Price / float64(p.Cans)
}

// ProductWeight is an optional weight option (for example 1kg or 3kg) with its
// own price. Products without weights are sold at the base per-unit price.
type ProductWeight struct {
	ID        string
	ProductID string
	Kg        float64
	// Label is the pack name shown to shoppers, e.g. "1 bag" or "Half bag".
	// Empty means the weight is shown on its own ("15 kg").
	Label     string
	Price     float64
	Available bool
	Selected  bool
}

// DisplayLabel is what customers see for a weight option.
func (w ProductWeight) DisplayLabel() string {
	if label := strings.TrimSpace(w.Label); label != "" {
		return label
	}
	return strconv.FormatFloat(w.Kg, 'g', -1, 64) + " kg"
}

// SoldAsBag is true when the option is named as a bag (or other pack name)
// instead of a plain kg size.
func (w ProductWeight) SoldAsBag() bool {
	return strings.TrimSpace(w.Label) != ""
}

// StockKg is how much dry-food stock one of these options uses, in kg. A
// plain kg option is its own size. A named bag ("Half bag", "1 bag") is a
// fraction of a full bag, so it needs the product's bag size.
func (w ProductWeight) StockKg(bagSizeKg float64) float64 {
	if label := strings.TrimSpace(w.Label); label != "" && bagSizeKg > 0 {
		return BagStockUnits(label) * bagSizeKg
	}
	return w.Kg
}

// BagPreset is the admin dropdown value that matches a stored pack name.
func (w ProductWeight) BagPreset() string {
	switch strings.ToLower(strings.TrimSpace(w.Label)) {
	case "1 bag", "1bag":
		return "1 bag"
	case "half bag", "1/2 bag", "½ bag":
		return "Half bag"
	case "quarter bag", "1/4 bag":
		return "Quarter bag"
	case "":
		return ""
	default:
		return "__custom__"
	}
}

// BagStockUnits is how much of the product stock one of these packs uses.
// 1 bag = 1, half bag = 0.5, quarter bag = 0.25. A custom name that starts
// with a number (e.g. "2 bags") uses that number; anything else uses 1.
func BagStockUnits(label string) float64 {
	switch strings.ToLower(strings.TrimSpace(label)) {
	case "1 bag", "1bag", "one bag":
		return 1
	case "half bag", "1/2 bag", "½ bag":
		return 0.5
	case "quarter bag", "1/4 bag":
		return 0.25
	}
	fields := strings.Fields(strings.TrimSpace(label))
	if len(fields) == 0 {
		return 1
	}
	n, err := strconv.ParseFloat(strings.ReplaceAll(fields[0], ",", ""), 64)
	if err != nil || n <= 0 || n > 999999.99 {
		return 1
	}
	return n
}

// StockKgForWeight is the kg a weight option removes from stock. Named bags
// are a fraction of the product's bag size; plain kg options are their size.
func StockKgForWeight(label string, kg, bagSizeKg float64) float64 {
	label = strings.TrimSpace(label)
	if label != "" && bagSizeKg > 0 {
		return BagStockUnits(label) * bagSizeKg
	}
	return kg
}

type ProductSize struct {
	Label    string  `json:"label"`
	Price    float64 `json:"price"`
	Quantity int     `json:"quantity"`
	Selected bool    `json:"-"`
}

// ProductVolume is one bottle size (10 ml, 20 ml) with its own price and stock.
type ProductVolume struct {
	ML       int     `json:"ml"`
	Price    float64 `json:"price"`
	Quantity int     `json:"quantity"`
	Selected bool    `json:"-"`
}

func (v ProductVolume) DisplayLabel() string {
	return strconv.Itoa(v.ML) + " ml"
}

// ExtraChoice is a named list the admin invented, e.g. Material: Cotton, Nylon.
type ExtraChoice struct {
	Name   string   `json:"name"`
	Values []string `json:"values"`
}

// ExtraPick is the value a customer chose for one extra option.
type ExtraPick struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

var reservedExtraNames = map[string]string{
	"size": "Sizes", "sizes": "Sizes",
	"color": "Colours", "colors": "Colours", "colour": "Colours", "colours": "Colours",
	"flavor": "Flavours", "flavors": "Flavours", "flavour": "Flavours", "flavours": "Flavours",
	"volume": "Volume", "ml": "Volume",
	"bag": "Bags / kg", "bags": "Bags / kg", "kg": "Bags / kg", "weight": "Bags / kg", "weights": "Bags / kg",
	"can": "Can packs", "cans": "Can packs", "pack": "Can packs", "packs": "Can packs",
}

// ContainsMarkup reports text that looks like HTML, JS, or a data URL payload.
func ContainsMarkup(s string) bool {
	if strings.ContainsAny(s, "<>`") {
		return true
	}
	lower := strings.ToLower(s)
	return strings.Contains(lower, "javascript:") || strings.Contains(lower, "data:text/html")
}

func choiceRuneOK(r rune) bool {
	switch r {
	case ' ', '-', '_', '.', '/', '+', '\'', '&', '(', ')', ',':
		return true
	}
	return unicode.IsLetter(r) || unicode.IsDigit(r)
}

// SafeChoiceLabel is for short shop labels: colours, flavours, sizes, pack
// names, and custom option values. HTML and scripts are rejected.
func SafeChoiceLabel(raw string, max int) (string, string) {
	s := strings.Join(strings.Fields(strings.TrimSpace(raw)), " ")
	if s == "" {
		return "", "this field cannot be empty"
	}
	if max <= 0 {
		max = 40
	}
	if len([]rune(s)) > max {
		return "", "must be " + strconv.Itoa(max) + " characters or fewer"
	}
	if ContainsMarkup(s) {
		return "", "HTML and scripts are not allowed"
	}
	for _, r := range s {
		if !choiceRuneOK(r) {
			return "", "use letters, numbers and simple punctuation only"
		}
	}
	return s, ""
}

// SafeShopText is for product name and description. Tags and scripts are
// rejected; ordinary punctuation is allowed.
func SafeShopText(raw string, max int, allowNewlines bool) (string, string) {
	s := strings.TrimSpace(raw)
	if allowNewlines {
		s = strings.ReplaceAll(s, "\r\n", "\n")
		s = strings.ReplaceAll(s, "\r", "\n")
	} else {
		s = strings.Join(strings.Fields(s), " ")
	}
	if ContainsMarkup(s) {
		return "", "HTML and scripts are not allowed"
	}
	for _, r := range s {
		if r == 0 || (r < 32 && r != '\n' && r != '\t') {
			return "", "this text contains characters that are not allowed"
		}
	}
	if max > 0 && len([]rune(s)) > max {
		return "", "must be " + strconv.Itoa(max) + " characters or fewer"
	}
	return s, ""
}

// NormalizeExtraName cleans a custom option label. Empty or reserved names
// (the built-in pills) are rejected so the admin uses the matching pill.
func NormalizeExtraName(raw string) (string, string) {
	name, err := SafeChoiceLabel(raw, 40)
	if err != "" {
		if strings.TrimSpace(raw) == "" {
			return "", "give the option a name, for example Material or Scent"
		}
		if err == "use letters, numbers and simple punctuation only" {
			return "", "option names can use letters, numbers, spaces and hyphens"
		}
		return "", err
	}
	for _, r := range name {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == ' ' || r == '-' || r == '_' {
			continue
		}
		return "", "option names can use letters, numbers, spaces and hyphens"
	}
	key := strings.ToLower(name)
	if builtIn, ok := reservedExtraNames[key]; ok {
		return "", "use the " + builtIn + " button for that option"
	}
	return name, ""
}

type Product struct {
	ID            string
	Name          string
	Description   string
	Size          string
	VolumeML      int
	Volumes       []ProductVolume
	Sizes         []ProductSize
	Flavors       []string
	Colors        []string
	ExtraChoices  []ExtraChoice
	ProductStatus ProductStatus
	Price         float64
	// DiscountPercent is the shop-wide sale percentage for this product
	// (0–90). The stored price stays the list price; Discounted and SalePrice
	// apply the reduction at display and checkout time.
	DiscountPercent int
	Quantity        int
	WeightStockKg   float64
	BagSizeKg       float64 // kg in one bag of dry food; 0 = not set
	PiecesPerPack   int     // pieces (tins) in one pack of canned food; 0 = not set
	Category        PetCategory
	PerKg           bool            // sold by weight; price is per kilogram
	ImageURL        string          // primary / thumbnail image
	Images          []ProductImage  // full gallery, ordered
	Packs           []ProductPack   // optional multi-unit packs
	Weights         []ProductWeight // optional weight options (kg)
	HasPacks        bool            // true when the product has packs
	HasWeights      bool            // true when the product has weight options
	InStock         bool            // true when at least one sellable unit can be fulfilled
	MinWeightKg     float64         // smallest configured weight option
	MinPackPerCan   float64         // cheapest pack price ÷ units; 0 when no packs
	Featured        bool
	CreatedAt       time.Time
	RatingAvg       float64 // 0 when no ratings yet
	RatingCount     int
	MyRating        int // current guest session's stars, 0 if none
}

func (p Product) IsNew() bool {
	return !p.CreatedAt.IsZero() && time.Since(p.CreatedAt) < 21*24*time.Hour
}

// HasDiscount reports whether the product is on sale.
func (p Product) HasDiscount() bool {
	return p.DiscountPercent > 0
}

// Discounted returns price after the product's percentage discount, rounded
// to whole naira like the rest of the shop. Prices that are not positive are
// returned unchanged so "no price yet" stays 0.
func (p Product) Discounted(price float64) float64 {
	if p.DiscountPercent <= 0 || price <= 0 {
		return price
	}
	return math.Round(price * float64(100-p.DiscountPercent) / 100)
}

// SalePrice is the product's base price after its discount.
func (p Product) SalePrice() float64 {
	return p.Discounted(p.Price)
}

// PackUnit is the single-unit name used by the pack picker ("can", "piece").
func (p Product) PackUnit() string {
	return p.Category.PackUnit()
}

func (p Product) PackUnitPlural() string {
	return p.Category.PackUnitPlural()
}

func (p Product) ExtraValues(name string) []string {
	for _, extra := range p.ExtraChoices {
		if strings.EqualFold(extra.Name, name) {
			return extra.Values
		}
	}
	return nil
}

// hasWeightOptions is true when the product is sold in bag sizes. The
// loaded Weights slice is not always present (list pages), so HasWeights
// from the query is the reliable signal.
func (p Product) hasWeightOptions() bool {
	return p.HasWeights || len(p.Weights) > 0
}

// BagStock is the dry-food stock in full bags. Without a bag size the stored
// kg is all we know, so it is returned as is.
func (p Product) BagStock() float64 {
	if p.BagSizeKg > 0 {
		return p.WeightStockKg / p.BagSizeKg
	}
	return p.WeightStockKg
}

// PackStock is the canned-food stock in packs. Stock is stored as pieces, so
// the pack size converts it back; without one the stored count is returned.
func (p Product) PackStock() float64 {
	if p.Category.SupportsCans() && p.PiecesPerPack > 0 {
		return float64(p.Quantity) / float64(p.PiecesPerPack)
	}
	return float64(p.Quantity)
}

// StockSummary is the admin-facing stock line with the stored count and, when
// the bag or pack size is known, the equivalent in bags or packs. The
// storefront only ever shows in stock / out of stock.
func (p Product) StockSummary() string {
	switch {
	case p.hasWeightOptions():
		out := formatStockCount(p.WeightStockKg) + " kg"
		if p.BagSizeKg > 0 {
			out += " (" + formatStockCount(p.BagStock()) + " bags)"
		}
		return out
	case p.Category.SupportsCans():
		out := formatStockCount(float64(p.Quantity)) + " pieces"
		if p.PiecesPerPack > 0 {
			out += " (" + formatStockCount(p.PackStock()) + " packs)"
		}
		return out
	case p.HasPacks:
		return formatStockCount(float64(p.Quantity)) + " pieces"
	case p.PerKg:
		return formatStockCount(float64(p.Quantity)) + " kg"
	default:
		return formatStockCount(float64(p.Quantity))
	}
}

// formatStockCount keeps at most two decimals and drops trailing zeroes, so
// 4.1666 packs reads as "4.17" and 15 bags as "15".
func formatStockCount(n float64) string {
	s := strconv.FormatFloat(n, 'f', 2, 64)
	s = strings.TrimRight(s, "0")
	s = strings.TrimRight(s, ".")
	if s == "" || s == "-0" {
		return "0"
	}
	return s
}

type Cart struct {
	ID        string
	SessionID string
	ExpiresAt time.Time
	CreatedAt time.Time
	UpdatedAt time.Time
	Items     []CartItem
}

func (c *Cart) ItemCount() int {
	n := 0
	for _, item := range c.Items {
		n += item.Quantity
	}
	return n
}

func (c *Cart) Subtotal() float64 {
	var total float64
	for _, item := range c.Items {
		total += item.LineTotal()
	}
	return total
}

type CartItem struct {
	ID        int
	CartID    string
	ProductID string
	Quantity  int
	Product   *Product
}

func (i CartItem) LineTotal() float64 {
	if i.Product == nil {
		return 0
	}
	return float64(i.Quantity) * i.Product.SalePrice()
}

type Order struct {
	ID              string
	Reference       string
	SessionID       string
	CustomerName    string
	CustomerEmail   string
	CustomerPhone   string
	DeliveryAddress string
	TotalAmount     float64
	Status          OrderStatus
	PaymentStatus   PaymentStatus
	PaymentReported bool
	PlacedAt        time.Time
	Items           []OrderItem
}

// AgeLabel is a short human duration since the order was placed, e.g.
// "18m", "3h 20m" or "2d 4h".
func (o Order) AgeLabel() string {
	if o.PlacedAt.IsZero() {
		return ""
	}
	d := time.Since(o.PlacedAt)
	if d < 0 {
		d = 0
	}
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 24*time.Hour:
		h, m := int(d.Hours()), int(d.Minutes())%60
		if m == 0 {
			return fmt.Sprintf("%dh", h)
		}
		return fmt.Sprintf("%dh %dm", h, m)
	default:
		days, h := int(d.Hours())/24, int(d.Hours())%24
		if h == 0 {
			return fmt.Sprintf("%dd", days)
		}
		return fmt.Sprintf("%dd %dh", days, h)
	}
}

// IsStalePending marks orders that have sat pending for over a day, so the
// admin list can call attention to them before they are deleted.
func (o Order) IsStalePending() bool {
	return o.Status == OrderPending && !o.PlacedAt.IsZero() && time.Since(o.PlacedAt) > 24*time.Hour
}

type OrderItem struct {
	ID           int
	OrderID      string
	ProductID    string
	Quantity     int
	CageSize     string
	VolumeML     int
	Flavor       string
	Color        string
	PackCans     int         // units per pack (0 = single unit / not a pack)
	WeightKg     float64     // kg per unit (0 = not sold by weight option)
	WeightLabel  string      // pack name shown at checkout ("1 bag"); empty = kg
	Extras       []ExtraPick // custom options chosen at checkout
	PricePerItem float64
	TotalPrice   float64
	Product      *Product
}

// DisplayWeight is the pack name on an order line.
func (i OrderItem) DisplayWeight() string {
	if i.WeightKg <= 0 {
		return ""
	}
	if label := strings.TrimSpace(i.WeightLabel); label != "" {
		return label
	}
	return strconv.FormatFloat(i.WeightKg, 'g', -1, 64) + " kg"
}

// DisplayVolume is the bottle size on an order line, e.g. "10 ml".
func (i OrderItem) DisplayVolume() string {
	if i.VolumeML <= 0 {
		return ""
	}
	return strconv.Itoa(i.VolumeML) + " ml"
}

// DisplayPack is the pack name on an order line, e.g. "6-can pack" or
// "10-piece pack". Products without a loaded category fall back to "pack".
func (i OrderItem) DisplayPack() string {
	if i.PackCans <= 0 {
		return ""
	}
	if i.Product == nil {
		return strconv.Itoa(i.PackCans) + "-pack"
	}
	return strconv.Itoa(i.PackCans) + "-" + i.Product.PackUnit() + " pack"
}

// ExtraSummary is "Material: Cotton · Scent: Rose" for order lines.
func (i OrderItem) ExtraSummary() string {
	parts := make([]string, 0, len(i.Extras))
	for _, extra := range i.Extras {
		if extra.Name == "" || extra.Value == "" {
			continue
		}
		parts = append(parts, extra.Name+": "+extra.Value)
	}
	return strings.Join(parts, " · ")
}

type ProductFilter struct {
	Category        string
	Group           string
	GroupCategories []string
	Search          string
	MinPrice        *float64
	MaxPrice        *float64
	MinWeightKg     *float64
	MaxWeightKg     *float64
	Availability    string // "in_stock", "out_of_stock", or "" for all
	Page            int
	PerPage         int
}

// ActiveFilterCount is the number of sidebar filter groups currently in use.
func (f ProductFilter) ActiveFilterCount() int {
	n := 0
	if f.Availability != "" {
		n++
	}
	if f.MinWeightKg != nil || f.MaxWeightKg != nil {
		n++
	}
	return n
}

// WeightFacet is one weight-range choice in the shop filter, with the number
// of products that fall in it. Max 0 means "and up".
type WeightFacet struct {
	Label  string
	Min    float64
	Max    float64
	Count  int
	Active bool
}

// WeightFacets are the ranges shoppers can filter by, matching how dry food
// and other weighted products are sized.
func WeightFacets() []WeightFacet {
	return []WeightFacet{
		{Label: "Under 100 g", Max: 0.1},
		{Label: "100 g – 500 g", Min: 0.1, Max: 0.5},
		{Label: "500 g – 2 kg", Min: 0.5, Max: 2},
		{Label: "2 – 5 kg", Min: 2, Max: 5},
		{Label: "5 – 15 kg", Min: 5, Max: 15},
		{Label: "15 kg & up", Min: 15},
	}
}

// AvailabilityFacet is one availability choice in the shop filter.
type AvailabilityFacet struct {
	Label  string // "In stock" / "Out of stock"
	Value  string // "in_stock" / "out_of_stock"
	Count  int
	Active bool
}

// AvailabilityFacets are the availability choices shoppers can filter by.
func AvailabilityFacets() []AvailabilityFacet {
	return []AvailabilityFacet{
		{Label: "In stock", Value: "in_stock"},
		{Label: "Out of stock", Value: "out_of_stock"},
	}
}

// ShopGroup is a shopper-facing aisle that can cover several product categories.
type ShopGroup struct {
	ID         string
	Label      string
	Categories []PetCategory
	Kicker     string
	Title      string
	Emph       string
	Lede       string
	Sticker    string
	Tone       string
	CTA        string
	CTAHref    string
}

func (g ShopGroup) CategoryStrings() []string {
	out := make([]string, 0, len(g.Categories))
	for _, c := range g.Categories {
		out = append(out, string(c))
	}
	return out
}

func ShopGroupAll() ShopGroup {
	return ShopGroup{
		ID:      "",
		Label:   "All",
		Kicker:  "For paws, claws & all",
		Title:   "Good things for",
		Emph:    "every pet.",
		Lede:    "Food, play, comfort, and everyday care for the animals who make a house feel like home.",
		Sticker: "Good days",
		CTA:     "Browse food",
		CTAHref: "/shop?group=food",
	}
}

func ShopGroups() []ShopGroup {
	return []ShopGroup{
		{
			ID:         "food",
			Label:      "Food",
			Categories: []PetCategory{CategoryFood, CategoryDryFood, CategoryCannedFood},
			Kicker:     "Bowls & bags",
			Title:      "Food for",
			Emph:       "hungry mouths.",
			Lede:       "Dry bags, cans, and treats — pick a pack that matches how they eat.",
			Sticker:    "Fill the bowl",
			Tone:       "food",
		},
		{
			ID:         "toys",
			Label:      "Toys",
			Categories: []PetCategory{CategoryToys},
			Kicker:     "Playtime",
			Title:      "Toys for",
			Emph:       "busy paws.",
			Lede:       "Chews, tugs, and things to throw around the house.",
			Sticker:    "Let’s play",
			Tone:       "toys",
		},
		{
			ID:         "beds",
			Label:      "Beds",
			Categories: []PetCategory{CategoryBedding},
			Kicker:     "Nap stations",
			Title:      "Beds for",
			Emph:       "long naps.",
			Lede:       "Soft spots in every size, from puppy corners to sofa thieves.",
			Sticker:    "Sleep well",
			Tone:       "beds",
		},
		{
			ID:         "accessories",
			Label:      "Accessories",
			Categories: []PetCategory{CategoryAccessories, CategoryGrooming, CategorySponge, CategoryTraining, CategoryPetShampoo, CategoryPetsPerfume, CategoryPetsSpray},
			Kicker:     "Walks & kits",
			Title:      "Collars, chains",
			Emph:       "& everyday kit.",
			Lede:       "Sizes in millimetres or M–XL, plus grooming bits for the bathroom shelf.",
			Sticker:    "Look sharp",
			Tone:       "accessories",
		},
		{
			ID:         "health",
			Label:      "Health",
			Categories: []PetCategory{CategoryHealthcare, CategorySupplement, CategoryMultivitamin, CategoryTickTablet, CategoryTickSpray, CategoryDentalCare},
			Kicker:     "Wellness",
			Title:      "Care for",
			Emph:       "their good days.",
			Lede:       "Tablets, sprays, vitamins, and dental care — the unglamorous stuff that matters.",
			Sticker:    "Stay well",
			Tone:       "health",
		},
		{
			ID:         "cats",
			Label:      "Cats",
			Categories: []PetCategory{CategoryCatLitterSand, CategoryCatLitterBox, CategoryCatAccessories, CategoryCatDryFood, CategoryCatCannedFood},
			Kicker:     "For whiskers",
			Title:      "The cat",
			Emph:       "aisle.",
			Lede:       "Litter, boxes, dry food, cans, and cat accessories in one place.",
			Sticker:    "Meow yes",
			Tone:       "cats",
		},
		{
			ID:         "cages",
			Label:      "Cages",
			Categories: []PetCategory{CategoryCages, CategoryDogCarrier},
			Kicker:     "Home & travel",
			Title:      "Cages and",
			Emph:       "carriers.",
			Lede:       "Pick a size that fits — from house cages to bags for the road.",
			Sticker:    "Safe travels",
			Tone:       "cages",
		},
	}
}

func ShopGroupByID(id string) ShopGroup {
	if id == "" {
		return ShopGroupAll()
	}
	for _, g := range ShopGroups() {
		if g.ID == id {
			return g
		}
	}
	return ShopGroup{}
}

func ShopGroupForCategory(category string) ShopGroup {
	for _, g := range ShopGroups() {
		for _, c := range g.Categories {
			if string(c) == category {
				return g
			}
		}
	}
	return ShopGroup{}
}

// ShopGroupsWithExtra returns the built-in aisles plus the custom categories
// mapped to them in the database. extra maps a category to a shop group id.
func ShopGroupsWithExtra(extra map[string]string) []ShopGroup {
	groups := ShopGroups()
	byID := make(map[string]*ShopGroup, len(groups))
	for i := range groups {
		byID[groups[i].ID] = &groups[i]
	}
	cats := make([]string, 0, len(extra))
	for c := range extra {
		cats = append(cats, c)
	}
	sort.Strings(cats)
	for _, c := range cats {
		g, ok := byID[extra[c]]
		if !ok || c == "" {
			continue
		}
		exists := false
		for _, existing := range g.Categories {
			if string(existing) == c {
				exists = true
				break
			}
		}
		if !exists {
			g.Categories = append(g.Categories, PetCategory(c))
		}
	}
	return groups
}

// ShopGroupForCategoryIn finds the aisle for a category in a prepared group
// list (including custom category mappings).
func ShopGroupForCategoryIn(groups []ShopGroup, category string) ShopGroup {
	for _, g := range groups {
		for _, c := range g.Categories {
			if string(c) == category {
				return g
			}
		}
	}
	return ShopGroup{}
}

// CategoriesWithExtra appends custom categories to the built-in list, skipping
// duplicates. The result is sorted inside each custom addition so admin menus
// stay stable.
func CategoriesWithExtra(base []PetCategory, extra []string) []PetCategory {
	seen := make(map[string]bool, len(base)+len(extra))
	for _, c := range base {
		seen[string(c)] = true
	}
	custom := make([]string, 0, len(extra))
	for _, c := range extra {
		if c != "" && !seen[c] {
			seen[c] = true
			custom = append(custom, c)
		}
	}
	sort.Strings(custom)
	out := make([]PetCategory, 0, len(base)+len(custom))
	out = append(out, base...)
	for _, c := range custom {
		out = append(out, PetCategory(c))
	}
	return out
}

type Testimonial struct {
	Quote  string
	Name   string
	Detail string
}

type StoreLocation struct {
	Name    string
	Slug    string
	Address string
	MapURL  string
	// Blurb is a short sentence shown on the store page.
	Blurb string
	// Hours is a human-readable line, e.g. "Mon–Sat, 8am–7pm".
	Hours string
	// OpeningHours uses schema.org syntax, e.g. "Mo-Sa 08:00-19:00".
	// Leave empty when the hours are not confirmed; the schema is then omitted.
	OpeningHours []string
}

type ContactInfo struct {
	Email           string
	WhatsApp        string
	WhatsAppLink    string
	TikTok          string
	TikTokHandle    string
	TikTokDog       string
	TikTokDogHandle string
	Facebook        string
	YouTube         string
	YouTubeHandle   string
	Locations       []StoreLocation
}

// Store returns the shop with the given URL slug.
func (c ContactInfo) Store(slug string) (StoreLocation, bool) {
	for _, loc := range c.Locations {
		if loc.Slug == slug {
			return loc, true
		}
	}
	return StoreLocation{}, false
}

func DefaultContact() ContactInfo {
	return ContactInfo{
		Email:           "Dillonpetkennelandstore@gmail.com",
		WhatsApp:        "09159945611",
		WhatsAppLink:    "https://wa.me/2349159945611",
		TikTok:          "https://www.tiktok.com/@petsstoreinileife",
		TikTokHandle:    "@petsstoreinileife",
		TikTokDog:       "https://www.tiktok.com/@dillonpetskennel",
		TikTokDogHandle: "@dillonpetskennel",
		Facebook:        "https://www.facebook.com/share/1CbxuB6jnW/",
		YouTube:         "https://youtube.com/@dillonpetkennelandstore",
		YouTubeHandle:   "@dillonpetkennelandstore",
		Locations: []StoreLocation{
			{
				Name:    "Mayfair",
				Slug:    "mayfair",
				Address: "Ojeyemih Shopping Complex, Mayfair Area, opposite BIG Choice Communication / ACE Supermarket, Ile-Ife, Osun State.",
				MapURL:  "https://share.google/WzHnXCt4DSXBnPrWl",
				Blurb:   "Our Mayfair shop is the one beside the shopping complex — pet food, grooming supplies, cages and the everyday things you run out of.",
				// TODO: add confirmed hours, e.g. Hours: "Mon–Sat, 8am–7pm",
				// and OpeningHours: []string{"Mo-Sa 08:00-19:00"}.
			},
			{
				Name:    "Aladanla",
				Slug:    "aladanla",
				Address: "Aladanla Line 3 junction, opposite Rot-k Plaza, Ile-Ife, Osun State.",
				MapURL:  "https://share.google/vXHHAoiK7Zq6h6DPW",
				Blurb:   "The Aladanla shop is at the Line 3 junction — same stock, same advice, closer to home if you are on that side of town.",
				// TODO: add confirmed hours here too.
			},
		},
	}
}

// TransferAccount is the store account used for manual bank transfer payments.
type TransferAccount struct {
	Name   string
	Number string
	Bank   string
}

func DefaultTransferAccount() TransferAccount {
	return TransferAccount{
		Name:   "Dillon-pet Store & Kennel - Dillon Store Mayfair Storee",
		Number: "4005695392",
		Bank:   "Moniepoint MFB",
	}
}
