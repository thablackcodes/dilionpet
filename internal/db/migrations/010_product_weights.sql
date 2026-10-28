CREATE TABLE IF NOT EXISTS product_weights (
    id          TEXT PRIMARY KEY,
    product_id  TEXT NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    kg          NUMERIC(8, 2) NOT NULL CHECK (kg > 0),
    price       NUMERIC(12, 2) NOT NULL CHECK (price >= 0),
    position    INT NOT NULL DEFAULT 0,
    UNIQUE (product_id, kg)
);

CREATE INDEX IF NOT EXISTS idx_product_weights_product ON product_weights (product_id, position);

ALTER TABLE order_items ADD COLUMN IF NOT EXISTS weight_kg NUMERIC(8, 2) NOT NULL DEFAULT 0;
