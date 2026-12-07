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

	// Clients : interface d'administration, réservée aux administrateurs.
	api.HandleFunc("/clients", s.listClients, admin).Methods(http.MethodGet)
	api.HandleFunc("/clients", s.createClient, admin).Methods(http.MethodPost)
	api.HandleFunc("/clients/{id:[0-9]+}", s.getClient, admin).Methods(http.MethodGet)
	api.HandleFunc("/clients/{id:[0-9]+}", s.updateClient, admin).Methods(http.MethodPut)
	api.HandleFunc("/clients/{id:[0-9]+}", s.deleteClient, admin).Methods(http.MethodDelete)

	// Messagerie : utilisateur (ses discussions) ou administrateur (toutes).
	// Les contrôles d'accès fins sont faits dans les handlers.
	api.HandleFunc("/summary", s.summary, authenticated).Methods(http.MethodGet)
	api.HandleFunc("/conversations", s.listConversations, authenticated).Methods(http.MethodGet)
	api.HandleFunc("/conversations", s.createConversation, authenticated).Methods(http.MethodPost)
	api.HandleFunc("/conversations/{id:[0-9]+}", s.getConversation, authenticated).Methods(http.MethodGet)
	api.HandleFunc("/conversations/{id:[0-9]+}/messages", s.sendMessage, authenticated).Methods(http.MethodPost)
	api.HandleFunc("/conversations/{id:[0-9]+}/close", s.closeConversation, admin).Methods(http.MethodPost)

	// Notifications : chacun lit les siennes ; seul un administrateur en envoie.
	api.HandleFunc("/notifications", s.listNotifications, authenticated).Methods(http.MethodGet)
	api.HandleFunc("/notifications/read-all", s.readAllNotifications, authenticated).Methods(http.MethodPost)
	api.HandleFunc("/notifications/{id:[0-9]+}/read", s.readNotification, authenticated).Methods(http.MethodPost)
	api.HandleFunc("/admin/notifications", s.adminListNotifications, admin).Methods(http.MethodGet)
	api.HandleFunc("/admin/notifications", s.adminSendNotification, admin).Methods(http.MethodPost)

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
