package config

import (
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/joho/godotenv"
	"github.com/kelseyhightower/envconfig"
	"golang.org/x/crypto/bcrypt"
)

type ConfigStruct struct {
	Port          string `envconfig:"PORT" default:"8080"`
	DatabaseURL   string `envconfig:"DATABASE_URL" required:"true"`
	SessionSecret string `envconfig:"SESSION_SECRET" required:"true"`
	CartTTLDays   int    `envconfig:"CART_TTL_DAYS" default:"7"`
	CookieSecure  bool   `envconfig:"COOKIE_SECURE"`
	Env           string `envconfig:"ENV" default:"development"`
	AppEnv        string `envconfig:"APP_ENV"`
	AdminEmail    string `envconfig:"ADMIN_EMAIL" required:"true"`
	AdminPassword string `envconfig:"ADMIN_PASSWORD" required:"true"`
}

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
	if err := godotenv.Load(); err != nil {
		log.Printf("no .env file found, relying on environment variables")
	}

	var values ConfigStruct
	if err := envconfig.Process("", &values); err != nil {
		return nil, fmt.Errorf("process config: %w", err)
	}
	// APP_ENV is retained as an alias for existing Docker and hosting settings.
	if strings.TrimSpace(values.AppEnv) != "" {
		values.Env = values.AppEnv
	}
	if values.CartTTLDays <= 0 {
		values.CartTTLDays = 7
	}

	adminPasswordHash, err := bcrypt.GenerateFromPassword([]byte(values.AdminPassword), bcrypt.DefaultCost)
	if err != nil {
		return nil, fmt.Errorf("hash admin password: %w", err)
	}
	log.Printf("configuration loaded")

	return &Config{
		Port:              values.Port,
		DatabaseURL:       values.DatabaseURL,
		SessionSecret:     values.SessionSecret,
		CartTTL:           time.Duration(values.CartTTLDays) * 24 * time.Hour,
		CookieSecure:      values.CookieSecure || strings.EqualFold(values.Env, "production"),
		Env:               values.Env,
		AdminEmail:        strings.TrimSpace(strings.ToLower(values.AdminEmail)),
		AdminPasswordHash: adminPasswordHash,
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
