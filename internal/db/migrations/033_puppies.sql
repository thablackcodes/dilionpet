-- Puppies for sale. Each row is one puppy (or litter) profile managed from
-- the admin panel: breed, parents, photos and how many are still available.
CREATE TABLE IF NOT EXISTS puppies (
    id               TEXT PRIMARY KEY,
    name             TEXT NOT NULL DEFAULT '',
    breed            TEXT NOT NULL,
    gender           TEXT NOT NULL DEFAULT '',
    age_label        TEXT NOT NULL DEFAULT '',
    price            NUMERIC(10, 2) NOT NULL DEFAULT 0 CHECK (price >= 0),
    available_count  INT NOT NULL DEFAULT 0 CHECK (available_count >= 0),
    description      TEXT NOT NULL DEFAULT '',
    sire_details     TEXT NOT NULL DEFAULT '',
    dam_details      TEXT NOT NULL DEFAULT '',
    status           TEXT NOT NULL DEFAULT 'AVAILABLE'
        CHECK (status IN ('AVAILABLE', 'SOLD', 'HIDDEN')),
    featured         BOOLEAN NOT NULL DEFAULT FALSE,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_puppies_status ON puppies (status, featured DESC, created_at DESC);

CREATE TABLE IF NOT EXISTS puppy_images (
    id          TEXT PRIMARY KEY,
    puppy_id    TEXT NOT NULL REFERENCES puppies(id) ON DELETE CASCADE,
    position    INT NOT NULL DEFAULT 0,
    image_data  BYTEA,
    image_mime  TEXT,
    image_url   TEXT NOT NULL DEFAULT '',
    web_data    BYTEA,
    web_mime    TEXT,
    thumb_data  BYTEA,
    thumb_mime  TEXT,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_puppy_images_puppy ON puppy_images (puppy_id, position);
