package models

import (
	"time"
)

type PetCategory string

const (
	CategoryFood         PetCategory = "FOOD"
	CategoryToys         PetCategory = "TOYS"
	CategoryAccessories  PetCategory = "ACCESSORIES"
	CategoryGrooming     PetCategory = "GROOMING"
	CategoryHealthcare   PetCategory = "HEALTHCARE"
	CategoryBedding      PetCategory = "BEDDING"
	CategoryTraining     PetCategory = "TRAINING"
	CategorySupplement   PetCategory = "SUPPLEMENT"
	CategoryMultivitamin PetCategory = "MULTIVITAMIN"
	CategoryTickTablet   PetCategory = "TICK_TABLET"
	CategoryTickSpray    PetCategory = "TICK_SPRAY"
	CategorySponge       PetCategory = "SPONGE"
	CategoryCannedFood   PetCategory = "CANNED_FOOD"
	CategoryDryFood      PetCategory = "DRY_FOOD"
	CategoryDogCarrier   PetCategory = "DOG_CARRIER"
	CategoryCages        PetCategory = "CAGES"
)

func AllCategories() []PetCategory {
	return []PetCategory{
		CategoryFood, CategoryToys, CategoryAccessories,
		CategoryGrooming, CategoryHealthcare, CategoryBedding, CategoryTraining,
		CategorySupplement, CategoryMultivitamin, CategoryTickTablet, CategoryTickSpray,
		CategorySponge, CategoryCannedFood, CategoryDryFood,
		CategoryDogCarrier, CategoryCages,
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
		return "Grooming"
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
	default:
		return string(c)
	}
}

func (c PetCategory) Valid() bool {
	for _, cat := range AllCategories() {
		if c == cat {
			return true
		}
	}
	return false
}

type ProductStatus string

const (
	StatusAvailable  ProductStatus = "AVAILABLE"
	StatusSold       ProductStatus = "SOLD"
	StatusOutOfStock ProductStatus = "OUT_OF_STOCK"
)

func (s ProductStatus) Label() string {
	if s == StatusAvailable {
		return "In stock"
	}
	return "Out of stock"
}

func (s ProductStatus) CanSell(qty int) bool {
	return s == StatusAvailable && qty > 0
}

type OrderStatus string

const (
	OrderPending   OrderStatus = "PENDING"
	OrderAccepted  OrderStatus = "ACCEPTED"
	OrderInTransit OrderStatus = "IN_TRANSIT"
	OrderDelivered OrderStatus = "DELIVERED"
)

func (s OrderStatus) Label() string {
	switch s {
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

type Product struct {
	ID            string
	Name          string
	Description   string
	ProductStatus ProductStatus
	Price         float64
	Quantity      int
	Category      PetCategory
	PerKg         bool           // sold by weight; price is per kilogram
	ImageURL      string         // primary / thumbnail image
	Images        []ProductImage // full gallery, ordered
	Featured      bool
	CreatedAt     time.Time
	RatingAvg     float64 // 0 when no ratings yet
	RatingCount   int
	MyRating      int // current guest session's stars, 0 if none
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
	return float64(i.Quantity) * i.Product.Price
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
	PlacedAt        time.Time
	Items           []OrderItem
}

type OrderItem struct {
	ID           int
	OrderID      string
	ProductID    string
	Quantity     int
	PricePerItem float64
	TotalPrice   float64
	Product      *Product
}

type ProductFilter struct {
	Category string
	Search   string
	MinPrice *float64
	MaxPrice *float64
	Page     int
	PerPage  int
}

type Testimonial struct {
	Quote  string
	Name   string
	Detail string
}

type StoreLocation struct {
	Name    string
	Address string
	MapURL  string
}

type ContactInfo struct {
	Email        string
	WhatsApp     string
	WhatsAppLink string
	Locations    []StoreLocation
}

func DefaultContact() ContactInfo {
	return ContactInfo{
		Email:        "Dillonpetkennelandstore@gmail.com",
		WhatsApp:     "07087701706",
		WhatsAppLink: "https://wa.me/2347087701706",
		Locations: []StoreLocation{
			{
				Name:    "Mayfair",
				Address: "Ojeyemih Shopping Complex, Mayfair Area, opposite BIG Choice Communication / ACE Supermarket, Ile-Ife, Osun State.",
				MapURL:  "https://share.google/WzHnXCt4DSXBnPrWl",
			},
			{
				Name:    "Aladanla",
				Address: "Aladanla Line 3 junction, opposite Rot-k Plaza, Ile-Ife, Osun State.",
				MapURL:  "https://share.google/vXHHAoiK7Zq6h6DPW",
			},
		},
	}
}
