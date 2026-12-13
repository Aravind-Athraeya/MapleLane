package hotspots

import (
	"database/sql"
	"net/http"

	"github.com/go-chi/chi"
)

func RegisterRoutes(r chi.Router, db *sql.DB) {
	store := NewStore(db)

	r.Route("/hotspots", func(r chi.Router) {
		r.Get("/", func(w http.ResponseWriter, r *http.Request) { ListHotspots(w, r, store) })
		r.Get("/near", func(w http.ResponseWriter, r *http.Request) { ListNearbyHotspots(w, r, store) })
	})
}
