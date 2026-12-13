package drivers

import (
	"database/sql"
	"net/http"

	"github.com/go-chi/chi"
)

// RegisterRoutes mounts the driver endpoints, following Brahmi's
// RegisterRoutes(r, db) convention.
func RegisterRoutes(r chi.Router, db *sql.DB) {
	store := NewStore(db)

	r.Route("/drivers", func(r chi.Router) {
		r.Post("/", func(w http.ResponseWriter, r *http.Request) { CreateDriver(w, r, store) })
		r.Get("/{id}", func(w http.ResponseWriter, r *http.Request) { GetDriver(w, r, store) })
		r.Put("/{id}", func(w http.ResponseWriter, r *http.Request) { UpdateDriver(w, r, store) })
		r.Delete("/{id}", func(w http.ResponseWriter, r *http.Request) { DeleteDriver(w, r, store) })
	})

	// The weighting itself, so clients stop hardcoding it.
	r.Get("/scoring-model", GetScoringModel)

	// Scoring without the side effect, so Profile can show a live number
	// while the model stays entirely server-side.
	r.Post("/score-preview", PreviewScore)
}
