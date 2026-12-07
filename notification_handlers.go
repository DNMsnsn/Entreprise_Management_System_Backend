package main

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gorilla/mux"
	"gorm.io/gorm"
)

// createNotifications enregistre une notification par destinataire.
// C'est le point d'entrée à réutiliser pour toute notification automatique future
// (ex. rappel d'échéance de paiement).
func (s *Server) createNotifications(userIDs []int64, kind, title, body string) error {
	notifs := make([]Notification, len(userIDs))
	for i, id := range userIDs {
		notifs[i] = Notification{UserID: id, Kind: kind, Title: title, Body: body}
	}
	return s.db.CreateInBatches(&notifs, 100).Error
}

// GET /api/summary : compteurs affichés dans les pastilles de navigation.
func (s *Server) summary(w http.ResponseWriter, r *http.Request) {
	me := currentUser(r)

	var unreadNotifications int64
	if err := s.db.Model(&Notification{}).Where("user_id = ? AND read_at IS NULL", me.ID).Count(&unreadNotifications).Error; err != nil {
		serverError(w, err)
		return
	}

	q := s.db.Model(&Conversation{})
	if isAdmin(me) {
		q = q.Where("status = ? AND admin_unread = ?", statusOpen, true)
	} else {
		q = q.Where("user_id = ? AND user_unread = ?", me.ID, true)
	}
	var unreadConversations int64
	if err := q.Count(&unreadConversations).Error; err != nil {
		serverError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]int64{
		"unreadNotifications": unreadNotifications,
		"unreadConversations": unreadConversations,
	})
}

// GET /api/notifications : mes notifications, les plus récentes d'abord.
func (s *Server) listNotifications(w http.ResponseWriter, r *http.Request) {
	notifs := []Notification{}
	if err := s.db.Where("user_id = ?", currentUser(r).ID).Order("id DESC").Limit(100).Find(&notifs).Error; err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, notifs)
}

// POST /api/notifications/{id}/read
func (s *Server) readNotification(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(mux.Vars(r)["id"], 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "Identifiant invalide")
		return
	}
	me := currentUser(r)

	var n Notification
	if err := s.db.Where("id = ? AND user_id = ?", id, me.ID).First(&n).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			writeError(w, http.StatusNotFound, "Notification introuvable")
			return
		}
		serverError(w, err)
		return
	}

	if n.ReadAt == nil {
		if err := s.db.Model(&Notification{}).Where("id = ?", n.ID).Update("read_at", time.Now()).Error; err != nil {
			serverError(w, err)
			return
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

// POST /api/notifications/read-all
func (s *Server) readAllNotifications(w http.ResponseWriter, r *http.Request) {
	err := s.db.Model(&Notification{}).
		Where("user_id = ? AND read_at IS NULL", currentUser(r).ID).
		Update("read_at", time.Now()).Error
	if err != nil {
		serverError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// POST /api/admin/notifications : envoyer une notification à un utilisateur ou à tous.
func (s *Server) adminSendNotification(w http.ResponseWriter, r *http.Request) {
	var in struct {
		UserID *int64 `json:"userId"`
		All    bool   `json:"all"`
		Kind   string `json:"kind"`
		Title  string `json:"title"`
		Body   string `json:"body"`
	}
	if err := decodeJSON(w, r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "Requête invalide")
		return
	}

	title := strings.TrimSpace(in.Title)
	body := strings.TrimSpace(in.Body)
	kind := in.Kind
	if kind == "" {
		kind = kindPayment
	}

	switch {
	case kind != kindPayment && kind != kindInfo:
		writeError(w, http.StatusBadRequest, "Type de notification invalide (payment ou info)")
		return
	case title == "":
		writeError(w, http.StatusBadRequest, "Le titre est obligatoire")
		return
	case len([]rune(title)) > 150:
		writeError(w, http.StatusBadRequest, "Le titre est trop long (150 caractères maximum)")
		return
	case body == "":
		writeError(w, http.StatusBadRequest, "Le message est obligatoire")
		return
	case len([]rune(body)) > 2000:
		writeError(w, http.StatusBadRequest, "Le message est trop long (2000 caractères maximum)")
		return
	}

	var recipients []int64
	if in.All {
		if err := s.db.Model(&User{}).Where("role = ? AND active = ?", RoleUser, true).Pluck("id", &recipients).Error; err != nil {
			serverError(w, err)
			return
		}
		if len(recipients) == 0 {
			writeError(w, http.StatusBadRequest, "Aucun utilisateur actif à notifier")
			return
		}
	} else {
		if in.UserID == nil {
			writeError(w, http.StatusBadRequest, "Choisissez un destinataire")
			return
		}
		var target User
		if err := s.db.Where("id = ? AND role = ?", *in.UserID, RoleUser).First(&target).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				writeError(w, http.StatusNotFound, "Utilisateur introuvable")
				return
			}
			serverError(w, err)
			return
		}
		recipients = []int64{target.ID}
	}

	if err := s.createNotifications(recipients, kind, title, body); err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]int{"sent": len(recipients)})
}

type sentNotification struct {
	Notification
	UserName  string `json:"userName"`
	UserEmail string `json:"userEmail"`
}

// GET /api/admin/notifications : historique des notifications envoyées (100 dernières).
func (s *Server) adminListNotifications(w http.ResponseWriter, r *http.Request) {
	rows := []sentNotification{}
	err := s.db.Table("notifications").
		Select("notifications.*, users.name AS user_name, users.email AS user_email").
		Joins("LEFT JOIN users ON users.id = notifications.user_id").
		Order("notifications.id DESC").Limit(100).
		Scan(&rows).Error
	if err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, rows)
}
