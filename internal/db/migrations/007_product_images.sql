CREATE TABLE IF NOT EXISTS product_images (
    id          TEXT PRIMARY KEY,
    product_id  TEXT NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    position    INT NOT NULL DEFAULT 0,
    image_data  BYTEA,
    image_mime  TEXT,
    image_url   TEXT NOT NULL DEFAULT '',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_product_images_product ON product_images (product_id, position);

INSERT INTO product_images (id, product_id, position, image_data, image_mime, image_url)
SELECT
    md5('dilion:' || products.id || ':0'),
    products.id,
    0,
    products.image_data,
    products.image_mime,
    COALESCE(products.image_url, '')
FROM products
WHERE products.image_data IS NOT NULL OR COALESCE(products.image_url, '') <> '';