-- Bag-style names for weight options ("1 bag", "Half bag") on top of the kg
-- value used for stock. Order lines keep the label that was shown at checkout
-- so a past order still reads "1 bag" after the admin renames it.
ALTER TABLE product_weights ADD COLUMN IF NOT EXISTS label TEXT NOT NULL DEFAULT '';
ALTER TABLE order_items ADD COLUMN IF NOT EXISTS weight_label TEXT NOT NULL DEFAULT '';
