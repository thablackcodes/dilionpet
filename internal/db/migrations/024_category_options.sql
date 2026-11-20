-- Per-category option flags. Built-in categories fall back to the defaults in
-- code when no row exists; a row means the admin has customised that category.
-- Custom categories have no defaults, so their row is the only source.
CREATE TABLE IF NOT EXISTS category_options (
    category    TEXT PRIMARY KEY,
    sizes       BOOLEAN NOT NULL DEFAULT FALSE,
    colors      BOOLEAN NOT NULL DEFAULT FALSE,
    weights     BOOLEAN NOT NULL DEFAULT FALSE,
    cans        BOOLEAN NOT NULL DEFAULT FALSE,
    flavors     BOOLEAN NOT NULL DEFAULT FALSE,
    volume      BOOLEAN NOT NULL DEFAULT FALSE,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
