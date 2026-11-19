.PHONY: run dev tidy imgfix

tidy:
	go mod tidy

run:
	go run ./cmd/server

dev:
	DATABASE_URL=postgres://dilionpet:dilionpet@localhost:5433/dilionpet?sslmode=disable PORT=8080 go run ./cmd/server

db-up:
	docker compose -f docker-compose.dev.yml up -d

db-down:
	docker compose -f docker-compose.dev.yml down

# One-off: create the web-sized and thumbnail copies of photos uploaded before
# image variants existed. Safe to re-run; only missing variants are built.
imgfix:
	go run ./cmd/imgfix
