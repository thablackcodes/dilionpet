package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
	"golang.org/x/crypto/bcrypt"
)

type Config struct {
	Port              string
	DatabaseURL       string
	SessionSecret     string
	CartTTL           time.Duration
	CookieSecure      bool
	Env               string
	AdminEmail        string
	AdminPasswordHash []byte
	AdminEnabled      bool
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

	adminEmail := strings.TrimSpace(strings.ToLower(os.Getenv("ADMIN_EMAIL")))
	if adminEmail == "" {
		adminEmail = "dillonpetkennelandstore@gmail.com"
	}

	adminPass := os.Getenv("ADMIN_PASSWORD")
	if adminPass == "" {
		adminPass = "Dilionpet2026"
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(adminPass), bcrypt.DefaultCost)
	if err != nil {
		return nil, fmt.Errorf("hash admin password: %w", err)
	}

	return &Config{
		Port:              port,
		DatabaseURL:       dbURL,
		SessionSecret:     secret,
		CartTTL:           time.Duration(cartDays) * 24 * time.Hour,
		CookieSecure:      secure,
		Env:               env,
		AdminEmail:        adminEmail,
		AdminPasswordHash: hash,
		AdminEnabled:      true,
	}, nil
}

func (c *Config) CheckAdmin(email, password string) bool {
	if !c.AdminEnabled || c.AdminEmail == "" || len(c.AdminPasswordHash) == 0 {
		return false
	}
	email = strings.TrimSpace(strings.ToLower(email))
	if email != c.AdminEmail {
		return false
	}
	return bcrypt.CompareHashAndPassword(c.AdminPasswordHash, []byte(password)) == nil
}
