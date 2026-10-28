ALTER TABLE products
    ADD COLUMN IF NOT EXISTS weight_stock_kg NUMERIC(10, 3) NOT NULL DEFAULT 0
    CHECK (weight_stock_kg >= 0);

-- Existing weight products stored their stock as whole kilograms in quantity.
UPDATE products p
SET weight_stock_kg = p.quantity
WHERE EXISTS (
    SELECT 1 FROM product_weights pw WHERE pw.product_id = p.id
)
AND p.weight_stock_kg = 0;
