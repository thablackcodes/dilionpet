-- Track the last edit of each product so sitemap.xml can report an accurate
-- lastmod per product page instead of a constant today().
ALTER TABLE products ADD COLUMN IF NOT EXISTS updated_at TIMESTAMPTZ;
UPDATE products SET updated_at = created_at WHERE updated_at IS NULL;
ALTER TABLE products ALTER COLUMN updated_at SET DEFAULT NOW();
ALTER TABLE products ALTER COLUMN updated_at SET NOT NULL;
