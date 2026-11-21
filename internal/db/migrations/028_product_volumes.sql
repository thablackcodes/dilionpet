ALTER TABLE products
  ADD COLUMN IF NOT EXISTS volumes JSONB NOT NULL DEFAULT '[]'::jsonb;

ALTER TABLE order_items
  ADD COLUMN IF NOT EXISTS volume_ml INT NOT NULL DEFAULT 0;

UPDATE products
SET volumes = jsonb_build_array(
  jsonb_build_object('ml', volume_ml, 'price', price, 'quantity', quantity)
)
WHERE volume_ml > 0
  AND volumes = '[]'::jsonb;
