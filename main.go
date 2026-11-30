package main

import (
	"log"
	"net/http"
	"time"

	"github.com/DNMsnsn/gauth/auth"
	"gorm.io/gorm"
)

// Server regroupe les dépendances partagées par les handlers.
type Server struct {
	cfg  Config
	db   *gorm.DB
	auth *auth.Auth
}

func main() {
	cfg, err := loadConfig()
	if err != nil {
		log.Fatal(err)
	}

	db, err := connectDB(cfg)
	if err != nil {
		log.Fatalf("connexion à la base: %v", err)
	}

	a, err := auth.New(auth.Config{
		JWTSecret:           []byte(cfg.JWTSecret),
		AccessTokenDuration: 15 * time.Minute,
	})
	if err != nil {
		log.Fatal(err)
	}

	srv := &Server{cfg: cfg, db: db, auth: a}

	if err := srv.seedAdmin(); err != nil {
		log.Fatalf("création de l'administrateur: %v", err)
	}

	httpServer := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           srv.routes(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	log.Printf("API à l'écoute sur http://localhost:%s", cfg.Port)
	log.Fatal(httpServer.ListenAndServe())
}
