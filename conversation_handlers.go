package main

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gorilla/mux"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// httpError permet à une transaction de renvoyer un code HTTP précis.
type httpError struct {
	status int
	msg    string
}

func (e *httpError) Error() string { return e.msg }

// replyError écrit la réponse adaptée : message précis pour un httpError, 500 sinon.
func replyError(w http.ResponseWriter, err error) {
	var he *httpError
	if errors.As(err, &he) {
		writeError(w, he.status, he.msg)
		return
	}
	serverError(w, err)
}

var (
	errConvNotFound = &httpError{http.StatusNotFound, "Discussion introuvable"}
	errConvClosed   = &httpError{http.StatusConflict, "Cette discussion est clôturée"}
)

type conversationView struct {
	ID          int64      `json:"id"`
	UserID      int64      `json:"userId"`
	UserName    string     `json:"userName"`
	UserEmail   string     `json:"userEmail"`
	Subject     string     `json:"subject"`
	Status      string     `json:"status"`
	Unread      bool       `json:"unread"` // non lu pour la personne qui consulte
	LastMessage string     `json:"lastMessage"`
	ClosedAt    *time.Time `json:"closedAt"`
	CreatedAt   time.Time  `json:"createdAt"`
	UpdatedAt   time.Time  `json:"updatedAt"`
}

type messageView struct {
	ID         int64     `json:"id"`
	FromAdmin  bool      `json:"fromAdmin"`
	SenderName string    `json:"senderName"`
	Body       string    `json:"body"`
	Auto       bool      `json:"auto"`
	CreatedAt  time.Time `json:"createdAt"`
}

// autoReplyText est le message envoyé automatiquement à l'ouverture d'une discussion.
func autoReplyText(name string) string {
	return "Bonjour " + name + ",\n\n" +
		"Nous avons bien reçu votre message et votre demande sera prise en charge. " +
		"Nous vous répondrons dans les plus brefs délais.\n\n" +
		"Cordialement,\nL'administration"
}

func isAdmin(u *User) bool { return u.Role == RoleAdmin }

func preview(text string, max int) string {
	text = strings.Join(strings.Fields(text), " ")
	runes := []rune(text)
	if len(runes) <= max {
		return text
	}
	return string(runes[:max]) + "…"
}

func conversationID(r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(mux.Vars(r)["id"], 10, 64)
	return id, err == nil && id > 0
}

// conversationViews prépare l'affichage de plusieurs discussions en un nombre
// fixe de requêtes (noms des utilisateurs + dernier message).
func (s *Server) conversationViews(convs []Conversation, caller *User) ([]conversationView, error) {
	views := make([]conversationView, 0, len(convs))
	if len(convs) == 0 {
		return views, nil
	}

	ids := make([]int64, len(convs))
	userIDs := make([]int64, len(convs))
	for i, c := range convs {
		ids[i], userIDs[i] = c.ID, c.UserID
	}

	var users []User
	if err := s.db.Where("id IN ?", userIDs).Find(&users).Error; err != nil {
		return nil, err
	}
	usersByID := make(map[int64]User, len(users))
	for _, u := range users {
		usersByID[u.ID] = u
	}

	var last []Message
	err := s.db.Raw(`SELECT DISTINCT ON (conversation_id) * FROM messages
		WHERE conversation_id IN ? AND auto = false ORDER BY conversation_id, id DESC`, ids).Scan(&last).Error
	if err != nil {
		return nil, err
	}
	lastByConv := make(map[int64]string, len(last))
	for _, m := range last {
		lastByConv[m.ConversationID] = preview(m.Body, 120)
	}

	for _, c := range convs {
		u := usersByID[c.UserID]
		unread := c.UserUnread
		if isAdmin(caller) {
			unread = c.AdminUnread
		}
		views = append(views, conversationView{
			ID: c.ID, UserID: c.UserID, UserName: u.Name, UserEmail: u.Email,
			Subject: c.Subject, Status: c.Status, Unread: unread,
			LastMessage: lastByConv[c.ID], ClosedAt: c.ClosedAt,
			CreatedAt: c.CreatedAt, UpdatedAt: c.UpdatedAt,
		})
	}
	return views, nil
}

// canAccess : un utilisateur ne voit que ses discussions (404 sinon, pour ne
// pas révéler l'existence des autres) ; un administrateur voit tout.
func canAccess(u *User, c *Conversation) bool {
	return isAdmin(u) || c.UserID == u.ID
}

// GET /api/conversations?status=open|closed
func (s *Server) listConversations(w http.ResponseWriter, r *http.Request) {
	me := currentUser(r)

	status := r.URL.Query().Get("status")
	if status == "" {
		status = statusOpen
	}
	if status != statusOpen && status != statusClosed {
		writeError(w, http.StatusBadRequest, "Statut invalide (open ou closed)")
		return
	}

	q := s.db.Where("status = ?", status)
	if !isAdmin(me) {
		q = q.Where("user_id = ?", me.ID)
	}

	var convs []Conversation
	if err := q.Order("updated_at DESC").Limit(200).Find(&convs).Error; err != nil {
		serverError(w, err)
		return
	}

	views, err := s.conversationViews(convs, me)
	if err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, views)
}

// POST /api/conversations : un utilisateur ouvre une discussion avec l'administration.
func (s *Server) createConversation(w http.ResponseWriter, r *http.Request) {
	me := currentUser(r)
	if isAdmin(me) {
		writeError(w, http.StatusForbidden, "Les administrateurs répondent aux discussions, ils n'en ouvrent pas")
		return
	}

	var in struct {
		Subject string `json:"subject"`
		Message string `json:"message"`
	}
	if err := decodeJSON(w, r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "Requête invalide")
		return
	}
	subject := strings.TrimSpace(in.Subject)
	body := strings.TrimSpace(in.Message)

	switch {
	case subject == "":
		writeError(w, http.StatusBadRequest, "L'objet est obligatoire")
		return
	case len([]rune(subject)) > 150:
		writeError(w, http.StatusBadRequest, "L'objet est trop long (150 caractères maximum)")
		return
	case body == "":
		writeError(w, http.StatusBadRequest, "Le message est obligatoire")
		return
	case len([]rune(body)) > 5000:
		writeError(w, http.StatusBadRequest, "Le message est trop long (5000 caractères maximum)")
		return
	}

	conv := Conversation{UserID: me.ID, Subject: subject, Status: statusOpen, AdminUnread: true}
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&conv).Error; err != nil {
			return err
		}

		if err := tx.Create(&Message{ConversationID: conv.ID, SenderID: me.ID, FromAdmin: false, Body: body}).Error; err != nil {
			return err
		}

		// Réponse automatique de l'administration. Elle ne change pas les indicateurs "non lu" :
		// l'administration n'a pas encore lu le message, et l'utilisateur voit déjà la discussion.
		return tx.Create(&Message{ConversationID: conv.ID, FromAdmin: true, Auto: true, Body: autoReplyText(me.Name)}).Error
	})
	if err != nil {
		serverError(w, err)
		return
	}

	views, err := s.conversationViews([]Conversation{conv}, me)
	if err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, views[0])
}

// GET /api/conversations/{id} : la discussion et ses messages. La consulter la marque comme lue.
func (s *Server) getConversation(w http.ResponseWriter, r *http.Request) {
	me := currentUser(r)
	id, ok := conversationID(r)
	if !ok {
		writeError(w, http.StatusBadRequest, "Identifiant invalide")
		return
	}

	var conv Conversation
	if err := s.db.First(&conv, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			replyError(w, errConvNotFound)
			return
		}
		serverError(w, err)
		return
	}
	if !canAccess(me, &conv) {
		replyError(w, errConvNotFound)
		return
	}

	// Marquer comme lu côté consultant (UpdateColumn : ne modifie pas updated_at).
	column := "user_unread"
	if isAdmin(me) {
		column = "admin_unread"
	}
	if err := s.db.Model(&Conversation{}).Where("id = ?", conv.ID).UpdateColumn(column, false).Error; err != nil {
		serverError(w, err)
		return
	}
	if isAdmin(me) {
		conv.AdminUnread = false
	} else {
		conv.UserUnread = false
	}

	var msgs []Message
	if err := s.db.Where("conversation_id = ?", conv.ID).Order("id").Limit(1000).Find(&msgs).Error; err != nil {
		serverError(w, err)
		return
	}

	senderIDs := make([]int64, 0, len(msgs))
	for _, m := range msgs {
		senderIDs = append(senderIDs, m.SenderID)
	}
	names := map[int64]string{}
	if len(senderIDs) > 0 {
		var senders []User
		if err := s.db.Select("id", "name").Where("id IN ?", senderIDs).Find(&senders).Error; err != nil {
			serverError(w, err)
			return
		}
		for _, u := range senders {
			names[u.ID] = u.Name
		}
	}

	messages := make([]messageView, 0, len(msgs))
	for _, m := range msgs {
		name := names[m.SenderID]
		if name == "" {
			name = "Administration" // compte supprimé
		}
		messages = append(messages, messageView{ID: m.ID, FromAdmin: m.FromAdmin, SenderName: name, Body: m.Body, Auto: m.Auto, CreatedAt: m.CreatedAt})
	}

	views, err := s.conversationViews([]Conversation{conv}, me)
	if err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"conversation": views[0], "messages": messages})
}

// POST /api/conversations/{id}/messages : répondre dans une discussion ouverte.
func (s *Server) sendMessage(w http.ResponseWriter, r *http.Request) {
	me := currentUser(r)
	id, ok := conversationID(r)
	if !ok {
		writeError(w, http.StatusBadRequest, "Identifiant invalide")
		return
	}

	var in struct {
		Body string `json:"body"`
	}
	if err := decodeJSON(w, r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "Requête invalide")
		return
	}
	body := strings.TrimSpace(in.Body)
	if body == "" {
		writeError(w, http.StatusBadRequest, "Le message est vide")
		return
	}
	if len([]rune(body)) > 5000 {
		writeError(w, http.StatusBadRequest, "Le message est trop long (5000 caractères maximum)")
		return
	}

	var msg Message
	err := s.db.Transaction(func(tx *gorm.DB) error {
		// Verrou : évite qu'un message soit ajouté pendant la clôture.
		var conv Conversation
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&conv, id).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return errConvNotFound
			}
			return err
		}
		if !canAccess(me, &conv) {
			return errConvNotFound
		}
		if conv.Status != statusOpen {
			return errConvClosed
		}

		msg = Message{ConversationID: conv.ID, SenderID: me.ID, FromAdmin: isAdmin(me), Body: body}
		if err := tx.Create(&msg).Error; err != nil {
			return err
		}

		// L'autre partie a désormais un message non lu ; la discussion remonte en tête.
		updates := map[string]any{"user_unread": isAdmin(me), "admin_unread": !isAdmin(me)}
		return tx.Model(&Conversation{}).Where("id = ?", conv.ID).Updates(updates).Error
	})
	if err != nil {
		replyError(w, err)
		return
	}

	writeJSON(w, http.StatusCreated, messageView{ID: msg.ID, FromAdmin: msg.FromAdmin, SenderName: me.Name, Body: msg.Body, CreatedAt: msg.CreatedAt})
}

// POST /api/conversations/{id}/close : l'administrateur clôture la discussion (elle passe aux archives).
func (s *Server) closeConversation(w http.ResponseWriter, r *http.Request) {
	me := currentUser(r)
	id, ok := conversationID(r)
	if !ok {
		writeError(w, http.StatusBadRequest, "Identifiant invalide")
		return
	}

	var conv Conversation
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&conv, id).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return errConvNotFound
			}
			return err
		}
		if conv.Status == statusClosed {
			return nil // déjà clôturée : opération idempotente
		}

		now := time.Now()
		updates := map[string]any{"status": statusClosed, "closed_at": now, "admin_unread": false, "user_unread": true}
		if err := tx.Model(&Conversation{}).Where("id = ?", conv.ID).Updates(updates).Error; err != nil {
			return err
		}
		return tx.First(&conv, id).Error
	})
	if err != nil {
		replyError(w, err)
		return
	}

	views, err := s.conversationViews([]Conversation{conv}, me)
	if err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, views[0])
}
