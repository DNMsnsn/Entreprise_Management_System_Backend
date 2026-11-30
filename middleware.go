package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"time"

	"github.com/DNMsnsn/gauth/auth"
	"github.com/DNMsnsn/gomid"
	"gorm.io/gorm"
)

type userCtxKey struct{}

// currentUser renvoie l'utilisateur placé dans le contexte par loadUser.
func currentUser(r *http.Request) *User {
	u, _ := r.Context().Value(userCtxKey{}).(*User)
	return u
}

var recoverer = gomid.New(func(w http.ResponseWriter, r *http.Request, next gomid.Next) {
	defer func() {
		if rec := recover(); rec != nil {
			if rec == http.ErrAbortHandler {
				panic(rec)
			}
			log.Printf("panic: %v", rec)
			writeError(w, http.StatusInternalServerError, "Erreur interne du serveur")
		}
	}()
	next(r)
})

var requestLogger = gomid.New(func(w http.ResponseWriter, r *http.Request, next gomid.Next) {
	start := time.Now()
	next(r)
	log.Printf("%s %s (%s)", r.Method, r.URL.Path, time.Since(start).Round(time.Millisecond))
})

// cors autorise uniquement l'origine du frontend, cookies compris.
func (s *Server) cors() gomid.Middleware {
	return gomid.New(func(w http.ResponseWriter, r *http.Request, next gomid.Next) {
		h := w.Header()
		h.Add("Vary", "Origin")

		if r.Header.Get("Origin") == s.cfg.FrontendOrigin {
			h.Set("Access-Control-Allow-Origin", s.cfg.FrontendOrigin)
			h.Set("Access-Control-Allow-Credentials", "true")
			h.Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
			h.Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		}

		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return // on n'appelle pas next : la chaîne s'arrête ici
		}
		next(r)
	})
}

// loadUser s'exécute après AuthMiddleware (gauth) : il charge l'utilisateur
// depuis la base. Un compte supprimé ou désactivé perd donc l'accès
// immédiatement, sans attendre l'expiration de son access token.
func (s *Server) loadUser() gomid.Middleware {
	return gomid.New(func(w http.ResponseWriter, r *http.Request, next gomid.Next) {
		id, err := auth.GetUserID(r.Context())
		if err != nil {
			writeError(w, http.StatusUnauthorized, "Non authentifié")
			return
		}

		var user User
		err = s.db.First(&user, id).Error
		if errors.Is(err, gorm.ErrRecordNotFound) || (err == nil && !user.Active) {
			writeError(w, http.StatusUnauthorized, "Compte introuvable ou désactivé")
			return
		}
		if err != nil {
			serverError(w, err)
			return
		}

		ctx := context.WithValue(r.Context(), userCtxKey{}, &user)
		next(r.WithContext(ctx))
	})
}

var requireAdmin = gomid.New(func(w http.ResponseWriter, r *http.Request, next gomid.Next) {
	if u := currentUser(r); u == nil || u.Role != RoleAdmin {
		writeError(w, http.StatusForbidden, "Accès réservé aux administrateurs")
		return
	}
	next(r)
})
