-- Bag packs share stock units (1 bag and a custom "family pack" can both be 1)
-- so uniqueness is by name for bags and by kg only for unnamed kg packs.
ALTER TABLE product_weights DROP CONSTRAINT IF EXISTS product_weights_product_id_kg_key;
CREATE UNIQUE INDEX IF NOT EXISTS product_weights_product_kg_plain
    ON product_weights (product_id, kg) WHERE label = '';
CREATE UNIQUE INDEX IF NOT EXISTS product_weights_product_label
    ON product_weights (product_id, lower(label)) WHERE label <> '';
