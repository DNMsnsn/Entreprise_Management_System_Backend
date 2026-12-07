package main

import (
	"errors"
	"fmt"
	"log"
	"os"
	"strings"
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

	// Évolution de la table clients (colonnes renommées / supprimées) AVANT AutoMigrate,
	// pour conserver les données existantes.
	if err := migrateClientColumns(db); err != nil {
		return nil, err
	}

	if err := db.AutoMigrate(&User{}, &RefreshToken{}, &Client{}, &Notification{}, &Conversation{}, &Message{}); err != nil {
		return nil, err
	}

	// Anciennes dates saisies en texte libre -> format AAAA-MM-JJ.
	if err := normalizeClientDates(db); err != nil {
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

// migrateClientColumns fait évoluer une table clients existante :
//   - adresse, tel, mail  ->  adresse_1, tel_1, mail_1 (renommées, données conservées)
//   - srv_dt_buy, srv_dt_exp : colonnes supprimées (dates de service retirées de l'application)
//
// Sur une base neuve (table absente) il n'y a rien à faire. La fonction est idempotente.
func migrateClientColumns(db *gorm.DB) error {
	m := db.Migrator()
	if !m.HasTable(&Client{}) {
		return nil
	}

	for _, r := range [][2]string{{"adresse", "adresse_1"}, {"tel", "tel_1"}, {"mail", "mail_1"}} {
		if m.HasColumn(&Client{}, r[0]) && !m.HasColumn(&Client{}, r[1]) {
			if err := m.RenameColumn(&Client{}, r[0], r[1]); err != nil {
				return fmt.Errorf("renommage de %s: %w", r[0], err)
			}
			log.Printf("Migration : colonne clients.%s renommée en %s", r[0], r[1])
		}
	}

	for _, col := range []string{"srv_dt_exp"} {
		if m.HasColumn(&Client{}, col) {
			if err := m.DropColumn(&Client{}, col); err != nil {
				return fmt.Errorf("suppression de %s: %w", col, err)
			}
			log.Printf("Migration : colonne clients.%s supprimée", col)
		}
	}
	return nil
}

// legacyDateLayouts : formats de dates saisis à la main avant le passage aux <input type="date">.
// L'ordre jour/mois/année est supposé (format français).
var legacyDateLayouts = []string{"2/1/2006", "2-1-2006", "2.1.2006", "2006-1-2", "2006/1/2"}

func parseLegacyDate(value string) string {
	value = strings.TrimSpace(value)
	for _, layout := range legacyDateLayouts {
		if t, err := time.Parse(layout, value); err == nil {
			return t.Format(dateLayout)
		}
	}
	return ""
}

// normalizeClientDates convertit les anciennes dates en texte libre ("19/06/2025")
// au format AAAA-MM-JJ. Une valeur non reconnue est vidée, et journalisée pour ne rien perdre en silence.
func normalizeClientDates(db *gorm.DB) error {
	for _, col := range []string{"dns_dt_buy", "dns_dt_exp", "srv_dt_buy"} {
		var rows []struct {
			ID    int64
			Value string
		}
		query := fmt.Sprintf(`SELECT id, %[1]s AS value FROM clients WHERE %[1]s <> '' AND %[1]s !~ '^[0-9]{4}-[0-9]{2}-[0-9]{2}$'`, col)
		if err := db.Raw(query).Scan(&rows).Error; err != nil {
			return err
		}

		for _, r := range rows {
			iso := parseLegacyDate(r.Value)
			if iso == "" {
				log.Printf("Migration : client %d, %s = %q non reconnue, champ vidé", r.ID, col, r.Value)
			}
			if err := db.Exec(fmt.Sprintf("UPDATE clients SET %s = ? WHERE id = ?", col), iso, r.ID).Error; err != nil {
				return err
			}
		}
	}
	return nil
}
