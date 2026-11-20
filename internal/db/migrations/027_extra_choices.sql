-- Named choice lists the admin invents (Material, Scent, Age) on top of the
-- built-in size/colour/flavour options. Category extras remember the names;
-- product extra_choices hold the values customers pick; order lines freeze
-- the pick that was made at checkout.
ALTER TABLE category_options ADD COLUMN IF NOT EXISTS extras JSONB NOT NULL DEFAULT '[]'::jsonb;
ALTER TABLE products ADD COLUMN IF NOT EXISTS extra_choices JSONB NOT NULL DEFAULT '[]'::jsonb;
ALTER TABLE order_items ADD COLUMN IF NOT EXISTS extras JSONB NOT NULL DEFAULT '[]'::jsonb;
