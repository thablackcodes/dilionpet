-- Guest product ratings (one vote per browser session per product)
CREATE TABLE IF NOT EXISTS product_ratings (
  id TEXT PRIMARY KEY,
  product_id TEXT NOT NULL REFERENCES products(id) ON DELETE CASCADE,
  session_id TEXT NOT NULL,
  stars SMALLINT NOT NULL CHECK (stars BETWEEN 1 AND 5),
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  UNIQUE (product_id, session_id)
);

CREATE INDEX IF NOT EXISTS product_ratings_product_id_idx ON product_ratings (product_id);
