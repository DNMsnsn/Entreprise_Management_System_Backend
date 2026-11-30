package main

import "time"

const (
	RoleAdmin = "admin"
	RoleUser  = "user"
)

// User est un compte qui peut se connecter à l'application.
type User struct {
	ID           int64     `gorm:"primaryKey" json:"id"`
	Name         string    `gorm:"not null" json:"name"`
	Email        string    `gorm:"uniqueIndex;not null" json:"email"`
	PasswordHash string    `gorm:"not null" json:"-"`
	Role         string    `gorm:"not null" json:"role"`
	Active       bool      `gorm:"not null" json:"active"`
	CreatedAt    time.Time `json:"createdAt"`
	UpdatedAt    time.Time `json:"updatedAt"`
}

// RefreshToken stocke le HASH d'un refresh token (jamais le token lui-même).
type RefreshToken struct {
	ID        int64     `gorm:"primaryKey"`
	UserID    int64     `gorm:"not null;index"`
	TokenHash string    `gorm:"uniqueIndex;not null"`
	ExpiresAt time.Time `gorm:"not null"`
	CreatedAt time.Time
}

// Client est une fiche client (page principale du frontend).
// Les noms JSON sont ceux utilisés par le formulaire React.
// Les dates restent des chaînes (ex. "19/06/2025") : le formulaire les saisit en texte libre.
type Client struct {
	ID int64 `gorm:"primaryKey" json:"id"`

	// Informations générales
	Entreprise string `gorm:"not null" json:"entreprise"`
	Adresse    string `json:"adresse"`
	Tel        string `json:"tel"`
	Mail       string `json:"mail"`
	Pcharger   string `json:"pcharger"`

	// Informations techniques
	DNS       string `gorm:"column:dns" json:"dns"`
	DNSDtBuy  string `gorm:"column:dns_dt_buy" json:"dns_dt_buy"`
	DNSDtExp  string `gorm:"column:dns_dt_exp" json:"dns_dt_exp"`
	Plan      string `json:"plan"`
	SrvDtBuy  string `gorm:"column:srv_dt_buy" json:"srv_dt_buy"`
	SrvDtExp  string `gorm:"column:srv_dt_exp" json:"srv_dt_exp"`
	Host      string `json:"host"`
	CpanelUnm string `gorm:"column:cpanel_unm" json:"cpanel_unm"`
	CpanelPsw string `gorm:"column:cpanel_psw" json:"cpanel_psw"`
	WpUnm     string `gorm:"column:wp_unm" json:"wp_unm"`
	WpPsw     string `gorm:"column:wp_psw" json:"wp_psw"`

	// Ingénieur
	EngNm   string `gorm:"column:eng_nm" json:"eng_nm"`
	EngTel  string `gorm:"column:eng_tel" json:"eng_tel"`
	EngMail string `gorm:"column:eng_mail" json:"eng_mail"`

	// Notifications ("fait" ou "pas encore") et observation
	Not1   string `gorm:"not null" json:"not1"`
	Not2   string `gorm:"not null" json:"not2"`
	Not3   string `gorm:"not null" json:"not3"`
	Observ string `json:"observ"`

	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}
