package nearby

import (
	"database/sql"
	"net/http"

	"github.com/go-chi/chi"
)

func RegisterRoutes(r chi.Router, db *sql.DB) {
	store := NewStore(db)

	r.Get("/nearby-drivers", func(w http.ResponseWriter, r *http.Request) {
		ListNearbyDrivers(w, r, store)
	})
}
