ALTER TABLE products ADD COLUMN IF NOT EXISTS sizes JSONB NOT NULL DEFAULT '[]'::jsonb;
UPDATE products SET sizes = jsonb_build_array(jsonb_build_object('label', size, 'price', price, 'quantity', quantity)), size = '' WHERE category = 'CAGES' AND size <> '' AND sizes = '[]'::jsonb;
ALTER TABLE order_items ADD COLUMN IF NOT EXISTS cage_size TEXT NOT NULL DEFAULT '';
