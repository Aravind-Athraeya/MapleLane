package footage

import (
	"context"
	"database/sql"
	"net/http"

	"github.com/go-chi/chi"

	"maplelane/pkg/domain"
	"maplelane/pkg/storage"
)

// SessionLookup is the slice of the sessions store this package needs.
//
// An interface rather than the concrete store so footage does not import
// sessions, which would make the dependency circular the moment sessions
// wants to delete footage when a drive ends.
type SessionLookup interface {
	Find(ctx context.Context, id string) (domain.DriveSession, error)
}

func RegisterRoutes(r chi.Router, db *sql.DB, blobs storage.Store, sessions SessionLookup) {
	store := NewStore(db, blobs)

	r.Put("/drive-sessions/{id}/footage/{sequence}", func(w http.ResponseWriter, r *http.Request) {
		UploadSegment(w, r, store, sessions)
	})
	r.Get("/drive-sessions/{id}/footage", func(w http.ResponseWriter, r *http.Request) {
		ListWindow(w, r, store, sessions)
	})
	r.Post("/drive-sessions/{id}/footage/pin", func(w http.ResponseWriter, r *http.Request) {
		PinWindow(w, r, store, sessions)
	})
	r.Get("/footage/{id}", func(w http.ResponseWriter, r *http.Request) {
		DownloadSegment(w, r, store)
	})
}
