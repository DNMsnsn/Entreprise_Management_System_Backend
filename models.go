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
// Les dates sont des chaînes au format ISO "AAAA-MM-JJ" (valeur d'un <input type="date">).
type Client struct {
	ID int64 `gorm:"primaryKey" json:"id"`

	// Informations générales
	Entreprise string `gorm:"not null" json:"entreprise"`
	Adresse1   string `gorm:"column:adresse_1" json:"adresse_1"`
	Adresse2   string `gorm:"column:adresse_2;not null;default:''" json:"adresse_2"`
	Tel1       string `gorm:"column:tel_1" json:"tel_1"`
	Tel2       string `gorm:"column:tel_2;not null;default:''" json:"tel_2"`
	Mail1      string `gorm:"column:mail_1" json:"mail_1"`
	Mail2      string `gorm:"column:mail_2;not null;default:''" json:"mail_2"`
	Mail3      string `gorm:"column:mail_3;not null;default:''" json:"mail_3"`
	Pcharger   string `json:"pcharger"`

	// Informations techniques
	DNS       string `gorm:"column:dns" json:"dns"`
	DNSDtBuy  string `gorm:"column:dns_dt_buy" json:"dns_dt_buy"` // date d'achat du DNS
	DNSDtExp  string `gorm:"column:dns_dt_exp" json:"dns_dt_exp"` // date d'expiration du DNS (= échéance de paiement)
	Paid      bool   `gorm:"not null;default:false" json:"paid"`  // facture payée ou non
	SrvDtBuy  string `gorm:"column:srv_dt_buy" json:"srv_dt_buy"` // date d'achat du service
	Plan      string `json:"plan"`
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

const (
	statusOpen   = "open"
	statusClosed = "closed" // une discussion clôturée forme "l'archive"

	kindPayment = "payment"
	kindInfo    = "info"
)

// Notification est un message du système adressé à un utilisateur (ex. paiement).
type Notification struct {
	ID        int64      `gorm:"primaryKey" json:"id"`
	UserID    int64      `gorm:"not null;index" json:"userId"`
	Kind      string     `gorm:"not null" json:"kind"`
	Title     string     `gorm:"not null" json:"title"`
	Body      string     `gorm:"not null" json:"body"`
	ReadAt    *time.Time `json:"readAt"`
	CreatedAt time.Time  `json:"createdAt"`
}

// Conversation est une discussion ouverte par un utilisateur avec l'administration.
type Conversation struct {
	ID          int64  `gorm:"primaryKey"`
	UserID      int64  `gorm:"not null;index"` // l'utilisateur qui a ouvert la discussion
	Subject     string `gorm:"not null"`
	Status      string `gorm:"not null;index"`
	UserUnread  bool   `gorm:"not null"` // l'utilisateur a des messages non lus
	AdminUnread bool   `gorm:"not null"` // l'administration a des messages non lus
	ClosedAt    *time.Time
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

type Message struct {
	ID             int64  `gorm:"primaryKey"`
	ConversationID int64  `gorm:"not null;index"`
	SenderID       int64  `gorm:"not null"`
	FromAdmin      bool   `gorm:"not null"`
	Body           string `gorm:"not null"`
	Auto           bool   `gorm:"not null;default:false"` // réponse automatique de l'administration
	CreatedAt      time.Time
}
