package main

import (
	"errors"
	"log"
	"os"
	"time"

	"github.com/DNMsnsn/gauth/password"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func connectDB(cfg Config) (*gorm.DB, error) {
	// TranslateError convertit les erreurs PostgreSQL en erreurs GORM
	// (ex. violation d'unicité -> gorm.ErrDuplicatedKey).
	db, err := gorm.Open(postgres.Open(cfg.DatabaseURL), &gorm.Config{
		TranslateError: true,
		// "record not found" est un cas normal (login raté, token inconnu) :
		// inutile de le journaliser comme une erreur.
		Logger: logger.New(log.New(os.Stderr, "", log.LstdFlags), logger.Config{
			SlowThreshold:             200 * time.Millisecond,
			LogLevel:                  logger.Warn,
			IgnoreRecordNotFoundError: true,
		}),
	})
	if err != nil {
		return nil, err
	}

	// Neon met la base en veille après un moment d'inactivité : on referme les
	// connexions inactives avant, pour ne jamais réutiliser une connexion morte.
	sqlDB, err := db.DB()
	if err != nil {
		return nil, err
	}
	sqlDB.SetMaxOpenConns(10)
	sqlDB.SetMaxIdleConns(5)
	sqlDB.SetConnMaxIdleTime(3 * time.Minute)
	sqlDB.SetConnMaxLifetime(30 * time.Minute)

	if err := db.AutoMigrate(&User{}, &RefreshToken{}, &Client{}); err != nil {
		return nil, err
	}

	return db, nil
}

// seedAdmin crée le premier administrateur si aucun utilisateur n'existe.
func (s *Server) seedAdmin() error {
	var count int64
	if err := s.db.Model(&User{}).Count(&count).Error; err != nil {
		return err
	}
	if count > 0 {
		log.Printf("%d utilisateur(s) déjà en base : aucun administrateur créé automatiquement", count)
		return nil
	}

	// Base vide : sans admin, personne ne pourrait se connecter. On échoue
	// donc bruyamment au lieu de démarrer un serveur inutilisable.
	if s.cfg.AdminEmail == "" || s.cfg.AdminPassword == "" {
		return errors.New("base vide : définissez ADMIN_EMAIL et ADMIN_PASSWORD dans le fichier .env")
	}
	if msg := validateEmail(s.cfg.AdminEmail); msg != "" {
		return errors.New("ADMIN_EMAIL invalide")
	}
	if msg := validatePassword(s.cfg.AdminPassword); msg != "" {
		return errors.New("ADMIN_PASSWORD invalide : " + msg)
	}

	hash, err := password.HashPassword(s.cfg.AdminPassword)
	if err != nil {
		return err
	}

	admin := User{
		Name:         s.cfg.AdminName,
		Email:        s.cfg.AdminEmail,
		PasswordHash: hash,
		Role:         RoleAdmin,
		Active:       true,
	}
	if err := s.db.Create(&admin).Error; err != nil {
		return err
	}

	log.Printf("Administrateur créé : %s", admin.Email)
	return nil
}
