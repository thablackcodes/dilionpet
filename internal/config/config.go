package config

import (
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/joho/godotenv"
)

type Config struct {
	Port           string
	DatabaseURL    string
	SessionSecret  string
	CartTTL        time.Duration
	CookieSecure   bool
	Env            string
}

func Load() (*Config, error) {
	_ = godotenv.Load()

	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		return nil, fmt.Errorf("DATABASE_URL is required")
	}

	secret := os.Getenv("SESSION_SECRET")
	if secret == "" {
		secret = "dilionpet-dev-session-secret-change-me"
	}

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	cartDays := 7
	if v := os.Getenv("CART_TTL_DAYS"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			cartDays = n
		}
	}

	env := os.Getenv("APP_ENV")
	if env == "" {
		env = "development"
	}

	secure := os.Getenv("COOKIE_SECURE") == "true" || env == "production"

	return &Config{
		Port:          port,
		DatabaseURL:   dbURL,
		SessionSecret: secret,
		CartTTL:       time.Duration(cartDays) * 24 * time.Hour,
		CookieSecure:  secure,
		Env:           env,
	}, nil
}
