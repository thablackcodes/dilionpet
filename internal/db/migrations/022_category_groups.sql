-- Custom product categories are plain text on products. This table records
-- which storefront aisle (shop group) each custom category belongs to, so the
-- shop navigation and category chips can show it.
CREATE TABLE IF NOT EXISTS category_groups (
    category   TEXT PRIMARY KEY,
    group_id   TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
