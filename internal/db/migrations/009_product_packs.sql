CREATE TABLE IF NOT EXISTS product_packs (
    id          TEXT PRIMARY KEY,
    product_id  TEXT NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    cans        INT NOT NULL CHECK (cans > 0),
    price       NUMERIC(12, 2) NOT NULL CHECK (price >= 0),
    position    INT NOT NULL DEFAULT 0,
    UNIQUE (product_id, cans)
);

CREATE INDEX IF NOT EXISTS idx_product_packs_product ON product_packs (product_id, position);

ALTER TABLE order_items ADD COLUMN IF NOT EXISTS pack_cans INT NOT NULL DEFAULT 0;
