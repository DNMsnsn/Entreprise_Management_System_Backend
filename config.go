package main

import (
	"bufio"
	"errors"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Port           string
	DatabaseURL    string
	JWTSecret      string
	FrontendOrigin string
	CookieSecure   bool
	RefreshTTL     time.Duration

	AdminName     string
	AdminEmail    string
	AdminPassword string
}

func loadConfig() (Config, error) {
	loadEnvFile(".env")

	days, err := strconv.Atoi(env("REFRESH_TOKEN_DAYS", "7"))
	if err != nil || days <= 0 {
		return Config{}, errors.New("REFRESH_TOKEN_DAYS doit être un entier positif")
	}

	cfg := Config{
		Port:           env("PORT", "8080"),
		DatabaseURL:    env("DATABASE_URL", "host=localhost user=postgres password=postgres dbname=lhcms port=5432 sslmode=disable"),
		JWTSecret:      os.Getenv("JWT_SECRET"),
		FrontendOrigin: env("FRONTEND_ORIGIN", "http://localhost:5173"),
		CookieSecure:   env("COOKIE_SECURE", "false") == "true",
		RefreshTTL:     time.Duration(days) * 24 * time.Hour,

		AdminName:     env("ADMIN_NAME", "Administrateur"),
		AdminEmail:    strings.ToLower(strings.TrimSpace(os.Getenv("ADMIN_EMAIL"))),
		AdminPassword: os.Getenv("ADMIN_PASSWORD"),
	}

	if len(cfg.JWTSecret) < 32 {
		return Config{}, errors.New("JWT_SECRET est obligatoire (32 caractères minimum)")
	}

	return cfg, nil
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// loadEnvFile lit un fichier .env (KEY=VALUE) sans dépendance externe.
// Les variables déjà définies dans l'environnement restent prioritaires.
func loadEnvFile(path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(strings.TrimPrefix(scanner.Text(), "\ufeff")) // retire le BOM UTF-8 éventuel
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		value = strings.Trim(strings.TrimSpace(value), `"'`)
		if os.Getenv(key) == "" {
			os.Setenv(key, value)
		}
	}
}
