// Command imgfix backfills the web-sized and thumbnail copies of product
// photos that were uploaded before those variants existed. Originals are kept
// in image_data, so running it again is safe.
//
//	go run ./cmd/imgfix
//
// It reads DATABASE_URL from the environment or .env, like the server.
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/joho/godotenv"

	"github.com/pipthablack/dilionpet/internal/db"
	"github.com/pipthablack/dilionpet/internal/services"
)

func main() {
	_ = godotenv.Load()
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		log.Fatal("DATABASE_URL is required")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()

	pool, err := db.Connect(ctx, dsn)
	if err != nil {
		log.Fatal(err)
	}
	defer pool.Close()

	rows, err := pool.Query(ctx, `
		SELECT id FROM product_images
		WHERE image_data IS NOT NULL
		  AND (web_data IS NULL OR thumb_data IS NULL)
		ORDER BY created_at
	`)
	if err != nil {
		log.Fatal(err)
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			log.Fatal(err)
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("processing %d photos\n", len(ids))

	updated, skipped := 0, 0
	for i, id := range ids {
		var data []byte
		var mime string
		if err := pool.QueryRow(ctx,
			`SELECT image_data, COALESCE(image_mime, '') FROM product_images WHERE id = $1`, id).
			Scan(&data, &mime); err != nil {
			skipped++
			log.Printf("skip %s: %v", id, err)
			continue
		}
		variants, err := services.MakeImageVariants(data, mime)
		if err != nil {
			skipped++
			log.Printf("skip %s: %v", id, err)
			continue
		}
		if _, err := pool.Exec(ctx, `
			UPDATE product_images
			SET web_data = $2, web_mime = $3, thumb_data = $4, thumb_mime = $5
			WHERE id = $1
		`, id, variants.Web, variants.WebMIME, variants.Thumb, variants.ThumbMIME); err != nil {
			skipped++
			log.Printf("update %s: %v", id, err)
			continue
		}
		updated++
		if (i+1)%10 == 0 {
			fmt.Printf("%d/%d\n", i+1, len(ids))
		}
	}
	fmt.Printf("done: %d updated, %d skipped\n", updated, skipped)
}
