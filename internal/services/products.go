package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"unicode"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/pipthablack/dilionpet/internal/models"
	"github.com/pipthablack/dilionpet/internal/pagination"
)

var ErrInvalidRating = errors.New("rating must be 1–5")

// publicImageSQL is the photo the shop should load. Photos live in
// product_images (first row wins); older products fall back to the legacy
// image_data / image_url columns on the products row.
const publicImageSQL = `CASE
	WHEN EXISTS (SELECT 1 FROM product_images pi WHERE pi.product_id = p.id)
		THEN (SELECT '/media/products/' || pi2.id FROM product_images pi2 WHERE pi2.product_id = p.id ORDER BY pi2.position, pi2.created_at, pi2.id LIMIT 1)
	WHEN p.image_data IS NOT NULL THEN '/media/products/' || p.id
	ELSE COALESCE(p.image_url, '')
END`

const productSelect = `
	SELECT p.id, p.name, COALESCE(p.description,''), p.product_status, p.price, p.quantity,
	       p.weight_stock_kg,
	       p.category, COALESCE(p.size,''), p.sizes, p.volume_ml, p.per_kg, ` + publicImageSQL + `,
	       EXISTS (SELECT 1 FROM product_packs pp WHERE pp.product_id = p.id),
	       EXISTS (SELECT 1 FROM product_weights pw WHERE pw.product_id = p.id),
	       COALESCE((SELECT MIN(pw2.kg) FROM product_weights pw2 WHERE pw2.product_id = p.id), 0),
	       p.featured, p.created_at,
	       COALESCE(r.avg_stars, 0), COALESCE(r.cnt, 0)
	FROM products p
	LEFT JOIN (
		SELECT product_id, AVG(stars)::float8 AS avg_stars, COUNT(*)::int AS cnt
		FROM product_ratings
		GROUP BY product_id
	) r ON r.product_id = p.id
`

type ProductService struct {
	pool *pgxpool.Pool
}

func NewProductService(pool *pgxpool.Pool) *ProductService {
	return &ProductService{pool: pool}
}

func (s *ProductService) List(ctx context.Context, f models.ProductFilter) ([]models.Product, int, error) {
	page := pagination.Normalize(f.Page, f.PerPage, 15, 0)
	f.Page, f.PerPage = page.Number, page.Limit

	where := []string{"1=1"}
	args := []any{}
	i := 1

	if f.Category != "" {
		where = append(where, fmt.Sprintf("p.category = $%d", i))
		args = append(args, f.Category)
		i++
	}
	// Match each word independently, so word order, punctuation, and extra
	// whitespace do not hide products. Parameters never become LIKE wildcards.
	terms := strings.FieldsFunc(strings.ToLower(f.Search), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) })
	if len(terms) == 0 && strings.TrimSpace(f.Search) != "" {
		terms = []string{strings.ToLower(strings.TrimSpace(f.Search))}
	}
	for _, term := range terms {
		where = append(where, fmt.Sprintf("(strpos(lower(concat_ws(' ', p.name, p.description, replace(p.category::text, '_', ' '))), $%d) > 0 OR strpos(regexp_replace(lower(p.name), '[^[:alnum:]]', '', 'g'), $%d) > 0)", i, i))
		args = append(args, term)
		i++
	}
	if f.MinPrice != nil {
		where = append(where, fmt.Sprintf("p.price >= $%d", i))
		args = append(args, *f.MinPrice)
		i++
	}
	if f.MaxPrice != nil {
		where = append(where, fmt.Sprintf("p.price <= $%d", i))
		args = append(args, *f.MaxPrice)
		i++
	}

	clause := strings.Join(where, " AND ")

	var total int
	countQ := "SELECT COUNT(*) FROM products p WHERE " + clause
	if err := s.pool.QueryRow(ctx, countQ, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	// Prefer product names over description-only matches, especially in suggestions.
	orderBy := "p.featured DESC, p.name ASC, p.id ASC"
	if len(terms) > 0 {
		needle := strings.Join(strings.Fields(strings.ToLower(f.Search)), " ")
		args = append(args, needle)
		orderBy = fmt.Sprintf("(lower(p.name) = $%d) DESC, (strpos(lower(p.name), $%d) > 0) DESC, ", i, i) + orderBy
		i++
	}
	args = append(args, f.PerPage, page.Offset())
	listQ := fmt.Sprintf(`%s
		WHERE %s
		ORDER BY %s
		LIMIT $%d OFFSET $%d
	`, productSelect, clause, orderBy, i, i+1)

	rows, err := s.pool.Query(ctx, listQ, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	products, err := scanProducts(rows)
	return products, total, err
}

func (s *ProductService) Featured(ctx context.Context, limit int) ([]models.Product, error) {
	if limit < 1 {
		limit = 4
	}
	rows, err := s.pool.Query(ctx, productSelect+`
		WHERE p.featured = TRUE AND p.product_status = 'AVAILABLE'
		ORDER BY p.created_at DESC
		LIMIT $1
	`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanProducts(rows)
}

func (s *ProductService) GetByID(ctx context.Context, id string) (*models.Product, error) {
	row := s.pool.QueryRow(ctx, productSelect+` WHERE p.id = $1`, id)
	p, err := scanProduct(row)
	if err == pgx.ErrNoRows {
		return nil, nil
	}
	return p, err
}

func (s *ProductService) GetMyRating(ctx context.Context, productID, sessionID string) (int, error) {
	if productID == "" || sessionID == "" {
		return 0, nil
	}
	var stars int
	err := s.pool.QueryRow(ctx, `
		SELECT stars FROM product_ratings WHERE product_id = $1 AND session_id = $2
	`, productID, sessionID).Scan(&stars)
	if err == pgx.ErrNoRows {
		return 0, nil
	}
	return stars, err
}

// Rate upserts a guest session rating for a product and returns fresh aggregates.
func (s *ProductService) Rate(ctx context.Context, productID, sessionID string, stars int) (*models.Product, error) {
	if stars < 1 || stars > 5 {
		return nil, ErrInvalidRating
	}
	if productID == "" || sessionID == "" {
		return nil, ErrInvalidRating
	}

	var exists bool
	if err := s.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM products WHERE id = $1)`, productID).Scan(&exists); err != nil {
		return nil, err
	}
	if !exists {
		return nil, nil
	}

	_, err := s.pool.Exec(ctx, `
		INSERT INTO product_ratings (id, product_id, session_id, stars)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (product_id, session_id)
		DO UPDATE SET stars = EXCLUDED.stars, updated_at = NOW()
	`, uuid.NewString(), productID, sessionID, stars)
	if err != nil {
		return nil, err
	}

	p, err := s.GetByID(ctx, productID)
	if err != nil || p == nil {
		return p, err
	}
	p.MyRating = stars
	return p, nil
}

// SeedIfEmpty ensures the demo catalog exists: inserts any missing products by name
// and reprices legacy USD-scale rows.
func (s *ProductService) SeedIfEmpty(ctx context.Context) error {
	seeds := demoCatalog()

	var maxPrice float64
	if err := s.pool.QueryRow(ctx, `SELECT COALESCE(MAX(price), 0) FROM products`).Scan(&maxPrice); err != nil {
		return err
	}
	reprice := maxPrice > 0 && maxPrice < 1000

	for _, p := range seeds {
		var exists bool
		err := s.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM products WHERE name = $1)`, p.Name).Scan(&exists)
		if err != nil {
			return err
		}
		if exists {
			if reprice {
				if _, err := s.pool.Exec(ctx, `UPDATE products SET price = $2 WHERE name = $1`, p.Name, p.Price); err != nil {
					return err
				}
			}
			continue
		}
		id := uuid.NewString()
		_, err = s.pool.Exec(ctx, `
			INSERT INTO products (id, name, description, price, quantity, category, image_url, featured, product_status)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,'AVAILABLE')
		`, id, p.Name, p.Description, p.Price, p.Quantity, string(p.Category), p.ImageURL, p.Featured)
		if err != nil {
			return fmt.Errorf("seed product %s: %w", p.Name, err)
		}
		if p.ImageURL != "" {
			_, err = s.pool.Exec(ctx, `
				INSERT INTO product_images (id, product_id, position, image_data, image_mime, image_url)
				VALUES ($1,$2,0,NULL,NULL,$3)
			`, newImageID(), id, p.ImageURL)
			if err != nil {
				return fmt.Errorf("seed image %s: %w", p.Name, err)
			}
		}
	}
	return nil
}

func demoCatalog() []models.Product {
	return []models.Product{
		// Food
		{Name: "Pasture Bowl Grain-Free Kibble", Description: "Protein-forward kibble with salmon and sweet potato. Steady energy for active dogs.", Price: 28500, Quantity: 40, Category: models.CategoryFood, ImageURL: "https://images.unsplash.com/photo-1589924691995-400dc9ecc119?w=800&q=80", Featured: true},
		{Name: "Sunday Slow Feeder Bowl", Description: "Puzzle ridges that stretch mealtime and settle fast eaters.", Price: 11000, Quantity: 50, Category: models.CategoryFood, ImageURL: "https://images.unsplash.com/photo-1583337130417-3346a1be7dee?w=800&q=80", Featured: false},
		{Name: "Ile-Ife Chicken & Rice Adult Meal", Description: "Balanced dry food for everyday adult dogs. Local favourite bag size.", Price: 22000, Quantity: 55, Category: models.CategoryFood, ImageURL: "https://images.unsplash.com/photo-1568640347023-a616a30bc3bd?w=800&q=80", Featured: true},
		{Name: "Puppy Starter Soft Bites", Description: "Soft training-size bites for teething pups and first months.", Price: 14500, Quantity: 48, Category: models.CategoryFood, ImageURL: "https://images.unsplash.com/photo-1589923188900-85dae523342b?w=800&q=80", Featured: false},
		{Name: "Wet Food Tins — Beef Trio", Description: "Three tins of rich beef stew. Mix with kibble or serve alone.", Price: 9000, Quantity: 70, Category: models.CategoryFood, ImageURL: "https://images.unsplash.com/photo-1623387642416-3db43a6c0a9d?w=800&q=80", Featured: false},
		{Name: "Dental Care Chew Sticks (Pack of 7)", Description: "Weekly dental chews that scrub plaque while they snack.", Price: 7500, Quantity: 65, Category: models.CategoryFood, ImageURL: "https://images.unsplash.com/photo-1583511655826-05700d52f4d9?w=800&q=80", Featured: false},

		// Toys
		{Name: "Coastal Chew Rope", Description: "Durable cotton rope for tug and dental play. Built for medium to large jaws.", Price: 6500, Quantity: 80, Category: models.CategoryToys, ImageURL: "https://images.unsplash.com/photo-1535294435445-d7249524ef2e?w=800&q=80", Featured: true},
		{Name: "Moss Ball Squeaker", Description: "Soft plush with gentle squeak. Indoor fetch without the chaos.", Price: 4500, Quantity: 90, Category: models.CategoryToys, ImageURL: "https://images.unsplash.com/photo-1583511655857-d19b40a7a54e?w=800&q=80", Featured: false},
		{Name: "Rubber Kong-Style Chew", Description: "Stuffable tough rubber toy for power chewers and treat puzzles.", Price: 8500, Quantity: 60, Category: models.CategoryToys, ImageURL: "https://images.unsplash.com/photo-1601758124510-52d02ddb7cbd?w=800&q=80", Featured: false},
		{Name: "Flying Disc — Yard Gold", Description: "Soft-edge flying disc for evening fetches in open yards.", Price: 5500, Quantity: 75, Category: models.CategoryToys, ImageURL: "https://images.unsplash.com/photo-1558788353-f76d92427f16?w=800&q=80", Featured: false},
		{Name: "Tug Ring Duo", Description: "Twin rings for two-person tug games. Soft on teeth, strong on pull.", Price: 7000, Quantity: 58, Category: models.CategoryToys, ImageURL: "https://images.unsplash.com/photo-1615751072497-5f5169febe17?w=800&q=80", Featured: false},
		{Name: "Plush Squeaky Chicken", Description: "Classic barnyard squeaker. Washable cover for messy play.", Price: 5000, Quantity: 85, Category: models.CategoryToys, ImageURL: "https://images.unsplash.com/photo-1548199973-03cce0bbc87b?w=800&q=80", Featured: false},

		// Accessories
		{Name: "Trail Leash — Olive Weave", Description: "Soft-hand nylon leash with brass hardware. Six-foot everyday companion.", Price: 12500, Quantity: 55, Category: models.CategoryAccessories, ImageURL: "https://images.unsplash.com/photo-1601758228041-f3b2795255f1?w=800&q=80", Featured: true},
		{Name: "Harness — Trail Fit", Description: "Padded chest harness with reflective trim for dawn walks.", Price: 18500, Quantity: 40, Category: models.CategoryAccessories, ImageURL: "https://images.unsplash.com/photo-1544568100-847a948585b9?w=800&q=80", Featured: false},
		{Name: "Classic Collar — Black & Gold", Description: "Adjustable nylon collar with yellow stitch detail. DPK Petstore colours.", Price: 6500, Quantity: 70, Category: models.CategoryAccessories, ImageURL: "https://images.unsplash.com/photo-1516734212186-a967f81ad0d7?w=800&q=80", Featured: true},
		{Name: "Retractable Walk Lead 5m", Description: "One-hand brake lead for pavement strolls around Mayfair.", Price: 14000, Quantity: 42, Category: models.CategoryAccessories, ImageURL: "https://images.unsplash.com/photo-1587300003388-59208cc962cb?w=800&q=80", Featured: false},
		{Name: "ID Tag Engraving Kit", Description: "Bone-shaped tag plus spare split rings for name and WhatsApp number.", Price: 3500, Quantity: 100, Category: models.CategoryAccessories, ImageURL: "https://images.unsplash.com/photo-1450778869180-41d0601e046e?w=800&q=80", Featured: false},
		{Name: "Travel Water Bottle & Bowl", Description: "Portable bottle with flip bowl lid for hot Ile-Ife afternoons.", Price: 9500, Quantity: 50, Category: models.CategoryAccessories, ImageURL: "https://images.unsplash.com/photo-1601758125946-6ec2ef9d6e8a?w=800&q=80", Featured: false},

		// Grooming
		{Name: "River Mist Shampoo", Description: "Gentle botanical wash for itch-prone coats. Light cedar scent.", Price: 8500, Quantity: 60, Category: models.CategoryGrooming, ImageURL: "https://images.unsplash.com/photo-1516734212186-a967f81ad0d7?w=800&q=80", Featured: false},
		{Name: "Coat Brush Duo", Description: "Slicker and bristle pair for weekly deshedding rituals.", Price: 7500, Quantity: 70, Category: models.CategoryGrooming, ImageURL: "https://images.unsplash.com/photo-1477884213360-7e9d7dcc1e48?w=800&q=80", Featured: false},
		{Name: "Nail Clipper & File Set", Description: "Safety-guard clippers with emery file for tidy paws.", Price: 6000, Quantity: 55, Category: models.CategoryGrooming, ImageURL: "https://images.unsplash.com/photo-1516734212186-a967f81ad0d7?w=800&q=80", Featured: false},
		{Name: "Ear Clean Wipe Pack", Description: "Gentle ear wipes for weekly clean-ups after dusty walks.", Price: 4500, Quantity: 80, Category: models.CategoryGrooming, ImageURL: "https://images.unsplash.com/photo-1583511655826-05700d52f4d9?w=800&q=80", Featured: false},
		{Name: "Deshed Blade Tool", Description: "Undercoat rake that cuts shed season mess in half.", Price: 12000, Quantity: 38, Category: models.CategoryGrooming, ImageURL: "https://images.unsplash.com/photo-1544568100-847a948585b9?w=800&q=80", Featured: false},
		{Name: "Paw Balm Tin", Description: "Natural balm for cracked pads on hot asphalt.", Price: 5500, Quantity: 64, Category: models.CategoryGrooming, ImageURL: "https://images.unsplash.com/photo-1583511655857-d19b40a7a54e?w=800&q=80", Featured: false},

		// Healthcare
		{Name: "Daily Joint Soft Chews", Description: "Glucosamine and omega support for aging hips and playful leaps.", Price: 15500, Quantity: 45, Category: models.CategoryHealthcare, ImageURL: "https://images.unsplash.com/photo-1450778869180-41d0601e046e?w=800&q=80", Featured: false},
		{Name: "Tick & Flea Spot-On (3 doses)", Description: "Monthly protection pack sized for medium dogs.", Price: 18000, Quantity: 40, Category: models.CategoryHealthcare, ImageURL: "https://images.unsplash.com/photo-1623387642416-3db43a6c0a9d?w=800&q=80", Featured: true},
		{Name: "Dewormer Tablets (Box)", Description: "Vet-style deworming tablets. Follow pack guidance by weight.", Price: 6500, Quantity: 72, Category: models.CategoryHealthcare, ImageURL: "https://images.unsplash.com/photo-1589923188900-85dae523342b?w=800&q=80", Featured: false},
		{Name: "Multivitamin Soft Chews", Description: "Daily vitamins for coat shine and steady appetite.", Price: 12500, Quantity: 50, Category: models.CategoryHealthcare, ImageURL: "https://images.unsplash.com/photo-1568640347023-a616a30bc3bd?w=800&q=80", Featured: false},
		{Name: "First Aid Wound Spray", Description: "Antiseptic spray for minor scrapes after rough play.", Price: 7000, Quantity: 45, Category: models.CategoryHealthcare, ImageURL: "https://images.unsplash.com/photo-1601758124510-52d02ddb7cbd?w=800&q=80", Featured: false},
		{Name: "Calming Aid Chews", Description: "Travel and fireworks calm support. Soft chews, mild formula.", Price: 13500, Quantity: 36, Category: models.CategoryHealthcare, ImageURL: "https://images.unsplash.com/photo-1583511655826-05700d52f4d9?w=800&q=80", Featured: false},

		// Bedding
		{Name: "Cedar Nest Orthopedic Bed", Description: "Supportive foam nest with washable cover. Calm corners for deep rest.", Price: 48000, Quantity: 25, Category: models.CategoryBedding, ImageURL: "https://images.unsplash.com/photo-1548199973-03cce0bbc87b?w=800&q=80", Featured: true},
		{Name: "Calm Night Blanket", Description: "Weighted-feel fleece throw for crate and couch comfort.", Price: 22000, Quantity: 30, Category: models.CategoryBedding, ImageURL: "https://images.unsplash.com/photo-1561037404-61cd46aa615b?w=800&q=80", Featured: false},
		{Name: "Cool Mat — Large", Description: "Self-cooling gel mat for hot season naps.", Price: 16500, Quantity: 35, Category: models.CategoryBedding, ImageURL: "https://images.unsplash.com/photo-1601758228041-f3b2795255f1?w=800&q=80", Featured: false},
		{Name: "Crate Cushion Pad", Description: "Washable crate pad that fits standard medium kennels.", Price: 14000, Quantity: 40, Category: models.CategoryBedding, ImageURL: "https://images.unsplash.com/photo-1583337130417-3346a1be7dee?w=800&q=80", Featured: false},
		{Name: "Raised Cot Bed", Description: "Elevated mesh cot that keeps air flowing underneath.", Price: 32000, Quantity: 22, Category: models.CategoryBedding, ImageURL: "https://images.unsplash.com/photo-1535294435445-d7249524ef2e?w=800&q=80", Featured: false},
		{Name: "Puppy Play Pen Mat", Description: "Waterproof play-pen floor mat. Wipe clean after accidents.", Price: 18500, Quantity: 28, Category: models.CategoryBedding, ImageURL: "https://images.unsplash.com/photo-1544568100-847a948585b9?w=800&q=80", Featured: false},

		// Training
		{Name: "Focus Clicker Kit", Description: "Clicker plus treat pouch for clear, kind training sessions.", Price: 9500, Quantity: 35, Category: models.CategoryTraining, ImageURL: "https://images.unsplash.com/photo-1587300003388-59208cc962cb?w=800&q=80", Featured: false},
		{Name: "Training Treat Pouch Belt", Description: "Hands-free pouch that clips to any belt or waistband.", Price: 8000, Quantity: 48, Category: models.CategoryTraining, ImageURL: "https://images.unsplash.com/photo-1601758125946-6ec2ef9d6e8a?w=800&q=80", Featured: false},
		{Name: "Long Line Recall Lead 10m", Description: "Light long line for park recall practice with space to run.", Price: 11500, Quantity: 33, Category: models.CategoryTraining, ImageURL: "https://images.unsplash.com/photo-1601758228041-f3b2795255f1?w=800&q=80", Featured: false},
		{Name: "Whistle & Lanyard Set", Description: "Silent-style training whistle with adjustable lanyard.", Price: 4500, Quantity: 60, Category: models.CategoryTraining, ImageURL: "https://images.unsplash.com/photo-1558788353-f76d92427f16?w=800&q=80", Featured: false},
		{Name: "Target Stick Trainer", Description: "Telescopic target stick for shaping tricks and precise cues.", Price: 6500, Quantity: 40, Category: models.CategoryTraining, ImageURL: "https://images.unsplash.com/photo-1615751072497-5f5169febe17?w=800&q=80", Featured: false},
		{Name: "Puppy Potty Training Pads (20)", Description: "Absorbent pads for indoor housetraining weeks.", Price: 8500, Quantity: 55, Category: models.CategoryTraining, ImageURL: "https://images.unsplash.com/photo-1561037404-61cd46aa615b?w=800&q=80", Featured: false},
	}
}

type scannable interface {
	Scan(dest ...any) error
}

func scanProduct(row scannable) (*models.Product, error) {
	var p models.Product
	var status, category string
	var sizes []byte
	err := row.Scan(
		&p.ID, &p.Name, &p.Description, &status, &p.Price, &p.Quantity, &p.WeightStockKg,
		&category, &p.Size, &sizes, &p.VolumeML, &p.PerKg, &p.ImageURL, &p.HasPacks, &p.HasWeights,
		&p.MinWeightKg,
		&p.Featured, &p.CreatedAt,
		&p.RatingAvg, &p.RatingCount,
	)
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(sizes, &p.Sizes); err != nil {
		return nil, err
	}
	p.ProductStatus = models.ProductStatus(status)
	p.Category = models.PetCategory(category)
	p.InStock = p.ProductStatus == models.StatusAvailable && p.Quantity > 0
	if p.HasWeights {
		p.InStock = p.ProductStatus == models.StatusAvailable && p.WeightStockKg >= p.MinWeightKg
	}
	return &p, nil
}

func scanProducts(rows pgx.Rows) ([]models.Product, error) {
	var out []models.Product
	for rows.Next() {
		p, err := scanProduct(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *p)
	}
	return out, rows.Err()
}

const MaxProductImages = 5

// ProductImageInput describes one photo of a product. Keep an existing photo
// by sending its ID; upload a new one by sending Data/MIME (or a remote URL).
type ProductImageInput struct {
	ExistingID string // kept existing row id on update
	Data       []byte
	MIME       string
	URL        string
}

type ProductPackInput struct {
	Cans  int
	Price float64
}

type ProductWeightInput struct {
	Kg    float64
	Price float64
}

type ProductInput struct {
	Name          string
	Description   string
	Size          string
	VolumeML      int
	Sizes         []models.ProductSize
	Price         float64
	Quantity      int
	WeightStockKg float64
	Category      models.PetCategory
	PerKg         bool
	Images        []ProductImageInput
	Packs         []ProductPackInput
	Weights       []ProductWeightInput
	Featured      bool
	ProductStatus models.ProductStatus
}

func (s *ProductService) Create(ctx context.Context, in ProductInput) (*models.Product, error) {
	normalizeProductInput(&in)
	if err := validateProductInput(in); err != nil {
		return nil, err
	}
	if len(in.Images) > MaxProductImages {
		return nil, fmt.Errorf("you can add up to %d photos per product", MaxProductImages)
	}

	id := uuid.NewString()
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	_, err = tx.Exec(ctx, `
		INSERT INTO products (id, name, description, price, quantity, weight_stock_kg, category, size, per_kg, image_url, featured, product_status)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)
	`, id, in.Name, in.Description, in.Price, in.Quantity, in.WeightStockKg, string(in.Category), in.Size, in.PerKg, "", in.Featured, string(in.ProductStatus))
	if err != nil {
		return nil, err
	}

	var (
		firstID   string
		firstData []byte
		firstMIME any
	)
	for i, img := range in.Images {
		imageID, err := s.insertProductImage(ctx, tx, id, i, img)
		if err != nil {
			return nil, err
		}
		if i == 0 {
			firstID = imageID
			firstData = img.Data
			if img.MIME != "" {
				firstMIME = img.MIME
			}
		}
	}
	if firstID != "" {
		if _, err := tx.Exec(ctx, `UPDATE products SET image_url = $2, image_data = $3, image_mime = $4 WHERE id = $1`, id, "/media/products/"+firstID, firstData, firstMIME); err != nil {
			return nil, err
		}
	}

	if in.Sizes == nil {
		in.Sizes = []models.ProductSize{}
	}
	sizes, err := json.Marshal(in.Sizes)
	if err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `UPDATE products SET sizes = $2, volume_ml = $3 WHERE id = $1`, id, sizes, in.VolumeML); err != nil {
		return nil, err
	}
	if err := s.replacePacks(ctx, tx, id, in.Packs); err != nil {
		return nil, err
	}
	if err := s.replaceWeights(ctx, tx, id, in.Weights); err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return s.GetByID(ctx, id)
}

func (s *ProductService) Update(ctx context.Context, id string, in ProductInput) (*models.Product, error) {
	normalizeProductInput(&in)
	if err := validateProductInput(in); err != nil {
		return nil, err
	}
	if len(in.Images) > MaxProductImages {
		return nil, fmt.Errorf("you can add up to %d photos per product", MaxProductImages)
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// Existing rows that are no longer kept get removed.
	kept := make(map[string]bool, len(in.Images))
	for _, img := range in.Images {
		if img.ExistingID != "" {
			kept[img.ExistingID] = true
		}
	}
	existing, err := s.imageIDs(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	for _, eid := range existing {
		if !kept[eid] {
			if _, err := tx.Exec(ctx, `DELETE FROM product_images WHERE id = $1`, eid); err != nil {
				return nil, err
			}
		}
	}

	firstURL := ""
	if len(in.Images) > 0 {
		firstURL = "/media/products/" + newImageID()
		if len(in.Images[0].Data) == 0 && in.Images[0].ExistingID == "" && in.Images[0].URL != "" {
			firstURL = in.Images[0].URL
		}
	}
	tag, err := tx.Exec(ctx, `
		UPDATE products
		SET name = $2, description = $3, price = $4, quantity = $5, weight_stock_kg = $6, category = $7,
		    size = $8, per_kg = $9, image_url = $10, featured = $11, product_status = $12
		WHERE id = $1
	`, id, in.Name, in.Description, in.Price, in.Quantity, in.WeightStockKg, string(in.Category), in.Size, in.PerKg, firstURL, in.Featured, string(in.ProductStatus))
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, nil
	}

	// First photo wins the legacy products.image_url column, so cards and the
	// cart keep a single stable thumbnail even with multiple photos.
	firstID := ""
	for i, img := range in.Images {
		imageID, err := s.insertProductImage(ctx, tx, id, i, img)
		if err != nil {
			return nil, err
		}
		if i == 0 {
			firstID = imageID
		}
	}
	if firstID != "" {
		if _, err := tx.Exec(ctx, `UPDATE products SET image_url = $2 WHERE id = $1`, id, "/media/products/"+firstID); err != nil {
			return nil, err
		}
	} else {
		if _, err := tx.Exec(ctx, `UPDATE products SET image_url = '', image_data = NULL, image_mime = NULL WHERE id = $1`, id); err != nil {
			return nil, err
		}
	}

	if in.Sizes == nil {
		in.Sizes = []models.ProductSize{}
	}
	sizes, err := json.Marshal(in.Sizes)
	if err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `UPDATE products SET sizes = $2, volume_ml = $3 WHERE id = $1`, id, sizes, in.VolumeML); err != nil {
		return nil, err
	}
	if err := s.replacePacks(ctx, tx, id, in.Packs); err != nil {
		return nil, err
	}
	if err := s.replaceWeights(ctx, tx, id, in.Weights); err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return s.GetByID(ctx, id)
}

func newImageID() string {
	return uuid.NewString()
}

// execer and queryExecer are satisfied by both *pgxpool.Pool and *pgx.Tx.
type execer interface {
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
}

type queryExecer interface {
	execer
	Query(ctx context.Context, sql string, arguments ...any) (pgx.Rows, error)
}

// insertProductImage keeps the position of an existing photo or inserts a new
// one with the given position. Position zero is the shop's main photo. It
// returns the product_images row id of the photo.
func (s *ProductService) insertProductImage(ctx context.Context, q execer, productID string, position int, img ProductImageInput) (string, error) {
	if img.ExistingID != "" {
		if _, err := q.Exec(ctx, `UPDATE product_images SET position = $2 WHERE id = $1`, img.ExistingID, position); err != nil {
			return "", err
		}
		return img.ExistingID, nil
	}
	imageID := newImageID()
	imageURL := img.URL
	var data []byte
	var mime any
	if len(img.Data) > 0 {
		imageURL = "/media/products/" + imageID
		data = img.Data
		if img.MIME != "" {
			mime = img.MIME
		}
	}
	if _, err := q.Exec(ctx, `
		INSERT INTO product_images (id, product_id, position, image_data, image_mime, image_url)
		VALUES ($1,$2,$3,$4,$5,$6)
	`, imageID, productID, position, data, mime, imageURL); err != nil {
		return "", err
	}
	return imageID, nil
}

func (s *ProductService) imageIDs(ctx context.Context, q queryExecer, productID string) ([]string, error) {
	rows, err := q.Query(ctx, `SELECT id FROM product_images WHERE product_id = $1 ORDER BY position, created_at`, productID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (s *ProductService) replacePacks(ctx context.Context, q execer, productID string, packs []ProductPackInput) error {
	if _, err := q.Exec(ctx, `DELETE FROM product_packs WHERE product_id = $1`, productID); err != nil {
		return err
	}
	for i, p := range packs {
		if p.Cans <= 0 {
			continue
		}
		if _, err := q.Exec(ctx, `
			INSERT INTO product_packs (id, product_id, cans, price, position)
			VALUES ($1,$2,$3,$4,$5)
		`, uuid.NewString(), productID, p.Cans, p.Price, i); err != nil {
			return err
		}
	}
	return nil
}

func (s *ProductService) Packs(ctx context.Context, productID string) ([]models.ProductPack, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, product_id, cans, price
		FROM product_packs
		WHERE product_id = $1
		ORDER BY position, cans
	`, productID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []models.ProductPack
	for rows.Next() {
		var p models.ProductPack
		if err := rows.Scan(&p.ID, &p.ProductID, &p.Cans, &p.Price); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *ProductService) replaceWeights(ctx context.Context, q execer, productID string, weights []ProductWeightInput) error {
	if _, err := q.Exec(ctx, `DELETE FROM product_weights WHERE product_id = $1`, productID); err != nil {
		return err
	}
	for i, w := range weights {
		if w.Kg <= 0 {
			continue
		}
		if _, err := q.Exec(ctx, `
			INSERT INTO product_weights (id, product_id, kg, price, position)
			VALUES ($1,$2,$3,$4,$5)
		`, uuid.NewString(), productID, w.Kg, w.Price, i); err != nil {
			return err
		}
	}
	return nil
}

func (s *ProductService) Weights(ctx context.Context, productID string) ([]models.ProductWeight, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, product_id, kg, price
		FROM product_weights
		WHERE product_id = $1
		ORDER BY position, kg
	`, productID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []models.ProductWeight
	for rows.Next() {
		var w models.ProductWeight
		if err := rows.Scan(&w.ID, &w.ProductID, &w.Kg, &w.Price); err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

func (s *ProductService) Images(ctx context.Context, productID string) ([]models.ProductImage, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, product_id, position,
		       CASE WHEN image_data IS NOT NULL THEN '/media/products/' || id ELSE COALESCE(image_url, '') END
		FROM product_images
		WHERE product_id = $1
		ORDER BY position, created_at, id
	`, productID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []models.ProductImage
	for rows.Next() {
		var img models.ProductImage
		if err := rows.Scan(&img.ID, &img.ProductID, &img.Position, &img.ImageURL); err != nil {
			return nil, err
		}
		out = append(out, img)
	}
	return out, rows.Err()
}

// Image returns a single uploaded photo. remoteURL is non-empty when the row
// only holds a remote image_url (no bytes), which the handler should redirect to.
func (s *ProductService) Image(ctx context.Context, id string) (data []byte, remoteURL, mime string, err error) {
	var (
		imageURL *string
		mimePtr  *string
	)
	err = s.pool.QueryRow(ctx, `SELECT image_data, image_url, image_mime FROM product_images WHERE id = $1`, id).
		Scan(&data, &imageURL, &mimePtr)
	if err != nil {
		return nil, "", "", err
	}
	if imageURL != nil {
		remoteURL = *imageURL
	}
	if mimePtr != nil {
		mime = *mimePtr
	}
	return data, remoteURL, mime, nil
}

var ErrProductInOrders = errors.New("product appears on past orders")

func (s *ProductService) Delete(ctx context.Context, id string) error {
	var used bool
	if err := s.pool.QueryRow(ctx, `
		SELECT EXISTS(SELECT 1 FROM order_items WHERE product_id = $1)
	`, id).Scan(&used); err != nil {
		return err
	}
	if used {
		return ErrProductInOrders
	}
	tag, err := s.pool.Exec(ctx, `DELETE FROM products WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}

func (s *ProductService) Count(ctx context.Context) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM products`).Scan(&n)
	return n, err
}

type StockRow struct {
	ID            string
	Name          string
	Quantity      int
	WeightStockKg float64
	HasWeights    bool
	ImageURL      string
}

func (s *ProductService) LowStockList(ctx context.Context, threshold, limit int) ([]StockRow, error) {
	if threshold < 0 {
		threshold = 5
	}
	if limit < 1 {
		limit = 6
	}
	rows, err := s.pool.Query(ctx, `
		SELECT p.id, p.name, p.quantity, p.weight_stock_kg,
		       EXISTS (SELECT 1 FROM product_weights pw WHERE pw.product_id = p.id), `+publicImageSQL+`
		FROM products p
		WHERE p.product_status = 'AVAILABLE'
		  AND ((EXISTS (SELECT 1 FROM product_weights pw WHERE pw.product_id = p.id) AND p.weight_stock_kg <= $1)
		       OR (NOT EXISTS (SELECT 1 FROM product_weights pw WHERE pw.product_id = p.id) AND p.quantity <= $1))
		ORDER BY CASE WHEN EXISTS (SELECT 1 FROM product_weights pw WHERE pw.product_id = p.id)
		              THEN p.weight_stock_kg ELSE p.quantity END ASC, p.name ASC
		LIMIT $2
	`, threshold, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []StockRow
	for rows.Next() {
		var row StockRow
		if err := rows.Scan(&row.ID, &row.Name, &row.Quantity, &row.WeightStockKg, &row.HasWeights, &row.ImageURL); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func (s *ProductService) CountLowStock(ctx context.Context, threshold int) (int, error) {
	if threshold < 0 {
		threshold = 5
	}
	var n int
	err := s.pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM products p
		WHERE product_status = 'AVAILABLE'
		  AND ((EXISTS (SELECT 1 FROM product_weights pw WHERE pw.product_id = p.id) AND weight_stock_kg <= $1)
		       OR (NOT EXISTS (SELECT 1 FROM product_weights pw WHERE pw.product_id = p.id) AND quantity <= $1))
	`, threshold).Scan(&n)
	return n, err
}

func normalizeProductInput(in *ProductInput) {
	if in.Category != models.CategoryTickSpray {
		in.VolumeML = 0
	}
	in.Size = strings.TrimSpace(in.Size)
	if !in.Category.SupportsSizes() {
		in.Size = ""
		in.Sizes = nil
	}
	if !in.Category.SupportsWeights() {
		in.Weights = nil
		in.PerKg = false
	}
	if !in.Category.SupportsCans() {
		in.Packs = nil
	}
	if len(in.Sizes) > 0 {
		in.Size = ""
		in.Quantity = 0
		in.Price = in.Sizes[0].Price
		for i := range in.Sizes {
			in.Sizes[i].Label = strings.TrimSpace(in.Sizes[i].Label)
			in.Quantity += in.Sizes[i].Quantity
			if in.Sizes[i].Price < in.Price {
				in.Price = in.Sizes[i].Price
			}
		}
	}
	if len(in.Weights) == 0 {
		in.WeightStockKg = 0
		return
	}
	if in.WeightStockKg < 0 {
		return
	}
	in.Quantity = int(math.Ceil(in.WeightStockKg))
	// The base price ranks and filters the product in the shop. When weight
	// options exist, use the cheapest option so "from ₦…" is accurate.
	in.Price = in.Weights[0].Price
	for _, w := range in.Weights[1:] {
		if w.Price < in.Price {
			in.Price = w.Price
		}
	}
	in.PerKg = true
}

func validateProductInput(in ProductInput) error {
	if strings.TrimSpace(in.Name) == "" {
		return fmt.Errorf("name is required")
	}
	if math.IsNaN(in.Price) || math.IsInf(in.Price, 0) || in.Price > 99999999.99 {
		return fmt.Errorf("price must be a valid number no greater than 99,999,999.99")
	}
	if in.Price < 0 {
		return fmt.Errorf("price must be ≥ 0")
	}
	if in.Quantity < 0 {
		return fmt.Errorf("quantity must be ≥ 0")
	}
	if math.IsNaN(in.WeightStockKg) || math.IsInf(in.WeightStockKg, 0) || in.WeightStockKg < 0 || in.WeightStockKg > 9999999.999 || math.Abs(in.WeightStockKg*1000-math.Round(in.WeightStockKg*1000)) > 0.000001 {
		return fmt.Errorf("weight stock must be non-negative with at most three decimal places")
	}
	if !in.Category.Valid() {
		return fmt.Errorf("invalid category")
	}
	if in.Category == models.CategoryTickSpray && (in.VolumeML <= 0 || in.VolumeML > 1000000) {
		return fmt.Errorf("tick spray volume must be between 1 and 1,000,000 ml")
	}
	if in.Category.SupportsSizes() && in.Size == "" && len(in.Sizes) == 0 {
		return fmt.Errorf("add at least one size")
	}
	if len([]rune(in.Size)) > 120 {
		return fmt.Errorf("size must be 120 characters or fewer")
	}
	seenSizes := map[string]bool{}
	for _, size := range in.Sizes {
		key := strings.ToLower(size.Label)
		if key == "" || len([]rune(size.Label)) > 120 {
			return fmt.Errorf("each size needs a label of 1–120 characters")
		}
		if seenSizes[key] {
			return fmt.Errorf("duplicate size")
		}
		seenSizes[key] = true
		if size.Quantity < 0 || size.Quantity > 1000000 {
			return fmt.Errorf("size stock must be between 0 and 1,000,000")
		}
		if math.IsNaN(size.Price) || math.IsInf(size.Price, 0) || size.Price < 0 || size.Price > 99999999.99 {
			return fmt.Errorf("size price must be between 0 and 99,999,999.99")
		}
	}
	seenCans := make(map[int]bool, len(in.Packs))
	for _, p := range in.Packs {
		if p.Cans <= 0 {
			return fmt.Errorf("pack size must be at least 1 can")
		}
		if math.IsNaN(p.Price) || math.IsInf(p.Price, 0) || p.Price < 0 {
			return fmt.Errorf("pack price must be ≥ 0")
		}
		if seenCans[p.Cans] {
			return fmt.Errorf("duplicate pack size")
		}
		seenCans[p.Cans] = true
	}
	seenKg := make(map[float64]bool, len(in.Weights))
	for _, w := range in.Weights {
		if math.IsNaN(w.Kg) || math.IsInf(w.Kg, 0) || w.Kg <= 0 || w.Kg > 999999.99 || math.Abs(w.Kg*100-math.Round(w.Kg*100)) > 0.000001 {
			return fmt.Errorf("weight must be positive and use at most two decimal places")
		}
		if math.IsNaN(w.Price) || math.IsInf(w.Price, 0) || w.Price < 0 || w.Price > 9999999999.99 {
			return fmt.Errorf("weight price must be ≥ 0")
		}
		if seenKg[w.Kg] {
			return fmt.Errorf("duplicate weight option")
		}
		seenKg[w.Kg] = true
	}
	switch in.ProductStatus {
	case models.StatusAvailable, models.StatusSold, models.StatusOutOfStock:
	default:
		return fmt.Errorf("invalid status")
	}
	return nil
}
