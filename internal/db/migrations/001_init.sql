-- Dilion Pet storefront schema (guest session cart, no auth)

DO $$ BEGIN
    CREATE TYPE pet_category AS ENUM (
        'FOOD', 'TOYS', 'ACCESSORIES', 'GROOMING',
        'HEALTHCARE', 'BEDDING', 'TRAINING',
        'SUPPLEMENT', 'MULTIVITAMIN', 'TICK_TABLET', 'TICK_SPRAY',
        'SPONGE', 'CANNED_FOOD', 'DRY_FOOD',
        'DOG_CARRIER', 'CAGES'
    );
EXCEPTION WHEN duplicate_object THEN NULL;
END $$;

DO $$ BEGIN
    CREATE TYPE product_status AS ENUM ('AVAILABLE', 'SOLD', 'OUT_OF_STOCK');
EXCEPTION WHEN duplicate_object THEN NULL;
END $$;

DO $$ BEGIN
    CREATE TYPE order_status AS ENUM ('PENDING', 'ACCEPTED', 'IN_TRANSIT', 'DELIVERED');
EXCEPTION WHEN duplicate_object THEN NULL;
END $$;

DO $$ BEGIN
    CREATE TYPE payment_status AS ENUM ('UNPAID', 'PAID', 'REFUNDED');
EXCEPTION WHEN duplicate_object THEN NULL;
END $$;

CREATE TABLE IF NOT EXISTS products (
    id              TEXT PRIMARY KEY,
    name            TEXT NOT NULL,
    description     TEXT,
    product_status  product_status NOT NULL DEFAULT 'AVAILABLE',
    price           NUMERIC(10, 2) NOT NULL CHECK (price >= 0),
    quantity        INT NOT NULL DEFAULT 0 CHECK (quantity >= 0),
    category        pet_category NOT NULL,
    image_url       TEXT,
    featured        BOOLEAN NOT NULL DEFAULT FALSE,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_products_category ON products (category);
CREATE INDEX IF NOT EXISTS idx_products_featured ON products (featured) WHERE featured = TRUE;
CREATE INDEX IF NOT EXISTS idx_products_name ON products USING gin (to_tsvector('english', name));

CREATE TABLE IF NOT EXISTS carts (
    id          TEXT PRIMARY KEY,
    session_id  TEXT NOT NULL UNIQUE,
    expires_at  TIMESTAMPTZ NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_carts_expires_at ON carts (expires_at);
CREATE INDEX IF NOT EXISTS idx_carts_session_id ON carts (session_id);

CREATE TABLE IF NOT EXISTS cart_items (
    id          SERIAL PRIMARY KEY,
    cart_id     TEXT NOT NULL REFERENCES carts (id) ON DELETE CASCADE,
    product_id  TEXT NOT NULL REFERENCES products (id),
    quantity    INT NOT NULL DEFAULT 1 CHECK (quantity > 0),
    UNIQUE (cart_id, product_id)
);

CREATE TABLE IF NOT EXISTS orders (
    id                TEXT PRIMARY KEY,
    session_id        TEXT,
    customer_name     TEXT NOT NULL,
    customer_email    TEXT NOT NULL,
    customer_phone    TEXT NOT NULL,
    delivery_address  TEXT NOT NULL,
    total_amount      NUMERIC(10, 2) NOT NULL DEFAULT 0,
    status            order_status NOT NULL DEFAULT 'PENDING',
    payment_status    payment_status NOT NULL DEFAULT 'UNPAID',
    placed_at         TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS order_items (
    id              SERIAL PRIMARY KEY,
    order_id        TEXT NOT NULL REFERENCES orders (id) ON DELETE CASCADE,
    product_id      TEXT NOT NULL REFERENCES products (id),
    quantity        INT NOT NULL CHECK (quantity > 0),
    price_per_item  NUMERIC(10, 2) NOT NULL,
    total_price     NUMERIC(10, 2) NOT NULL
);

CREATE TABLE IF NOT EXISTS schema_migrations (
    version TEXT PRIMARY KEY,
    applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
