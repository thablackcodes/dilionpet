# DPK Petstore

Fullstack storefront for DPK Petstore — Go + HTMX, guest session cart (7-day TTL), checkout without payment yet.

## Run (local Postgres via Docker)

```bash
# start Postgres on localhost:5433
docker compose up -d db

# copy env and run
cp .env.example .env
make dev
```

Open http://localhost:8080

## Deploy

`docker-compose.yml` is the production stack: Postgres, the app, a backup job, and a restarter. Put it behind HTTPS. `APP_ENV=production` (or `ENV=production`) turns on secure cookies, so a plain `http://` login will not stick.

Set these in `.env` on the server (see `.env.example`). The database password must be URL-safe (no `@`, `:`, `/`, or `#`).

- `POSTGRES_PASSWORD`
- `SESSION_SECRET`
- `ADMIN_EMAIL` and `ADMIN_PASSWORD`

```bash
docker compose up -d --build
```

The app listens on port `8080` (override with `APP_PORT`). Postgres is not published on the host. Each service restarts after a crash (`unless-stopped`). If the app or database stays unhealthy, `autoheal` restarts that container.

Backups run on startup and then every 6 hours (`BACKUP_INTERVAL_SECONDS`). Dumps older than 14 days (`BACKUP_RETENTION_DAYS`) are deleted. Files land in `./backups/db` and `./backups/uploads`. Copy that folder off the server.

Restore a database dump:

```bash
docker compose exec -T db pg_restore -U "$POSTGRES_USER" -d "$POSTGRES_DB" --clean --if-exists < backups/db/dilionpet-TIMESTAMP.dump
```

Restore product photos:

```bash
docker compose cp backups/uploads/uploads-TIMESTAMP.tar.gz app:/tmp/uploads.tar.gz
docker compose exec app tar -xzf /tmp/uploads.tar.gz -C /app/web/static/img/uploads
```

### Product photo sizes

Uploads are stored three times in `product_images`: the original bytes (`image_data`), a web copy up to 1600 px (`web_data`), and a 640 px thumbnail (`thumb_data`). Templates and the cart ask for `?size=thumb` wherever the image is small, so cards download tens of KB instead of megabytes. Originals are never modified, so a better encoder can be applied later without re-uploading.

Photos uploaded before variant support have only the original. Build their variants once (safe to re-run; it only fills missing columns):

```bash
make imgfix                      # local, using DATABASE_URL from .env
docker compose exec app ./imgfix # or inside the running container
```

If you already have `DATABASE_URL` in `.env` (e.g. Render), `make run` / `go run ./cmd/server` uses that. Remote hosts get `sslmode=require` automatically when missing.

Optional env: `PORT`, `SESSION_SECRET`, `CART_TTL_DAYS` (default 7), `COOKIE_SECURE`, `ENV` (`APP_ENV` is also supported), `ADMIN_EMAIL`, `ADMIN_PASSWORD`, `SITE_URL`, `GOOGLE_SITE_VERIFICATION`, `GA_MEASUREMENT_ID`, `INDEXNOW_KEY`.

## SEO

The site ships with the technical SEO basics already wired up:

- `/robots.txt` and `/sitemap.xml` are generated from the live catalogue (every product, category, shop section and store page).
- Every page has a unique title, meta description, canonical URL, Open Graph/Twitter cards and JSON-LD structured data (PetStore + WebSite on all pages, Product + Breadcrumb on product pages, store pages get their own LocalBusiness markup).
- Cart, checkout and order pages are `noindex`.
- `SITE_URL` sets the public origin used in canonical/sitemap/schema URLs. It defaults to `https://www.dilionpet.com.ng`; set it if the domain changes.
- `GA_MEASUREMENT_ID` enables the optional Google Analytics 4 snippet.
- `INDEXNOW_KEY` enables Bing/Yandex instant indexing (`/KEY.txt` key file plus pings after product create/update/delete).

To get Google to index the site:

1. Add the domain in [Google Search Console](https://search.google.com/search-console) and verify ownership (DNS or the HTML tag — put the token in `GOOGLE_SITE_VERIFICATION`).
2. Submit `https://www.dilionpet.com.ng/sitemap.xml` under **Sitemaps**.
3. Use **URL Inspection → Request indexing** for the home page and a few key product pages.
4. Create a [Google Business Profile](https://business.google.com) for both stores with the same name, address and phone as the site. Local listings are the biggest driver for “pet shop near me” searches.
5. Keep product names/descriptions specific (e.g. “Royal Canin Mini Adult 8kg” rather than “dog food”), and add new products regularly — Google favours sites that stay active.

Ranking on page one is not guaranteed by code alone: it also needs backlinks (suppliers, local directories, social profiles), reviews, and time.

## Stores

Dedicated local landing pages for the two physical shops: `/stores`, `/stores/mayfair` and `/stores/aladanla`. Each store page carries its own LocalBusiness structured data, address, map embed and WhatsApp directions.

## Deploy host rules

The canonical host is the **www** subdomain. The edge (Caddy example in `deploy/Caddyfile`) permanently redirects the apex to it, and `SITE_URL` is set to `https://www.dilionpet.com.ng`.

- `https://dilionpet.com.ng` → 301 redirect to `https://www.dilionpet.com.ng` (+ any path)
- `https://www.dilionpet.com.ng` → serve the app

If the business ever wants the apex instead, flip `SITE_URL` and the redirect direction in `deploy/Caddyfile`.

## Admin

Open http://localhost:5050/admin/login (or your `PORT`).

Default credentials (override in `.env`):

- **Email:** `Dillonpetkennelandstore@gmail.com`
- **Password:** `Dilionpet2026` (bcrypt-hashed in memory at startup)

Admin can manage products (create / edit / delete), view all orders by reference, and update order + payment status.

### Category options

On the product form, "What customers can choose" decides which option sections a category offers: sizes (M/L/XL, 1 bag / half bag), colours, flavours, volume in ml, bag/weight sizes in kg, and can packs. Pick the options you want from the dropdown — the matching section opens below it. The flags are stored per category, so they apply to every product in it. Built-in categories start with their usual options; custom categories start empty. Saving a product with every option cleared removes the override and falls back to the built-in defaults.

### Stock and units

Customers only ever see **In stock** or **Out of stock**. The admin keeps the counts for auditing and low-stock alerts.

- **Dry food** stock is stored in kg. Set **Bag size (kg)** on the product and the stock field switches to bags: enter 2 bags of a 15 kg bag and 30 kg is stored. A 3 kg portion removes 3 kg.
- **Canned food** stock is stored in pieces (tins). Set **Pieces per pack** and the stock field switches to packs: enter 4 packs of 12 and 48 pieces is stored. Single tins, bundles and full packs all deduct the pieces they contain.
- Without a bag or pack size the admin form shows the raw kg or pieces, so an old estimate is never relabelled as "bags" or "packs" it may not be.
- The shop has a weight-range filter (500 g – 2 kg, 2 – 5 kg, 5 – 15 kg, 15 kg & up) that matches any weight option on a product.


## Features

- Landing, shop with filters/search, product detail
- About + Mayfair & Aladanla store maps
- Reviews / testimonials
- Session cart (cookie + DB), purged after 7 days
- Guest checkout → order `PENDING` / `UNPAID` (payment later)
- Admin dashboard for products and orders

## Store contact (on the site)

- **Email:** Dillonpetkennelandstore@gmail.com
- **WhatsApp:** 09159945611
- **Mayfair:** Ojeyemih Shopping Complex, Mayfair Area, opposite BIG Choice Communication / ACE Supermarket, Ile-Ife — [map](https://share.google/WzHnXCt4DSXBnPrWl)
- **Aladanla:** Aladanla Line 3 junction, opposite Rot-k Plaza, Ile-Ife — [map](https://share.google/vXHHAoiK7Zq6h6DPW)

## Layout

- `cmd/server` — app entry
- `internal/` — config, db, handlers, services, models
- `web/templates` + `web/static` — HTMX UI
