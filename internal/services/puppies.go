package services

import (
	"context"
	"fmt"
	"math"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/pipthablack/dilionpet/internal/models"
)

// puppyImageSQL is the primary photo for a puppy card.
const puppyImageSQL = `CASE
	WHEN EXISTS (SELECT 1 FROM puppy_images pi WHERE pi.puppy_id = pu.id)
		THEN (SELECT '/media/puppies/' || pi2.id FROM puppy_images pi2 WHERE pi2.puppy_id = pu.id ORDER BY pi2.position, pi2.created_at, pi2.id LIMIT 1)
	ELSE ''
END`

const puppySelect = `
	SELECT pu.id, pu.name, pu.breed, pu.gender, pu.age_label, pu.price, pu.available_count,
	       pu.description, pu.sire_details, pu.dam_details, pu.status, pu.featured, ` + puppyImageSQL + `,
	       pu.created_at
	FROM puppies pu
`

// PuppyService manages puppy profiles and their photos.
type PuppyService struct {
	pool *pgxpool.Pool
}

func NewPuppyService(pool *pgxpool.Pool) *PuppyService {
	return &PuppyService{pool: pool}
}

func scanPuppy(row scannable) (*models.Puppy, error) {
	var p models.Puppy
	var status string
	err := row.Scan(
		&p.ID, &p.Name, &p.Breed, &p.Gender, &p.AgeLabel, &p.Price, &p.AvailableCount,
		&p.Description, &p.SireDetails, &p.DamDetails, &status, &p.Featured, &p.ImageURL,
		&p.CreatedAt,
	)
	if err != nil {
		return nil, err
	}
	p.Status = models.PuppyStatus(status)
	return &p, nil
}

func scanPuppies(rows pgx.Rows) ([]models.Puppy, error) {
	var out []models.Puppy
	for rows.Next() {
		p, err := scanPuppy(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *p)
	}
	return out, rows.Err()
}

// ListPublic returns profiles shoppers may see (everything except hidden).
func (s *PuppyService) ListPublic(ctx context.Context) ([]models.Puppy, error) {
	rows, err := s.pool.Query(ctx, puppySelect+`
		WHERE pu.status <> 'HIDDEN'
		ORDER BY pu.featured DESC, pu.created_at DESC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanPuppies(rows)
}

// ListAdmin returns every profile, including hidden ones.
func (s *PuppyService) ListAdmin(ctx context.Context) ([]models.Puppy, error) {
	rows, err := s.pool.Query(ctx, puppySelect+`
		ORDER BY pu.featured DESC, pu.created_at DESC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanPuppies(rows)
}

func (s *PuppyService) GetByID(ctx context.Context, id string) (*models.Puppy, error) {
	row := s.pool.QueryRow(ctx, puppySelect+` WHERE pu.id = $1`, id)
	p, err := scanPuppy(row)
	if err == pgx.ErrNoRows {
		return nil, nil
	}
	return p, err
}

func (s *PuppyService) Images(ctx context.Context, puppyID string) ([]models.PuppyImage, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, puppy_id, position,
		       CASE WHEN image_data IS NOT NULL THEN '/media/puppies/' || id ELSE COALESCE(image_url, '') END
		FROM puppy_images
		WHERE puppy_id = $1
		ORDER BY position, created_at, id
	`, puppyID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []models.PuppyImage
	for rows.Next() {
		var img models.PuppyImage
		if err := rows.Scan(&img.ID, &img.PuppyID, &img.Position, &img.ImageURL); err != nil {
			return nil, err
		}
		out = append(out, img)
	}
	return out, rows.Err()
}

// Image returns one uploaded puppy photo. variant "thumb" asks for the
// card-sized copy; anything else returns the web-sized copy.
func (s *PuppyService) Image(ctx context.Context, id, variant string) (data []byte, remoteURL, mime string, err error) {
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
		`SELECT `+dataCol+`, `+mimeCol+`, image_url FROM puppy_images WHERE id = $1`, id).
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

// PuppyInput is the admin form for one puppy profile.
type PuppyInput struct {
	Name           string
	Breed          string
	Gender         string
	AgeLabel       string
	Price          float64
	AvailableCount int
	Description    string
	SireDetails    string
	DamDetails     string
	Status         models.PuppyStatus
	Featured       bool
	Images         []ProductImageInput
}

func validatePuppyInput(in *PuppyInput) error {
	if strings.TrimSpace(in.Breed) == "" {
		return fmt.Errorf("breed is required")
	}
	if len(in.Breed) > 120 {
		return fmt.Errorf("breed is too long")
	}
	switch in.Gender {
	case "", "Male", "Female":
	default:
		return fmt.Errorf("gender must be Male or Female")
	}
	if math.IsNaN(in.Price) || math.IsInf(in.Price, 0) || in.Price < 0 || in.Price > 99999999.99 {
		return fmt.Errorf("price must be a valid number")
	}
	if in.AvailableCount < 0 || in.AvailableCount > 100000 {
		return fmt.Errorf("available count must be between 0 and 100,000")
	}
	switch in.Status {
	case models.PuppyAvailable, models.PuppySold, models.PuppyHidden:
	default:
		return fmt.Errorf("status is invalid")
	}
	if len(in.Images) > MaxProductImages {
		return fmt.Errorf("you can add up to %d photos per puppy", MaxProductImages)
	}
	return nil
}

func normalizePuppyInput(in *PuppyInput) error {
	clean := func(field *string, max int, newlines bool) error {
		v, errText := models.SafeShopText(*field, max, newlines)
		if errText != "" {
			return fmt.Errorf("%s", errText)
		}
		*field = v
		return nil
	}
	if err := clean(&in.Name, 80, false); err != nil {
		return err
	}
	if err := clean(&in.Breed, 120, false); err != nil {
		return err
	}
	if err := clean(&in.AgeLabel, 60, false); err != nil {
		return err
	}
	if err := clean(&in.Description, 2000, true); err != nil {
		return err
	}
	if err := clean(&in.SireDetails, 800, true); err != nil {
		return err
	}
	if err := clean(&in.DamDetails, 800, true); err != nil {
		return err
	}
	switch strings.ToLower(strings.TrimSpace(in.Gender)) {
	case "male":
		in.Gender = "Male"
	case "female":
		in.Gender = "Female"
	case "":
		in.Gender = ""
	default:
		return fmt.Errorf("gender must be Male or Female")
	}
	return nil
}

func (s *PuppyService) insertPuppyImage(ctx context.Context, q execer, puppyID string, position int, img ProductImageInput) (string, error) {
	if img.ExistingID != "" {
		if _, err := q.Exec(ctx, `UPDATE puppy_images SET position = $2 WHERE id = $1`, img.ExistingID, position); err != nil {
			return "", err
		}
		return img.ExistingID, nil
	}
	imageID := newImageID()
	imageURL := img.URL
	var data []byte
	var mime any
	if len(img.Data) > 0 {
		imageURL = "/media/puppies/" + imageID
		data = img.Data
		if img.MIME != "" {
			mime = img.MIME
		}
	}
	if _, err := q.Exec(ctx, `
		INSERT INTO puppy_images (id, puppy_id, position, image_data, image_mime, image_url, web_data, web_mime, thumb_data, thumb_mime)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
	`, imageID, puppyID, position, data, mime, imageURL, img.WebData, img.WebMIME, img.ThumbData, img.ThumbMIME); err != nil {
		return "", err
	}
	return imageID, nil
}

func (s *PuppyService) puppyImageIDs(ctx context.Context, q queryExecer, puppyID string) ([]string, error) {
	rows, err := q.Query(ctx, `SELECT id FROM puppy_images WHERE puppy_id = $1 ORDER BY position, created_at`, puppyID)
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

func (s *PuppyService) savePuppyImages(ctx context.Context, q execer, puppyID string, images []ProductImageInput) error {
	for i, img := range images {
		if _, err := s.insertPuppyImage(ctx, q, puppyID, i, img); err != nil {
			return err
		}
	}
	return nil
}

func (s *PuppyService) Create(ctx context.Context, in PuppyInput) (*models.Puppy, error) {
	if err := normalizePuppyInput(&in); err != nil {
		return nil, err
	}
	if err := validatePuppyInput(&in); err != nil {
		return nil, err
	}
	id := uuid.NewString()
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `
		INSERT INTO puppies (id, name, breed, gender, age_label, price, available_count, description, sire_details, dam_details, status, featured)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)
	`, id, in.Name, in.Breed, in.Gender, in.AgeLabel, in.Price, in.AvailableCount, in.Description, in.SireDetails, in.DamDetails, string(in.Status), in.Featured); err != nil {
		return nil, err
	}
	if err := s.savePuppyImages(ctx, tx, id, in.Images); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return s.GetByID(ctx, id)
}

func (s *PuppyService) Update(ctx context.Context, id string, in PuppyInput) (*models.Puppy, error) {
	if err := normalizePuppyInput(&in); err != nil {
		return nil, err
	}
	if err := validatePuppyInput(&in); err != nil {
		return nil, err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	kept := make(map[string]bool, len(in.Images))
	for _, img := range in.Images {
		if img.ExistingID != "" {
			kept[img.ExistingID] = true
		}
	}
	existing, err := s.puppyImageIDs(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	for _, eid := range existing {
		if !kept[eid] {
			if _, err := tx.Exec(ctx, `DELETE FROM puppy_images WHERE id = $1`, eid); err != nil {
				return nil, err
			}
		}
	}

	tag, err := tx.Exec(ctx, `
		UPDATE puppies
		SET name = $2, breed = $3, gender = $4, age_label = $5, price = $6, available_count = $7,
		    description = $8, sire_details = $9, dam_details = $10, status = $11, featured = $12,
		    updated_at = NOW()
		WHERE id = $1
	`, id, in.Name, in.Breed, in.Gender, in.AgeLabel, in.Price, in.AvailableCount, in.Description, in.SireDetails, in.DamDetails, string(in.Status), in.Featured)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, nil
	}
	if err := s.savePuppyImages(ctx, tx, id, in.Images); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return s.GetByID(ctx, id)
}

func (s *PuppyService) Delete(ctx context.Context, id string) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM puppies WHERE id = $1`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}
