.PHONY: run dev tidy

tidy:
	go mod tidy

run:
	go run ./cmd/server

dev:
	DATABASE_URL=postgres://dilionpet:dilionpet@localhost:5433/dilionpet?sslmode=disable PORT=8080 go run ./cmd/server

db-up:
	docker compose up -d db

db-down:
	docker compose down
