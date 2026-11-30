package main

import (
	"errors"
	"net/http"
	"time"

	"github.com/DNMsnsn/gauth/auth"
	"github.com/DNMsnsn/gauth/password"
	"gorm.io/gorm"
)

const refreshCookieName = "refresh_token"

var errInvalidSession = errors.New("session invalide")

// dummyHash sert à garder un temps de réponse comparable quand l'email
// n'existe pas (évite de révéler quels emails sont enregistrés).
var dummyHash, _ = password.HashPassword("mot-de-passe-factice")

// POST /api/login
func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := decodeJSON(w, r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "Requête invalide")
		return
	}

	var user User
	err := s.db.Where("email = ?", normalizeEmail(in.Email)).First(&user).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		serverError(w, err)
		return
	}

	hash := dummyHash
	if err == nil {
		hash = user.PasswordHash
	}
	passwordOK := password.CheckPasswordHash(in.Password, hash)

	if err != nil || !passwordOK {
		writeError(w, http.StatusUnauthorized, "Identifiants incorrects")
		return
	}
	if !user.Active {
		writeError(w, http.StatusForbidden, "Ce compte est désactivé")
		return
	}

	pair, expires, err := s.newSession(s.db, user.ID)
	if err != nil {
		serverError(w, err)
		return
	}
	s.setRefreshCookie(w, pair.RefreshToken, expires)

	writeJSON(w, http.StatusOK, map[string]any{
		"accessToken": pair.AccessToken,
		"user":        user,
	})
}

// POST /api/refresh : échange le cookie de refresh contre un nouvel access
// token. Le refresh token est tourné : l'ancien devient inutilisable.
func (s *Server) refresh(w http.ResponseWriter, r *http.Request) {
	cookie, err := r.Cookie(refreshCookieName)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "Session expirée")
		return
	}
	hash, err := s.auth.HashRefreshToken(cookie.Value)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "Session expirée")
		return
	}

	var (
		pair    *auth.TokenPair
		expires time.Time
	)
	err = s.db.Transaction(func(tx *gorm.DB) error {
		var stored RefreshToken
		if err := tx.Where("token_hash = ?", hash).First(&stored).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return errInvalidSession
			}
			return err
		}
		if !s.auth.ValidateRefreshToken(cookie.Value, stored.TokenHash) || time.Now().After(stored.ExpiresAt) {
			return errInvalidSession
		}

		// Supprimer l'ancien token. Si deux requêtes arrivent en même temps
		// avec le même cookie, une seule supprime la ligne : l'autre échoue.
		del := tx.Delete(&stored)
		if del.Error != nil {
			return del.Error
		}
		if del.RowsAffected == 0 {
			return errInvalidSession
		}

		var user User
		if err := tx.First(&user, stored.UserID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return errInvalidSession
			}
			return err
		}
		if !user.Active {
			return errInvalidSession
		}

		var err error
		pair, expires, err = s.newSession(tx, user.ID)
		return err
	})
	if errors.Is(err, errInvalidSession) {
		// Le cookie n'est volontairement pas effacé ici : si deux refresh
		// partent en parallèle, l'échec de l'un ne doit pas supprimer le
		// nouveau cookie posé par l'autre.
		writeError(w, http.StatusUnauthorized, "Session expirée")
		return
	}
	if err != nil {
		serverError(w, err)
		return
	}

	s.setRefreshCookie(w, pair.RefreshToken, expires)
	writeJSON(w, http.StatusOK, map[string]string{"accessToken": pair.AccessToken})
}

// POST /api/logout : révoque le refresh token et efface le cookie.
func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie(refreshCookieName); err == nil {
		if hash, err := s.auth.HashRefreshToken(cookie.Value); err == nil {
			if err := s.db.Where("token_hash = ?", hash).Delete(&RefreshToken{}).Error; err != nil {
				serverError(w, err)
				return
			}
		}
	}

	s.clearRefreshCookie(w)
	w.WriteHeader(http.StatusNoContent)
}

// GET /api/me
func (s *Server) me(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, currentUser(r))
}

// newSession génère une paire de tokens (gauth) et enregistre le hash du
// refresh token. Le cookie est posé par l'appelant une fois la transaction
// validée.
func (s *Server) newSession(tx *gorm.DB, userID int64) (*auth.TokenPair, time.Time, error) {
	pair, err := s.auth.GenerateTokenPair(userID)
	if err != nil {
		return nil, time.Time{}, err
	}
	hash, err := s.auth.HashRefreshToken(pair.RefreshToken)
	if err != nil {
		return nil, time.Time{}, err
	}

	// Ménage : on supprime les refresh tokens expirés de cet utilisateur.
	if err := tx.Where("user_id = ? AND expires_at < ?", userID, time.Now()).Delete(&RefreshToken{}).Error; err != nil {
		return nil, time.Time{}, err
	}

	expires := time.Now().Add(s.cfg.RefreshTTL)
	stored := RefreshToken{UserID: userID, TokenHash: hash, ExpiresAt: expires}
	if err := tx.Create(&stored).Error; err != nil {
		return nil, time.Time{}, err
	}

	return pair, expires, nil
}

func (s *Server) setRefreshCookie(w http.ResponseWriter, token string, expires time.Time) {
	http.SetCookie(w, &http.Cookie{
		Name:     refreshCookieName,
		Value:    token,
		Path:     "/api", // envoyé uniquement vers l'API
		Expires:  expires,
		MaxAge:   int(s.cfg.RefreshTTL.Seconds()),
		HttpOnly: true, // inaccessible au JavaScript
		Secure:   s.cfg.CookieSecure,
		SameSite: http.SameSiteLaxMode,
	})
}

func (s *Server) clearRefreshCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     refreshCookieName,
		Value:    "",
		Path:     "/api",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   s.cfg.CookieSecure,
		SameSite: http.SameSiteLaxMode,
	})
}
