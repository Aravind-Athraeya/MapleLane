package routing

import (
	"net/http"

	"github.com/go-chi/chi"
)

func RegisterRoutes(r chi.Router, provider Provider, hotspots HotspotSource) {
	r.Get("/routes", func(w http.ResponseWriter, r *http.Request) {
		PlanRoute(w, r, provider, hotspots)
	})
}
