package services

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// CartService only cleans legacy DB carts. Active shopping cart lives in the browser.
type CartService struct {
	pool *pgxpool.Pool
	ttl  time.Duration
}

func NewCartService(pool *pgxpool.Pool, ttl time.Duration) *CartService {
	return &CartService{pool: pool, ttl: ttl}
}

func (s *CartService) PurgeExpired(ctx context.Context) (int64, error) {
	tag, err := s.pool.Exec(ctx, `DELETE FROM carts WHERE expires_at < NOW()`)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}
