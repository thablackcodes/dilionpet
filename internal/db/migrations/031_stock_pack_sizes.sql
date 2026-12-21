-- Stock is counted in the unit the shop keeps on the shelf (bags of dry food,
-- packs of canned food) while customers buy portions (kg, pieces). These
-- columns hold the conversion so one number can serve both.
ALTER TABLE products
    ADD COLUMN IF NOT EXISTS bag_size_kg NUMERIC(10, 3) NOT NULL DEFAULT 0
        CHECK (bag_size_kg >= 0),
    ADD COLUMN IF NOT EXISTS pieces_per_pack INT NOT NULL DEFAULT 0
        CHECK (pieces_per_pack >= 0);
