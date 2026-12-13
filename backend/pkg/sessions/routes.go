package sessions

import (
	"database/sql"
	"net/http"

	"github.com/go-chi/chi"
)

func RegisterRoutes(r chi.Router, db *sql.DB) {
	store := NewStore(db)

	r.Route("/drive-sessions", func(r chi.Router) {
		r.Post("/", func(w http.ResponseWriter, r *http.Request) { StartSession(w, r, store) })
		r.Get("/{id}", func(w http.ResponseWriter, r *http.Request) { GetSession(w, r, store) })
		r.Delete("/{id}", func(w http.ResponseWriter, r *http.Request) { EndSession(w, r, store) })
		r.Put("/{id}/position", func(w http.ResponseWriter, r *http.Request) {
			BroadcastPosition(w, r, store)
		})
	})
}
