package services

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/pipthablack/dilionpet/internal/models"
)

var ErrInvalidRating = errors.New("rating must be 1–5")

// publicImageSQL is the photo the shop should load. Uploaded bytes live in
// image_data so a redeploy does not wipe them; older rows keep image_url.
const publicImageSQL = `CASE WHEN p.image_data IS NOT NULL THEN '/media/products/' || p.id ELSE COALESCE(p.image_url, '') END`

const productSelect = `
	SELECT p.id, p.name, COALESCE(p.description,''), p.product_status, p.price, p.quantity,
	       p.category, ` + publicImageSQL + `, p.featured, p.created_at,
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
	if f.Page < 1 {
		f.Page = 1
	}
	if f.PerPage < 1 {
		f.PerPage = 15
	}

	where := []string{"1=1"}
	args := []any{}
	i := 1

	if f.Category != "" {
		where = append(where, fmt.Sprintf("p.category = $%d", i))
		args = append(args, f.Category)
		i++
	}
	if f.Search != "" {
		where = append(where, fmt.Sprintf("(p.name ILIKE $%d OR COALESCE(p.description,'') ILIKE $%d)", i, i))
		args = append(args, "%"+f.Search+"%")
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

	offset := (f.Page - 1) * f.PerPage
	args = append(args, f.PerPage, offset)
	listQ := fmt.Sprintf(`%s
		WHERE %s
		ORDER BY p.featured DESC, p.name ASC
		LIMIT $%d OFFSET $%d
	`, productSelect, clause, i, i+1)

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
	err := row.Scan(
		&p.ID, &p.Name, &p.Description, &status, &p.Price, &p.Quantity,
		&category, &p.ImageURL, &p.Featured, &p.CreatedAt,
		&p.RatingAvg, &p.RatingCount,
	)
	if err != nil {
		return nil, err
	}
	p.ProductStatus = models.ProductStatus(status)
	p.Category = models.PetCategory(category)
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

type ProductInput struct {
	Name          string
	Description   string
	Price         float64
	Quantity      int
	Category      models.PetCategory
	ImageURL      string
	ImageBytes    []byte
	ImageMIME     string
	Featured      bool
	ProductStatus models.ProductStatus
}

func (s *ProductService) Create(ctx context.Context, in ProductInput) (*models.Product, error) {
	if err := validateProductInput(in); err != nil {
		return nil, err
	}
	id := uuid.NewString()
	imageURL := in.ImageURL
	var data []byte
	var mime any
	if len(in.ImageBytes) > 0 {
		imageURL = "/media/products/" + id
		data = in.ImageBytes
		if in.ImageMIME != "" {
			mime = in.ImageMIME
		}
	}
	_, err := s.pool.Exec(ctx, `
		INSERT INTO products (id, name, description, price, quantity, category, image_url, featured, product_status, image_data, image_mime)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)
	`, id, in.Name, in.Description, in.Price, in.Quantity, string(in.Category), imageURL, in.Featured, string(in.ProductStatus), data, mime)
	if err != nil {
		return nil, err
	}
	return s.GetByID(ctx, id)
}

func (s *ProductService) Update(ctx context.Context, id string, in ProductInput) (*models.Product, error) {
	if err := validateProductInput(in); err != nil {
		return nil, err
	}
	var (
		tag pgconn.CommandTag
		err error
	)
	if len(in.ImageBytes) > 0 {
		var mime any
		if in.ImageMIME != "" {
			mime = in.ImageMIME
		}
		tag, err = s.pool.Exec(ctx, `
			UPDATE products
			SET name = $2, description = $3, price = $4, quantity = $5, category = $6,
			    image_url = $7, featured = $8, product_status = $9,
			    image_data = $10, image_mime = $11
			WHERE id = $1
		`, id, in.Name, in.Description, in.Price, in.Quantity, string(in.Category), "/media/products/"+id, in.Featured, string(in.ProductStatus), in.ImageBytes, mime)
	} else {
		tag, err = s.pool.Exec(ctx, `
			UPDATE products
			SET name = $2, description = $3, price = $4, quantity = $5, category = $6,
			    featured = $7, product_status = $8
			WHERE id = $1
		`, id, in.Name, in.Description, in.Price, in.Quantity, string(in.Category), in.Featured, string(in.ProductStatus))
	}
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, nil
	}
	return s.GetByID(ctx, id)
}

func (s *ProductService) Image(ctx context.Context, id string) ([]byte, string, error) {
	var data []byte
	var mime *string
	err := s.pool.QueryRow(ctx, `SELECT image_data, image_mime FROM products WHERE id = $1`, id).Scan(&data, &mime)
	if err != nil {
		return nil, "", err
	}
	if mime == nil {
		return data, "", nil
	}
	return data, *mime, nil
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
	ID       string
	Name     string
	Quantity int
	ImageURL string
}

func (s *ProductService) LowStockList(ctx context.Context, threshold, limit int) ([]StockRow, error) {
	if threshold < 0 {
		threshold = 5
	}
	if limit < 1 {
		limit = 6
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, name, quantity,
		       CASE WHEN image_data IS NOT NULL THEN '/media/products/' || id ELSE COALESCE(image_url, '') END
		FROM products
		WHERE quantity <= $1 AND product_status = 'AVAILABLE'
		ORDER BY quantity ASC, name ASC
		LIMIT $2
	`, threshold, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []StockRow
	for rows.Next() {
		var row StockRow
		if err := rows.Scan(&row.ID, &row.Name, &row.Quantity, &row.ImageURL); err != nil {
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
		SELECT COUNT(*) FROM products
		WHERE quantity <= $1 AND product_status = 'AVAILABLE'
	`, threshold).Scan(&n)
	return n, err
}

func validateProductInput(in ProductInput) error {
	if strings.TrimSpace(in.Name) == "" {
		return fmt.Errorf("name is required")
	}
	if in.Price < 0 {
		return fmt.Errorf("price must be ≥ 0")
	}
	if in.Quantity < 0 {
		return fmt.Errorf("quantity must be ≥ 0")
	}
	if !in.Category.Valid() {
		return fmt.Errorf("invalid category")
	}
	switch in.ProductStatus {
	case models.StatusAvailable, models.StatusSold, models.StatusOutOfStock:
	default:
		return fmt.Errorf("invalid status")
	}
	return nil
}
