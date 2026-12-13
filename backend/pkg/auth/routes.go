package auth

import (
	"database/sql"
	"net/http"

	"github.com/go-chi/chi"
)

func RegisterRoutes(r chi.Router, db *sql.DB, signer *Signer) {
	store := NewStore(db)

	r.Route("/auth", func(r chi.Router) {
		r.Post("/device-key", func(w http.ResponseWriter, r *http.Request) {
			RegisterKey(w, r, store)
		})
		r.Post("/challenge", func(w http.ResponseWriter, r *http.Request) {
			Challenge(w, r, store)
		})
		r.Post("/token", func(w http.ResponseWriter, r *http.Request) {
			Token(w, r, store, signer)
		})
	})
}
