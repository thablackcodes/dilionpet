-- Public-facing order reference (short code shown to customers)
ALTER TABLE orders ADD COLUMN IF NOT EXISTS reference TEXT;

UPDATE orders
SET reference = 'DP-' || UPPER(SUBSTRING(REPLACE(id, '-', '') FROM 1 FOR 6))
WHERE reference IS NULL OR reference = '';

ALTER TABLE orders ALTER COLUMN reference SET NOT NULL;

CREATE UNIQUE INDEX IF NOT EXISTS orders_reference_uidx ON orders (reference);
