package main

import (
	"encoding/json"
	"log"
	"net/http"
)

func writeJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(data); err != nil {
		log.Printf("écriture JSON: %v", err)
	}
}

// writeError renvoie {"error": "..."} : c'est le format lu par le frontend.
func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

// serverError journalise l'erreur réelle et renvoie un message générique.
func serverError(w http.ResponseWriter, err error) {
	log.Printf("erreur interne: %v", err)
	writeError(w, http.StatusInternalServerError, "Erreur interne du serveur")
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20) // 1 Mo max
	return json.NewDecoder(r.Body).Decode(dst)
}
