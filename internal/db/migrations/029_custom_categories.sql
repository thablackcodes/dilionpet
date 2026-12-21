-- Categories used to exist only while at least one product used them. The
-- admin can now create a category on its own page, so mark those rows as
-- pinned: cleanup must not remove them when the last product is deleted.
ALTER TABLE category_groups ADD COLUMN IF NOT EXISTS pinned BOOLEAN NOT NULL DEFAULT FALSE;

-- Tablets are sold either as one piece or as a full pack. Reuse the existing
-- pack rows (product_packs) and the "cans" option flag, but give the category
-- its own shop section so it appears in the Health aisle.
INSERT INTO category_groups (category, group_id, pinned)
VALUES ('TABLET', 'health', TRUE)
ON CONFLICT (category) DO UPDATE SET pinned = TRUE;

INSERT INTO category_options (category, cans)
VALUES ('TABLET', TRUE)
ON CONFLICT (category) DO UPDATE SET cans = TRUE;
