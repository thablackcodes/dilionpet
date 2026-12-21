package services

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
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
	SELECT p.id, p.name, COALESCE(p.description,''), p.product_status, p.price, p.discount_percent, p.quantity,
	       p.weight_stock_kg, p.bag_size_kg, p.pieces_per_pack,
	       p.category, COALESCE(p.size,''), p.sizes, p.volume_ml, COALESCE(p.volumes, '[]'::jsonb), p.per_kg, ` + publicImageSQL + `,
	       EXISTS (SELECT 1 FROM product_packs pp WHERE pp.product_id = p.id),
	       EXISTS (SELECT 1 FROM product_weights pw WHERE pw.product_id = p.id),
	       COALESCE((SELECT MIN(pw2.kg) FROM product_weights pw2 WHERE pw2.product_id = p.id), 0),
	       COALESCE((SELECT MIN(pp.price / pp.cans::numeric) FROM product_packs pp WHERE pp.product_id = p.id), 0),
	       COALESCE(p.flavors, '[]'::jsonb), COALESCE(p.colors, '[]'::jsonb), COALESCE(p.extra_choices, '[]'::jsonb),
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

// SitemapProduct is the minimal data needed to list a product page in the
// sitemap.
type SitemapProduct struct {
	ID        string
	CreatedAt time.Time
	UpdatedAt time.Time
}

// SitemapProducts returns every product page for sitemap.xml.
func (s *ProductService) SitemapProducts(ctx context.Context) ([]SitemapProduct, error) {
	rows, err := s.pool.Query(ctx, `SELECT id, created_at, updated_at FROM products ORDER BY updated_at DESC, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SitemapProduct
	for rows.Next() {
		var product SitemapProduct
		if err := rows.Scan(&product.ID, &product.CreatedAt, &product.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, product)
	}
	return out, rows.Err()
}

// SitemapCategories returns the categories that currently have at least one
// product, so the sitemap does not advertise empty category pages.
func (s *ProductService) SitemapCategories(ctx context.Context) ([]string, error) {
	rows, err := s.pool.Query(ctx, `SELECT DISTINCT category::text FROM products ORDER BY 1`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var category string
		if err := rows.Scan(&category); err != nil {
			return nil, err
		}
		out = append(out, category)
	}
	return out, rows.Err()
}

// LatestProductUpdate returns the most recent product edit, used as the
// lastmod signal for the home and shop pages.
func (s *ProductService) LatestProductUpdate(ctx context.Context) (time.Time, error) {
	var updated time.Time
	err := s.pool.QueryRow(ctx, `SELECT COALESCE(MAX(updated_at), NOW()) FROM products`).Scan(&updated)
	return updated, err
}

// Related returns a mix for the "more like this" row on the product page:
// half from the same aisle, then other products so the row shows more of the
// shop than one category.
func (s *ProductService) Related(ctx context.Context, id string, category models.PetCategory, limit int) ([]models.Product, error) {
	if limit <= 0 {
		limit = 4
	}
	sameLimit := (limit + 1) / 2
	out, err := s.relatedProducts(ctx, productSelect+`
		WHERE p.category = $1 AND p.id <> $2
		ORDER BY (p.product_status = 'AVAILABLE' AND p.quantity > 0) DESC, p.featured DESC, p.created_at DESC
		LIMIT $3`, string(category), id, sameLimit)
	if err != nil {
		return nil, err
	}
	if len(out) < limit {
		more, err := s.relatedProducts(ctx, productSelect+`
			WHERE p.category <> $1 AND p.id <> $2
			ORDER BY (p.product_status = 'AVAILABLE' AND p.quantity > 0) DESC, p.featured DESC, p.created_at DESC
			LIMIT $3`, string(category), id, limit-len(out))
		if err != nil {
			return nil, err
		}
		out = append(out, more...)
	}
	return out, nil
}

func (s *ProductService) relatedProducts(ctx context.Context, query string, args ...any) ([]models.Product, error) {
	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []models.Product
	for rows.Next() {
		product, err := scanProduct(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *product)
	}
	return out, rows.Err()
}

func (s *ProductService) List(ctx context.Context, f models.ProductFilter) ([]models.Product, int, error) {
	page := pagination.Normalize(f.Page, f.PerPage, 15, 0)
	f.Page, f.PerPage = page.Number, page.Limit

	clause, args := productWhereClause(f)
	i := len(args) + 1
	// Match each word independently, so word order, punctuation, and extra
	// whitespace do not hide products. Parameters never become LIKE wildcards.
	terms := strings.FieldsFunc(strings.ToLower(f.Search), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) })
	if len(terms) == 0 && strings.TrimSpace(f.Search) != "" {
		terms = []string{strings.ToLower(strings.TrimSpace(f.Search))}
	}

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

// productWhereClause builds the shared WHERE clause for the shop list and its
// filter counts. Every value is a query parameter, never string-concatenated.
func productWhereClause(f models.ProductFilter) (string, []any) {
	where := []string{"1=1"}
	args := []any{}
	i := 1

	if f.Category != "" {
		where = append(where, fmt.Sprintf("p.category = $%d", i))
		args = append(args, f.Category)
		i++
	} else if len(f.GroupCategories) > 0 {
		where = append(where, fmt.Sprintf("p.category::text = ANY($%d)", i))
		args = append(args, f.GroupCategories)
		i++
	}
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
	if f.MinWeightKg != nil || f.MaxWeightKg != nil {
		cond := "pwf.product_id = p.id"
		if f.MinWeightKg != nil {
			cond += fmt.Sprintf(" AND pwf.kg >= $%d", i)
			args = append(args, *f.MinWeightKg)
			i++
		}
		if f.MaxWeightKg != nil {
			cond += fmt.Sprintf(" AND pwf.kg < $%d", i)
			args = append(args, *f.MaxWeightKg)
			i++
		}
		where = append(where, "EXISTS (SELECT 1 FROM product_weights pwf WHERE "+cond+")")
	}
	switch f.Availability {
	case "in_stock":
		where = append(where, "p.product_status = 'AVAILABLE'")
	case "out_of_stock":
		where = append(where, "p.product_status <> 'AVAILABLE'")
	}
	return strings.Join(where, " AND "), args
}

// WeightFacets counts products per weight range for the shop filter. Counts
// ignore the shopper's current weight choice so they can see the other ranges,
// but keep every other filter (category, search, price).
func (s *ProductService) WeightFacets(ctx context.Context, f models.ProductFilter) ([]models.WeightFacet, error) {
	base := f
	base.MinWeightKg = nil
	base.MaxWeightKg = nil
	facets := models.WeightFacets()
	for idx := range facets {
		bucket := &facets[idx]
		bf := base
		if bucket.Min > 0 {
			min := bucket.Min
			bf.MinWeightKg = &min
		}
		if bucket.Max > 0 {
			max := bucket.Max
			bf.MaxWeightKg = &max
		}
		clause, args := productWhereClause(bf)
		if err := s.pool.QueryRow(ctx, "SELECT COUNT(DISTINCT p.id) FROM products p WHERE "+clause, args...).Scan(&bucket.Count); err != nil {
			return nil, err
		}
		bucket.Active = weightFacetMatches(f, *bucket)
	}
	return facets, nil
}

// weightFacetMatches reports whether the shopper's current weight filter
// selects exactly this range.
func weightFacetMatches(f models.ProductFilter, b models.WeightFacet) bool {
	minOK := b.Min == 0 && f.MinWeightKg == nil
	if b.Min > 0 {
		minOK = f.MinWeightKg != nil && *f.MinWeightKg == b.Min
	}
	maxOK := b.Max == 0 && f.MaxWeightKg == nil
	if b.Max > 0 {
		maxOK = f.MaxWeightKg != nil && *f.MaxWeightKg == b.Max
	}
	return minOK && maxOK
}

// AvailabilityFacets counts products per availability choice for the shop
// filter. Counts ignore the shopper's current availability choice so they
// can see the other option, but keep every other filter (category, search,
// price, weight range).
func (s *ProductService) AvailabilityFacets(ctx context.Context, f models.ProductFilter) ([]models.AvailabilityFacet, error) {
	base := f
	base.Availability = ""
	facets := models.AvailabilityFacets()
	for idx := range facets {
		bf := base
		bf.Availability = facets[idx].Value
		clause, args := productWhereClause(bf)
		if err := s.pool.QueryRow(ctx, "SELECT COUNT(DISTINCT p.id) FROM products p WHERE "+clause, args...).Scan(&facets[idx].Count); err != nil {
			return nil, err
		}
		facets[idx].Active = f.Availability == facets[idx].Value
	}
	return facets, nil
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

type scannable interface {
	Scan(dest ...any) error
}

func scanProduct(row scannable) (*models.Product, error) {
	var p models.Product
	var status, category string
	var sizes, volumes, flavors, colors, extras []byte
	err := row.Scan(
		&p.ID, &p.Name, &p.Description, &status, &p.Price, &p.DiscountPercent, &p.Quantity, &p.WeightStockKg,
		&p.BagSizeKg, &p.PiecesPerPack,
		&category, &p.Size, &sizes, &p.VolumeML, &volumes, &p.PerKg, &p.ImageURL, &p.HasPacks, &p.HasWeights,
		&p.MinWeightKg, &p.MinPackPerCan, &flavors, &colors, &extras,
		&p.Featured, &p.CreatedAt,
		&p.RatingAvg, &p.RatingCount,
	)
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(sizes, &p.Sizes); err != nil {
		return nil, err
	}
	if len(volumes) > 0 {
		if err := json.Unmarshal(volumes, &p.Volumes); err != nil {
			return nil, err
		}
	}
	if len(p.Volumes) == 0 && p.VolumeML > 0 {
		p.Volumes = []models.ProductVolume{{ML: p.VolumeML, Price: p.Price, Quantity: p.Quantity}}
	}
	if len(flavors) > 0 {
		if err := json.Unmarshal(flavors, &p.Flavors); err != nil {
			return nil, err
		}
	}
	if len(colors) > 0 {
		if err := json.Unmarshal(colors, &p.Colors); err != nil {
			return nil, err
		}
	}
	if len(extras) > 0 {
		if err := json.Unmarshal(extras, &p.ExtraChoices); err != nil {
			return nil, err
		}
	}
	p.ProductStatus = models.ProductStatus(status)
	p.Category = models.PetCategory(category)
	p.InStock = p.ProductStatus == models.StatusAvailable && p.Quantity > 0
	if p.HasWeights {
		p.InStock = p.ProductStatus == models.StatusAvailable && p.WeightStockKg >= p.MinWeightKg
	} else if len(p.Volumes) > 0 {
		stock := 0
		for _, vol := range p.Volumes {
			stock += vol.Quantity
		}
		p.InStock = p.ProductStatus == models.StatusAvailable && stock > 0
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
	WebData    []byte
	WebMIME    string
	ThumbData  []byte
	ThumbMIME  string
}

type ProductPackInput struct {
	Cans  int
	Price float64
}

type ProductWeightInput struct {
	Kg    float64
	Label string
	Price float64
}

type ProductInput struct {
	Name          string
	Description   string
	Size          string
	VolumeML      int
	Volumes       []models.ProductVolume
	Sizes         []models.ProductSize
	Flavors       []string
	Colors        []string
	ExtraChoices  []models.ExtraChoice
	CategoryGroup string // shop section for a custom category (not stored on the product)
	// Options are the category flags the admin submitted with this form. They
	// are saved per category by the handler, not on the product row.
	Options models.CategoryOptions
	// OptionsSet says the form included the category option checkboxes, so an
	// all-false Options value means "nothing ticked" rather than "not sent".
	OptionsSet      bool
	Price           float64
	DiscountPercent int
	Quantity        int
	WeightStockKg   float64
	BagSizeKg       float64
	PiecesPerPack   int
	Category        models.PetCategory
	PerKg           bool
	Images          []ProductImageInput
	Packs           []ProductPackInput
	Weights         []ProductWeightInput
	Featured        bool
	ProductStatus   models.ProductStatus
}

func (s *ProductService) Create(ctx context.Context, in ProductInput) (*models.Product, error) {
	opts, err := s.productCategoryOptions(ctx, in)
	if err != nil {
		return nil, err
	}
	normalizeProductInput(&in, opts)
	if err := validateProductInput(&in, opts); err != nil {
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
		INSERT INTO products (id, name, description, price, discount_percent, quantity, weight_stock_kg, bag_size_kg, pieces_per_pack, category, size, per_kg, image_url, featured, product_status)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15)
	`, id, in.Name, in.Description, in.Price, in.DiscountPercent, in.Quantity, in.WeightStockKg, in.BagSizeKg, in.PiecesPerPack, string(in.Category), in.Size, in.PerKg, "", in.Featured, string(in.ProductStatus))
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

	if err := s.saveVariants(ctx, tx, id, in); err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	s.cleanupCategoryGroups(ctx)
	return s.GetByID(ctx, id)
}

func (s *ProductService) Update(ctx context.Context, id string, in ProductInput) (*models.Product, error) {
	opts, err := s.productCategoryOptions(ctx, in)
	if err != nil {
		return nil, err
	}
	normalizeProductInput(&in, opts)
	if err := validateProductInput(&in, opts); err != nil {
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
		SET name = $2, description = $3, price = $4, discount_percent = $5, quantity = $6, weight_stock_kg = $7, bag_size_kg = $8,
		    pieces_per_pack = $9, category = $10, size = $11, per_kg = $12, image_url = $13, featured = $14,
		    product_status = $15, updated_at = NOW()
		WHERE id = $1
	`, id, in.Name, in.Description, in.Price, in.DiscountPercent, in.Quantity, in.WeightStockKg, in.BagSizeKg, in.PiecesPerPack, string(in.Category), in.Size, in.PerKg, firstURL, in.Featured, string(in.ProductStatus))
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

	if err := s.saveVariants(ctx, tx, id, in); err != nil {
		return nil, err
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	s.cleanupCategoryGroups(ctx)
	return s.GetByID(ctx, id)
}

func newImageID() string {
	return uuid.NewString()
}

func (s *ProductService) saveVariants(ctx context.Context, tx pgx.Tx, id string, in ProductInput) error {
	if in.Sizes == nil {
		in.Sizes = []models.ProductSize{}
	}
	if in.Volumes == nil {
		in.Volumes = []models.ProductVolume{}
	}
	if in.Flavors == nil {
		in.Flavors = []string{}
	}
	if in.Colors == nil {
		in.Colors = []string{}
	}
	if in.ExtraChoices == nil {
		in.ExtraChoices = []models.ExtraChoice{}
	}
	sizes, err := json.Marshal(in.Sizes)
	if err != nil {
		return err
	}
	volumes, err := json.Marshal(in.Volumes)
	if err != nil {
		return err
	}
	flavors, err := json.Marshal(in.Flavors)
	if err != nil {
		return err
	}
	colors, err := json.Marshal(in.Colors)
	if err != nil {
		return err
	}
	extraChoices, err := json.Marshal(in.ExtraChoices)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE products SET sizes = $2, volume_ml = $3, volumes = $4, flavors = $5, colors = $6, extra_choices = $7 WHERE id = $1`, id, sizes, in.VolumeML, volumes, flavors, colors, extraChoices); err != nil {
		return err
	}
	if err := s.replacePacks(ctx, tx, id, in.Packs); err != nil {
		return err
	}
	return s.replaceWeights(ctx, tx, id, in.Weights)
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
		INSERT INTO product_images (id, product_id, position, image_data, image_mime, image_url, web_data, web_mime, thumb_data, thumb_mime)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
	`, imageID, productID, position, data, mime, imageURL, img.WebData, img.WebMIME, img.ThumbData, img.ThumbMIME); err != nil {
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
			INSERT INTO product_weights (id, product_id, kg, label, price, position)
			VALUES ($1,$2,$3,$4,$5,$6)
		`, uuid.NewString(), productID, w.Kg, strings.TrimSpace(w.Label), w.Price, i); err != nil {
			return err
		}
	}
	return nil
}

func (s *ProductService) Weights(ctx context.Context, productID string) ([]models.ProductWeight, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, product_id, kg, label, price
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
		if err := rows.Scan(&w.ID, &w.ProductID, &w.Kg, &w.Label, &w.Price); err != nil {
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

// Image returns a single uploaded photo. variant "thumb" asks for the
// card-sized copy; anything else returns the web-sized copy. remoteURL is
// non-empty when the row only holds a remote image_url (no bytes), which the
// handler should redirect to.
func (s *ProductService) Image(ctx context.Context, id, variant string) (data []byte, remoteURL, mime string, err error) {
	// Only transfer the bytes actually asked for. Pulling both variants makes
	// the remote database ship roughly three times the payload per thumbnail.
	dataCol := "COALESCE(web_data, image_data)"
	mimeCol := "COALESCE(web_mime, image_mime)"
	if variant == "thumb" {
		dataCol = "COALESCE(thumb_data, web_data, image_data)"
		mimeCol = "COALESCE(thumb_mime, web_mime, image_mime)"
	}

	var (
		imageURL *string
		mimePtr  *string
	)
	err = s.pool.QueryRow(ctx,
		`SELECT `+dataCol+`, `+mimeCol+`, image_url FROM product_images WHERE id = $1`, id).
		Scan(&data, &mimePtr, &imageURL)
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
	// Legacy DB carts still reference products without ON DELETE CASCADE.
	if _, err := s.pool.Exec(ctx, `DELETE FROM cart_items WHERE product_id = $1`, id); err != nil {
		return err
	}
	tag, err := s.pool.Exec(ctx, `DELETE FROM products WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	s.cleanupCategoryGroups(ctx)
	return nil
}

func (s *ProductService) Count(ctx context.Context) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM products`).Scan(&n)
	return n, err
}

// CustomCategory is a category the admin invented, together with the shop
// section and option flags it was saved with.
type CustomCategory struct {
	Token    string
	Label    string
	Group    string
	Pinned   bool
	Products int
	Options  models.CategoryOptions
}

// ErrCategoryInUse is returned when a category still has products.
var ErrCategoryInUse = errors.New("category still has products")

// CategoryRows returns every stored custom category and its shop section.
func (s *ProductService) CategoryRows(ctx context.Context) ([]CustomCategory, error) {
	rows, err := s.pool.Query(ctx, `SELECT category, group_id, pinned FROM category_groups ORDER BY category`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []CustomCategory
	for rows.Next() {
		var c CustomCategory
		if err := rows.Scan(&c.Token, &c.Group, &c.Pinned); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// CustomCategories returns the categories for the admin Categories page,
// including their option flags and how many products use them.
func (s *ProductService) CustomCategories(ctx context.Context) ([]CustomCategory, error) {
	cats, err := s.CategoryRows(ctx)
	if err != nil {
		return nil, err
	}
	options, err := s.CategoryOptions(ctx)
	if err != nil {
		return nil, err
	}
	counts, err := s.categoryProductCounts(ctx)
	if err != nil {
		return nil, err
	}
	for i := range cats {
		cats[i].Label = models.PetCategory(cats[i].Token).Label()
		cats[i].Options = models.ResolveCategoryOptions(models.PetCategory(cats[i].Token), options)
		cats[i].Products = counts[cats[i].Token]
	}
	return cats, nil
}

func (s *ProductService) categoryProductCounts(ctx context.Context) (map[string]int, error) {
	rows, err := s.pool.Query(ctx, `SELECT category::text, COUNT(*) FROM products GROUP BY category`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string]int)
	for rows.Next() {
		var category string
		var count int
		if err := rows.Scan(&category, &count); err != nil {
			return nil, err
		}
		out[category] = count
	}
	return out, rows.Err()
}

// CreateCategory stores a category created from the admin Categories page. It
// is pinned so it survives even before the first product is added.
func (s *ProductService) CreateCategory(ctx context.Context, category models.PetCategory, groupID string, opts models.CategoryOptions) error {
	if !category.Valid() || category.IsBuiltin() {
		return errors.New("category names can use letters, numbers, spaces, hyphens and underscores (40 characters max)")
	}
	if models.ShopGroupByID(groupID).ID == "" {
		return errors.New("choose a shop section for this category")
	}
	_, err := s.pool.Exec(ctx, `
		INSERT INTO category_groups (category, group_id, pinned)
		VALUES ($1, $2, TRUE)
		ON CONFLICT (category) DO UPDATE SET group_id = EXCLUDED.group_id, pinned = TRUE
	`, string(category), groupID)
	if err != nil {
		return err
	}
	return s.SetCategoryOptions(ctx, category, opts)
}

// UpdateCategory changes the shop section and option flags for a stored
// category. The token itself does not change, so products keep their link.
func (s *ProductService) UpdateCategory(ctx context.Context, category models.PetCategory, groupID string, opts models.CategoryOptions) error {
	return s.CreateCategory(ctx, category, groupID, opts)
}

// DeleteCategory removes a category that has no products. Products are never
// silently moved or deleted.
func (s *ProductService) DeleteCategory(ctx context.Context, category models.PetCategory) error {
	if category == "" || category.IsBuiltin() {
		return errors.New("built-in categories cannot be deleted")
	}
	var count int
	if err := s.pool.QueryRow(ctx, `SELECT COUNT(*) FROM products WHERE category::text = $1`, string(category)).Scan(&count); err != nil {
		return err
	}
	if count > 0 {
		return ErrCategoryInUse
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `DELETE FROM category_groups WHERE category = $1`, string(category)); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM category_options WHERE category = $1`, string(category)); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// CategoryGroups returns the storefront aisle chosen for each custom category.
func (s *ProductService) CategoryGroups(ctx context.Context) (map[string]string, error) {
	rows, err := s.pool.Query(ctx, `SELECT category, group_id FROM category_groups`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string]string)
	for rows.Next() {
		var category, group string
		if err := rows.Scan(&category, &group); err != nil {
			return nil, err
		}
		out[category] = group
	}
	return out, rows.Err()
}

// SetCategoryGroup records (or updates) the shop section a custom category
// belongs to. Built-in categories use the code-defined shop groups instead.
// Categories created from the product form are pinned too, so they do not
// vanish when their last product is removed.
func (s *ProductService) SetCategoryGroup(ctx context.Context, category, groupID string) error {
	if category == "" || groupID == "" {
		return nil
	}
	_, err := s.pool.Exec(ctx, `
		INSERT INTO category_groups (category, group_id, pinned)
		VALUES ($1, $2, TRUE)
		ON CONFLICT (category) DO UPDATE SET group_id = EXCLUDED.group_id, pinned = TRUE
	`, category, groupID)
	return err
}

// cleanupCategoryGroups drops aisle mappings and option flags for legacy
// custom categories that no longer have products. Pinned categories are
// intentionally kept even with zero products, because the admin created them
// from the Categories page and may add products later.
func (s *ProductService) cleanupCategoryGroups(ctx context.Context) {
	// Best effort: a stale chip is harmless compared with failing the save.
	_, _ = s.pool.Exec(ctx, `
		DELETE FROM category_groups cg
		WHERE NOT cg.pinned
		  AND NOT EXISTS (SELECT 1 FROM products p WHERE p.category::text = cg.category)
	`)
	_, _ = s.pool.Exec(ctx, `
		DELETE FROM category_options co
		WHERE NOT EXISTS (SELECT 1 FROM products p WHERE p.category::text = co.category)
		  AND NOT EXISTS (
			SELECT 1 FROM category_groups cg
			WHERE cg.category = co.category AND cg.pinned
		  )
	`)
}

// CategoryOptions returns the flags the admin has customised, keyed by
// category token. Categories without a row fall back to the code defaults.
func (s *ProductService) CategoryOptions(ctx context.Context) (map[string]models.CategoryOptions, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT category, sizes, colors, weights, cans, flavors, volume, COALESCE(extras, '[]'::jsonb)
		FROM category_options
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string]models.CategoryOptions)
	for rows.Next() {
		var (
			category string
			opts     models.CategoryOptions
		)
		var extras []byte
		if err := rows.Scan(&category, &opts.Sizes, &opts.Colors, &opts.Weights, &opts.Cans, &opts.Flavors, &opts.Volume, &extras); err != nil {
			return nil, err
		}
		if len(extras) > 0 {
			if err := json.Unmarshal(extras, &opts.Extras); err != nil {
				return nil, err
			}
		}
		out[category] = opts
	}
	return out, rows.Err()
}

func (s *ProductService) resolveCategoryOptions(ctx context.Context, category models.PetCategory) (models.CategoryOptions, error) {
	if category == "" {
		return models.CategoryOptions{}, nil
	}
	stored, err := s.CategoryOptions(ctx)
	if err != nil {
		return models.CategoryOptions{}, err
	}
	return models.ResolveCategoryOptions(category, stored), nil
}

// productCategoryOptions uses the flags submitted with the form when present.
// The first save of a brand-new category has nothing in the database yet, so
// trusting the stored row there would silently drop the options the admin just
// ticked.
func (s *ProductService) productCategoryOptions(ctx context.Context, in ProductInput) (models.CategoryOptions, error) {
	if !in.OptionsSet {
		return s.resolveCategoryOptions(ctx, in.Category)
	}
	opts := in.Options
	opts.RequiresSizes = opts.Sizes && in.Category.RequiresSizes()
	opts.AccessorySizing = opts.Sizes && (in.Category.AccessorySizing() || !in.Category.IsBuiltin())
	opts.Extras = append([]string(nil), in.Options.Extras...)
	return opts, nil
}

// SetCategoryOptions stores the option flags for a category. When they match
// the built-in defaults the override is removed, so future code defaults still
// reach categories the admin has not deliberately customised.
func (s *ProductService) SetCategoryOptions(ctx context.Context, category models.PetCategory, opts models.CategoryOptions) error {
	if category == "" || !category.Valid() {
		return nil
	}
	if models.SameStored(opts, category.DefaultOptions()) {
		_, err := s.pool.Exec(ctx, `DELETE FROM category_options WHERE category = $1`, string(category))
		return err
	}
	extras, err := json.Marshal(opts.Extras)
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, `
		INSERT INTO category_options (category, sizes, colors, weights, cans, flavors, volume, extras)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
		ON CONFLICT (category) DO UPDATE SET
			sizes = EXCLUDED.sizes,
			colors = EXCLUDED.colors,
			weights = EXCLUDED.weights,
			cans = EXCLUDED.cans,
			flavors = EXCLUDED.flavors,
			volume = EXCLUDED.volume,
			extras = EXCLUDED.extras,
			updated_at = NOW()
	`, string(category), opts.Sizes, opts.Colors, opts.Weights, opts.Cans, opts.Flavors, opts.Volume, extras)
	return err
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

func normalizeProductInput(in *ProductInput, opts models.CategoryOptions) {
	if !opts.Volume {
		in.VolumeML = 0
		in.Volumes = nil
	}
	in.Size = strings.TrimSpace(in.Size)
	if !opts.Sizes {
		in.Size = ""
		in.Sizes = nil
	}
	if !opts.Weights {
		in.Weights = nil
		in.PerKg = false
		in.BagSizeKg = 0
	}
	if !in.Category.SupportsCans() {
		in.PiecesPerPack = 0
	}
	if !opts.Cans {
		in.Packs = nil
	}
	if !opts.Flavors {
		in.Flavors = nil
	}
	seenFlavor := map[string]bool{}
	var flavors []string
	for _, f := range in.Flavors {
		f = strings.TrimSpace(f)
		if f == "" {
			continue
		}
		key := strings.ToLower(f)
		if seenFlavor[key] {
			continue
		}
		seenFlavor[key] = true
		flavors = append(flavors, f)
	}
	in.Flavors = flavors
	if !opts.Colors {
		in.Colors = nil
	}
	seenColor := map[string]bool{}
	var colors []string
	for _, raw := range in.Colors {
		name := strings.TrimSpace(raw)
		if name == "" {
			continue
		}
		key := strings.ToLower(name)
		if !seenColor[key] {
			seenColor[key] = true
			colors = append(colors, name)
		}
	}
	in.Colors = colors
	allowedExtras := map[string]bool{}
	for _, name := range opts.Extras {
		allowedExtras[strings.ToLower(name)] = true
	}
	var extras []models.ExtraChoice
	if len(opts.Extras) > 0 {
		for _, extra := range in.ExtraChoices {
			name, nerr := models.NormalizeExtraName(extra.Name)
			if nerr != "" || !allowedExtras[strings.ToLower(name)] {
				continue
			}
			seen := map[string]bool{}
			var values []string
			for _, raw := range extra.Values {
				value := strings.TrimSpace(raw)
				if value == "" {
					continue
				}
				key := strings.ToLower(value)
				if seen[key] {
					continue
				}
				seen[key] = true
				values = append(values, value)
			}
			extras = append(extras, models.ExtraChoice{Name: name, Values: values})
		}
	}
	in.ExtraChoices = extras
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
	if len(in.Volumes) > 0 {
		in.VolumeML = in.Volumes[0].ML
		if len(in.Sizes) == 0 {
			in.Quantity = 0
			in.Price = in.Volumes[0].Price
		}
		for _, vol := range in.Volumes {
			if vol.ML < in.VolumeML {
				in.VolumeML = vol.ML
			}
			if len(in.Sizes) == 0 {
				in.Quantity += vol.Quantity
				if vol.Price < in.Price {
					in.Price = vol.Price
				}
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

func validateProductInput(in *ProductInput, opts models.CategoryOptions) error {
	name, nerr := models.SafeShopText(in.Name, 120, false)
	if strings.TrimSpace(in.Name) == "" {
		return fmt.Errorf("name is required")
	}
	if nerr != "" {
		return fmt.Errorf("product name: %s", nerr)
	}
	in.Name = name
	if desc, derr := models.SafeShopText(in.Description, 4000, true); derr != "" {
		return fmt.Errorf("description: %s", derr)
	} else {
		in.Description = desc
	}
	if math.IsNaN(in.Price) || math.IsInf(in.Price, 0) || in.Price > 99999999.99 {
		return fmt.Errorf("price must be a valid number no greater than 99,999,999.99")
	}
	if in.Price < 0 {
		return fmt.Errorf("price must be ≥ 0")
	}
	if in.DiscountPercent < 0 || in.DiscountPercent > 90 {
		return fmt.Errorf("discount must be between 0 and 90 percent")
	}
	if in.Quantity < 0 {
		return fmt.Errorf("quantity must be ≥ 0")
	}
	if math.IsNaN(in.WeightStockKg) || math.IsInf(in.WeightStockKg, 0) || in.WeightStockKg < 0 || in.WeightStockKg > 9999999.999 || math.Abs(in.WeightStockKg*1000-math.Round(in.WeightStockKg*1000)) > 0.000001 {
		return fmt.Errorf("weight stock must be non-negative with at most three decimal places")
	}
	if math.IsNaN(in.BagSizeKg) || math.IsInf(in.BagSizeKg, 0) || in.BagSizeKg < 0 || in.BagSizeKg > 999999.999 || math.Abs(in.BagSizeKg*1000-math.Round(in.BagSizeKg*1000)) > 0.000001 {
		return fmt.Errorf("bag size must be non-negative with at most three decimal places")
	}
	if in.PiecesPerPack < 0 || in.PiecesPerPack > 1000000 {
		return fmt.Errorf("pieces per pack must be between 0 and 1,000,000")
	}
	if !in.Category.Valid() {
		return fmt.Errorf("invalid category")
	}
	if opts.Volume && len(in.Volumes) == 0 {
		return fmt.Errorf("add at least one bottle size, e.g. 10 ml")
	}
	if len(in.Volumes) > 20 {
		return fmt.Errorf("you can add up to 20 bottle sizes")
	}
	seenML := map[int]bool{}
	for _, vol := range in.Volumes {
		if vol.ML <= 0 || vol.ML > 1000000 {
			return fmt.Errorf("each volume must be between 1 and 1,000,000 ml")
		}
		if seenML[vol.ML] {
			return fmt.Errorf("duplicate volume")
		}
		seenML[vol.ML] = true
		if vol.Quantity < 0 || vol.Quantity > 1000000 {
			return fmt.Errorf("volume stock must be between 0 and 1,000,000")
		}
		if math.IsNaN(vol.Price) || math.IsInf(vol.Price, 0) || vol.Price < 0 || vol.Price > 99999999.99 {
			return fmt.Errorf("volume price must be between 0 and 99,999,999.99")
		}
	}
	if opts.RequiresSizes && in.Size == "" && len(in.Sizes) == 0 {
		return fmt.Errorf("add at least one size")
	}
	if len([]rune(in.Size)) > 120 {
		return fmt.Errorf("size must be 120 characters or fewer")
	}
	seenSizes := map[string]bool{}
	for i, size := range in.Sizes {
		key := strings.ToLower(size.Label)
		if key == "" || len([]rune(size.Label)) > 120 {
			return fmt.Errorf("each size needs a label of 1–120 characters")
		}
		cleaned, lerr := models.SafeChoiceLabel(size.Label, 120)
		if lerr != "" {
			return fmt.Errorf("size: %s", lerr)
		}
		in.Sizes[i].Label = cleaned
		key = strings.ToLower(cleaned)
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
	if len(in.Flavors) > 20 {
		return fmt.Errorf("you can add up to 20 flavours")
	}
	if len(in.Colors) > 20 {
		return fmt.Errorf("you can add up to 20 colors")
	}
	for i, color := range in.Colors {
		if cleaned, cerr := models.SafeChoiceLabel(color, 40); cerr != "" {
			return fmt.Errorf("color: %s", cerr)
		} else {
			in.Colors[i] = cleaned
		}
	}
	for i, f := range in.Flavors {
		if cleaned, ferr := models.SafeChoiceLabel(f, 40); ferr != "" {
			return fmt.Errorf("flavour: %s", ferr)
		} else {
			in.Flavors[i] = cleaned
		}
	}
	if len(in.ExtraChoices) > 8 {
		return fmt.Errorf("you can add up to 8 extra options")
	}
	seenExtra := map[string]bool{}
	for i, extra := range in.ExtraChoices {
		name, nerr := models.NormalizeExtraName(extra.Name)
		if nerr != "" {
			return fmt.Errorf("%s", nerr)
		}
		in.ExtraChoices[i].Name = name
		key := strings.ToLower(name)
		if seenExtra[key] {
			return fmt.Errorf("each extra option needs its own name")
		}
		seenExtra[key] = true
		if len(extra.Values) > 20 {
			return fmt.Errorf("you can add up to 20 choices for %s", name)
		}
		for j, value := range extra.Values {
			cleaned, verr := models.SafeChoiceLabel(value, 40)
			if verr != "" {
				return fmt.Errorf("%s: %s", name, verr)
			}
			in.ExtraChoices[i].Values[j] = cleaned
		}
	}
	seenCans := make(map[int]bool, len(in.Packs))
	for _, p := range in.Packs {
		if p.Cans <= 0 {
			return fmt.Errorf("pack size must be at least 1 unit")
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
	seenLabel := make(map[string]bool, len(in.Weights))
	for i, w := range in.Weights {
		if math.IsNaN(w.Kg) || math.IsInf(w.Kg, 0) || w.Kg <= 0 || w.Kg > 999999.99 || math.Abs(w.Kg*100-math.Round(w.Kg*100)) > 0.000001 {
			return fmt.Errorf("weight must be positive and use at most two decimal places")
		}
		if math.IsNaN(w.Price) || math.IsInf(w.Price, 0) || w.Price < 0 || w.Price > 9999999999.99 {
			return fmt.Errorf("weight price must be ≥ 0")
		}
		if label := strings.TrimSpace(w.Label); label != "" {
			cleaned, lerr := models.SafeChoiceLabel(label, 40)
			if lerr != "" {
				return fmt.Errorf("pack name: %s", lerr)
			}
			in.Weights[i].Label = cleaned
			key := strings.ToLower(cleaned)
			if seenLabel[key] {
				return fmt.Errorf("duplicate pack name")
			}
			seenLabel[key] = true
			continue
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
