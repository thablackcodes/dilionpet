-- One percentage discount per product. It applies to the product and every
-- size, pack, volume or weight option under it. 0 means no discount.
ALTER TABLE products
    ADD COLUMN IF NOT EXISTS discount_percent INT NOT NULL DEFAULT 0
        CHECK (discount_percent BETWEEN 0 AND 90);
