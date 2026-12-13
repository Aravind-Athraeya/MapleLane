package drivers

import (
	"database/sql"
	"net/http"

	"github.com/go-chi/chi"
)

// RegisterRoutes mounts the driver endpoints, following Brahmi's
// RegisterRoutes(r, db) convention.
// RegisterPublicRoutes mounts what a caller with no identity yet must reach.
//
// Creating a profile cannot require a token: it is the act that brings the
// thing a token would refer to into existence. The scoring model and the
// preview are public because they are the weighting itself, which every
// screen explains and no account owns.
func RegisterPublicRoutes(r chi.Router, db *sql.DB) {
	store := NewStore(db)

	r.Post("/drivers", func(w http.ResponseWriter, r *http.Request) {
		CreateDriver(w, r, store)
	})
	r.Get("/scoring-model", GetScoringModel)
	r.Post("/score-preview", PreviewScore)
}

// RegisterRoutes mounts everything that touches a specific driver's profile.
func RegisterRoutes(r chi.Router, db *sql.DB) {
	store := NewStore(db)

	// Explicit paths rather than r.Route("/drivers", ...): Route mounts a
	// subtree and would swallow the public POST /drivers registered in the
	// other group, answering it with a 401 instead.
	r.Get("/drivers/{id}", func(w http.ResponseWriter, r *http.Request) { GetDriver(w, r, store) })
	r.Put("/drivers/{id}", func(w http.ResponseWriter, r *http.Request) { UpdateDriver(w, r, store) })
	r.Delete("/drivers/{id}", func(w http.ResponseWriter, r *http.Request) { DeleteDriver(w, r, store) })
}
