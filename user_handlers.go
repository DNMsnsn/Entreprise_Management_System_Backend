package main

import (
	"errors"
	"net/http"
	"net/mail"
	"strconv"
	"strings"

	"github.com/DNMsnsn/gauth/password"
	"github.com/gorilla/mux"
	"gorm.io/gorm"
)

const errEmailTaken = "Cet email est déjà utilisé"

// ---------- Validation ----------

func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

func validateName(name string) string {
	if name == "" {
		return "Le nom est obligatoire"
	}
	if len([]rune(name)) > 100 {
		return "Le nom est trop long (100 caractères maximum)"
	}
	return ""
}

func validateEmail(email string) string {
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Address != email {
		return "Adresse email invalide"
	}
	return ""
}

func validateRole(role string) string {
	if role != RoleAdmin && role != RoleUser {
		return "Rôle invalide (admin ou user)"
	}
	return ""
}

func validatePassword(pw string) string {
	if len(pw) < 8 {
		return "Le mot de passe doit contenir au moins 8 caractères"
	}
	if len(pw) > 72 { // limite de bcrypt
		return "Le mot de passe est trop long (72 octets maximum)"
	}
	return ""
}

func userID(r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(mux.Vars(r)["id"], 10, 64)
	return id, err == nil && id > 0
}

// ---------- Handlers ----------

// GET /api/users
func (s *Server) listUsers(w http.ResponseWriter, r *http.Request) {
	users := []User{}
	if err := s.db.Order("id").Find(&users).Error; err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, users)
}

// GET /api/users/{id}
func (s *Server) getUser(w http.ResponseWriter, r *http.Request) {
	id, ok := userID(r)
	if !ok {
		writeError(w, http.StatusBadRequest, "Identifiant invalide")
		return
	}

	var user User
	if err := s.db.First(&user, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			writeError(w, http.StatusNotFound, "Utilisateur introuvable")
			return
		}
		serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, user)
}

// POST /api/users
func (s *Server) createUser(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name     string `json:"name"`
		Email    string `json:"email"`
		Password string `json:"password"`
		Role     string `json:"role"`
	}
	if err := decodeJSON(w, r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "Requête invalide")
		return
	}

	name := strings.TrimSpace(in.Name)
	email := normalizeEmail(in.Email)
	role := in.Role
	if role == "" {
		role = RoleUser
	}

	for _, msg := range []string{validateName(name), validateEmail(email), validateRole(role), validatePassword(in.Password)} {
		if msg != "" {
			writeError(w, http.StatusBadRequest, msg)
			return
		}
	}

	hash, err := password.HashPassword(in.Password)
	if err != nil {
		serverError(w, err)
		return
	}

	user := User{Name: name, Email: email, PasswordHash: hash, Role: role, Active: true}
	if err := s.db.Create(&user).Error; err != nil {
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			writeError(w, http.StatusConflict, errEmailTaken)
			return
		}
		serverError(w, err)
		return
	}

	writeJSON(w, http.StatusCreated, user)
}

// PUT /api/users/{id} : tous les champs sont optionnels, seuls ceux
// fournis sont modifiés. Un mot de passe fourni remplace l'ancien.
func (s *Server) updateUser(w http.ResponseWriter, r *http.Request) {
	id, ok := userID(r)
	if !ok {
		writeError(w, http.StatusBadRequest, "Identifiant invalide")
		return
	}

	var in struct {
		Name     *string `json:"name"`
		Email    *string `json:"email"`
		Password *string `json:"password"`
		Role     *string `json:"role"`
		Active   *bool   `json:"active"`
	}
	if err := decodeJSON(w, r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "Requête invalide")
		return
	}

	var user User
	if err := s.db.First(&user, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			writeError(w, http.StatusNotFound, "Utilisateur introuvable")
			return
		}
		serverError(w, err)
		return
	}

	self := currentUser(r).ID == user.ID
	updates := map[string]any{}
	revokeSessions := false

	if in.Name != nil {
		name := strings.TrimSpace(*in.Name)
		if msg := validateName(name); msg != "" {
			writeError(w, http.StatusBadRequest, msg)
			return
		}
		updates["name"] = name
	}
	if in.Email != nil {
		email := normalizeEmail(*in.Email)
		if msg := validateEmail(email); msg != "" {
			writeError(w, http.StatusBadRequest, msg)
			return
		}
		updates["email"] = email
	}
	if in.Role != nil && *in.Role != user.Role {
		if msg := validateRole(*in.Role); msg != "" {
			writeError(w, http.StatusBadRequest, msg)
			return
		}
		if self {
			writeError(w, http.StatusBadRequest, "Vous ne pouvez pas modifier votre propre rôle")
			return
		}
		updates["role"] = *in.Role
	}
	if in.Active != nil && *in.Active != user.Active {
		if self {
			writeError(w, http.StatusBadRequest, "Vous ne pouvez pas désactiver votre propre compte")
			return
		}
		updates["active"] = *in.Active
		revokeSessions = !*in.Active
	}
	if in.Password != nil && *in.Password != "" {
		if msg := validatePassword(*in.Password); msg != "" {
			writeError(w, http.StatusBadRequest, msg)
			return
		}
		hash, err := password.HashPassword(*in.Password)
		if err != nil {
			serverError(w, err)
			return
		}
		updates["password_hash"] = hash
		revokeSessions = true // le changement de mot de passe déconnecte l'utilisateur partout
	}

	if len(updates) == 0 {
		writeJSON(w, http.StatusOK, user)
		return
	}

	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&User{}).Where("id = ?", id).Updates(updates).Error; err != nil {
			return err
		}
		if revokeSessions {
			if err := tx.Where("user_id = ?", id).Delete(&RefreshToken{}).Error; err != nil {
				return err
			}
		}
		return tx.First(&user, id).Error
	})
	if err != nil {
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			writeError(w, http.StatusConflict, errEmailTaken)
			return
		}
		serverError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, user)
}

// DELETE /api/users/{id}
func (s *Server) deleteUser(w http.ResponseWriter, r *http.Request) {
	id, ok := userID(r)
	if !ok {
		writeError(w, http.StatusBadRequest, "Identifiant invalide")
		return
	}
	if currentUser(r).ID == id {
		writeError(w, http.StatusBadRequest, "Vous ne pouvez pas supprimer votre propre compte")
		return
	}

	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("user_id = ?", id).Delete(&RefreshToken{}).Error; err != nil {
			return err
		}
		if err := tx.Where("user_id = ?", id).Delete(&Notification{}).Error; err != nil {
			return err
		}
		if err := tx.Where("conversation_id IN (?)", tx.Model(&Conversation{}).Select("id").Where("user_id = ?", id)).Delete(&Message{}).Error; err != nil {
			return err
		}
		if err := tx.Where("user_id = ?", id).Delete(&Conversation{}).Error; err != nil {
			return err
		}
		res := tx.Delete(&User{}, id)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return gorm.ErrRecordNotFound
		}
		return nil
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		writeError(w, http.StatusNotFound, "Utilisateur introuvable")
		return
	}
	if err != nil {
		serverError(w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
