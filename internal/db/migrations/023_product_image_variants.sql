-- Browser-facing copies of each product photo. The original bytes in
-- image_data are kept untouched; these columns hold a web-sized version and a
-- card-sized thumbnail so the shop never ships multi-megabyte camera files.
ALTER TABLE product_images ADD COLUMN IF NOT EXISTS web_data BYTEA;
ALTER TABLE product_images ADD COLUMN IF NOT EXISTS web_mime TEXT;
ALTER TABLE product_images ADD COLUMN IF NOT EXISTS thumb_data BYTEA;
ALTER TABLE product_images ADD COLUMN IF NOT EXISTS thumb_mime TEXT;
