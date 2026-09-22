# Dilion Pet

Fullstack storefront for Dilion Pet (Ile-Ife) — Go + HTMX, guest session cart (7-day TTL), checkout without payment yet.

## Run (local Postgres via Docker)

```bash
# start Postgres on localhost:5433
docker compose up -d db

# copy env and run
cp .env.example .env
make dev
```

Open http://localhost:8080

If you already have `DATABASE_URL` in `.env` (e.g. Render), `make run` / `go run ./cmd/server` uses that. Remote hosts get `sslmode=require` automatically when missing.

Optional env: `PORT`, `SESSION_SECRET`, `CART_TTL_DAYS` (default 7), `COOKIE_SECURE`, `APP_ENV`, `ADMIN_EMAIL`, `ADMIN_PASSWORD`.

## Admin

Open http://localhost:5050/admin/login (or your `PORT`).

Default credentials (override in `.env`):

- **Email:** `Dillonpetkennelandstore@gmail.com`
- **Password:** `Dilionpet2026` (bcrypt-hashed in memory at startup)

Admin can manage products (create / edit / delete), view all orders by reference, and update order + payment status.

## Features

- Landing, shop with filters/search, product detail
- About + Mayfair & Aladanla store maps
- Stories / testimonials
- Session cart (cookie + DB), purged after 7 days
- Guest checkout → order `PENDING` / `UNPAID` (payment later)
- Admin dashboard for products and orders

## Store contact (on the site)

- **Email:** Dillonpetkennelandstore@gmail.com
- **WhatsApp:** 07087701706
- **Mayfair:** Ojeyemih Shopping Complex, Mayfair Area, opposite BIG Choice Communication / ACE Supermarket, Ile-Ife — [map](https://share.google/WzHnXCt4DSXBnPrWl)
- **Aladanla:** Aladanla Line 3 junction, opposite Rot-k Plaza, Ile-Ife — [map](https://share.google/vXHHAoiK7Zq6h6DPW)

## Layout

- `cmd/server` — app entry
- `internal/` — config, db, handlers, services, models
- `web/templates` + `web/static` — HTMX UI
