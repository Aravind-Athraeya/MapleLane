package drive

import (
	"database/sql"
	"net/http"

	"github.com/go-chi/chi"

	"maplelane/pkg/hotspots"
	"maplelane/pkg/nearby"
)

func RegisterRoutes(r chi.Router, db *sql.DB) {
	nearbyStore := nearby.NewStore(db)
	hotspotStore := hotspots.NewStore(db)

	r.Get("/drive-situation", func(w http.ResponseWriter, r *http.Request) {
		GetDriveSituation(w, r, nearbyStore, hotspotStore)
	})
}
