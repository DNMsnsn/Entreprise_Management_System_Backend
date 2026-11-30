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

const (
	notifDone    = "fait"
	notifPending = "pas encore"
)

// ---------- Validation ----------

// cleanClient nettoie la saisie et renvoie un message d'erreur si elle est invalide.
func cleanClient(c *Client) string {
	// Les champs texte (hors observation) : espaces retirés, longueur limitée.
	fields := []*string{
		&c.Entreprise, &c.Adresse, &c.Tel, &c.Mail, &c.Pcharger,
		&c.DNS, &c.DNSDtBuy, &c.DNSDtExp, &c.Plan, &c.SrvDtBuy, &c.SrvDtExp, &c.Host,
		&c.CpanelUnm, &c.CpanelPsw, &c.WpUnm, &c.WpPsw,
		&c.EngNm, &c.EngTel, &c.EngMail,
	}
	for _, f := range fields {
		*f = strings.TrimSpace(*f)
		if len([]rune(*f)) > 255 {
			return "Un des champs est trop long (255 caractères maximum)"
		}
	}

	c.Observ = strings.TrimSpace(c.Observ)
	if len([]rune(c.Observ)) > 5000 {
		return "L'observation est trop longue (5000 caractères maximum)"
	}

	if c.Entreprise == "" {
		return "La raison sociale est obligatoire"
	}
	if c.Mail != "" && validateEmail(c.Mail) != "" {
		return "L'email du client est invalide"
	}
	if c.EngMail != "" && validateEmail(c.EngMail) != "" {
		return "L'email de l'ingénieur est invalide"
	}

	// Notifications : valeur par défaut "pas encore", sinon deux valeurs permises.
	for _, n := range []*string{&c.Not1, &c.Not2, &c.Not3} {
		if *n == "" {
			*n = notifPending
		}
		if *n != notifDone && *n != notifPending {
			return "Notification invalide (fait ou pas encore)"
		}
	}

	return ""
}

func clientID(r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(mux.Vars(r)["id"], 10, 64)
	return id, err == nil && id > 0
}

// ---------- Handlers ----------

// GET /api/clients
func (s *Server) listClients(w http.ResponseWriter, r *http.Request) {
	clients := []Client{}
	if err := s.db.Order("id").Find(&clients).Error; err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, clients)
}

// GET /api/clients/{id}
func (s *Server) getClient(w http.ResponseWriter, r *http.Request) {
	id, ok := clientID(r)
	if !ok {
		writeError(w, http.StatusBadRequest, "Identifiant invalide")
		return
	}

	var client Client
	if err := s.db.First(&client, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			writeError(w, http.StatusNotFound, "Client introuvable")
			return
		}
		serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, client)
}

// POST /api/clients
func (s *Server) createClient(w http.ResponseWriter, r *http.Request) {
	var client Client
	if err := decodeJSON(w, r, &client); err != nil {
		writeError(w, http.StatusBadRequest, "Requête invalide")
		return
	}
	if msg := cleanClient(&client); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}

	// L'id et les dates sont toujours attribués par le serveur.
	client.ID = 0
	client.CreatedAt = time.Time{}
	client.UpdatedAt = time.Time{}

	if err := s.db.Create(&client).Error; err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, client)
}

// PUT /api/clients/{id} : remplace tous les champs de la fiche
// (le formulaire envoie toujours la fiche complète).
func (s *Server) updateClient(w http.ResponseWriter, r *http.Request) {
	id, ok := clientID(r)
	if !ok {
		writeError(w, http.StatusBadRequest, "Identifiant invalide")
		return
	}

	var in Client
	if err := decodeJSON(w, r, &in); err != nil {
		writeError(w, http.StatusBadRequest, "Requête invalide")
		return
	}
	if msg := cleanClient(&in); msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}

	var existing Client
	if err := s.db.First(&existing, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			writeError(w, http.StatusNotFound, "Client introuvable")
			return
		}
		serverError(w, err)
		return
	}

	in.ID = existing.ID
	in.CreatedAt = existing.CreatedAt
	if err := s.db.Save(&in).Error; err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, in)
}

// DELETE /api/clients/{id}
func (s *Server) deleteClient(w http.ResponseWriter, r *http.Request) {
	id, ok := clientID(r)
	if !ok {
		writeError(w, http.StatusBadRequest, "Identifiant invalide")
		return
	}

	res := s.db.Delete(&Client{}, id)
	if res.Error != nil {
		serverError(w, res.Error)
		return
	}
	if res.RowsAffected == 0 {
		writeError(w, http.StatusNotFound, "Client introuvable")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
