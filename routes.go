package main

import (
	"net/http"

	"github.com/DNMsnsn/gomid"
	"github.com/gorilla/mux"
)

func (s *Server) routes() http.Handler {
	r := mux.NewRouter()
	api := gomid.NewGroup(r).Subrouter("/api")

	// Chaînes de middlewares réutilisables.
	authenticated := gomid.Chain(s.auth.AuthMiddleware, s.loadUser())
	admin := gomid.Chain(authenticated, requireAdmin)

	// Publiques
	api.HandleFunc("/health", s.health).Methods(http.MethodGet)
	api.HandleFunc("/login", s.login).Methods(http.MethodPost)
	api.HandleFunc("/refresh", s.refresh).Methods(http.MethodPost)
	api.HandleFunc("/logout", s.logout).Methods(http.MethodPost)

	// Utilisateur connecté
	api.HandleFunc("/me", s.me, authenticated).Methods(http.MethodGet)

	// Clients : lecture / création / modification pour tout utilisateur connecté,
	// suppression réservée aux administrateurs.
	api.HandleFunc("/clients", s.listClients, authenticated).Methods(http.MethodGet)
	api.HandleFunc("/clients", s.createClient, authenticated).Methods(http.MethodPost)
	api.HandleFunc("/clients/{id:[0-9]+}", s.getClient, authenticated).Methods(http.MethodGet)
	api.HandleFunc("/clients/{id:[0-9]+}", s.updateClient, authenticated).Methods(http.MethodPut)
	api.HandleFunc("/clients/{id:[0-9]+}", s.deleteClient, admin).Methods(http.MethodDelete)

	// Gestion des utilisateurs : administrateurs uniquement
	users := api.Subrouter("/users", admin)
	users.HandleFunc("", s.listUsers).Methods(http.MethodGet)
	users.HandleFunc("", s.createUser).Methods(http.MethodPost)
	users.HandleFunc("/{id:[0-9]+}", s.getUser).Methods(http.MethodGet)
	users.HandleFunc("/{id:[0-9]+}", s.updateUser).Methods(http.MethodPut)
	users.HandleFunc("/{id:[0-9]+}", s.deleteUser).Methods(http.MethodDelete)

	// Middlewares globaux appliqués autour du routeur entier (et non via
	// gomid.Use) afin de couvrir aussi les 404/405 et surtout les requêtes
	// CORS préliminaires (OPTIONS), qu'une route avec .Methods() ne matche pas.
	return gomid.Apply(r, recoverer, requestLogger, s.cors())
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
