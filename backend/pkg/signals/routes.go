package signals

import (
	"database/sql"
	"net/http"

	"github.com/go-chi/chi"
)

func RegisterRoutes(r chi.Router, db *sql.DB, sessions SessionLookup, nearby NearbySource) {
	store := NewStore(db)

	r.Post("/drive-sessions/{id}/signals", func(w http.ResponseWriter, r *http.Request) {
		SendSignal(w, r, store, sessions, nearby)
	})
	r.Get("/drive-sessions/{id}/signals", func(w http.ResponseWriter, r *http.Request) {
		Inbox(w, r, store, sessions, nearby)
	})
}
