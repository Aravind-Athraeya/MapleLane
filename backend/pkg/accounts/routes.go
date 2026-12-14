package accounts

import (
	"database/sql"
	"net/http"
	"time"

	"github.com/go-chi/chi"

	"maplelane/pkg/auth"
)

// RegisterPublicRoutes mounts what a caller with no account yet must reach.
//
// Signing up and signing in cannot require a token: they are how a token is
// obtained. Refresh is here too — it authenticates with the refresh token in
// its body rather than with an access token, which is the whole point of it,
// since the access token it replaces has usually expired by then.
//
// Explicit paths rather than r.Route("/sessions", ...), for the reason
// pkg/drivers records: Route mounts a subtree and would swallow the
// authenticated DELETE /sessions registered in the other group, answering it
// with a 401 instead.
func RegisterPublicRoutes(
	r chi.Router, db *sql.DB, signer *auth.Signer, accessTTL time.Duration,
) {
	registerPublic(r, NewStore(db), signer, accessTTL)
}

// registerPublic is the same with the store handed in, so the tests mount the
// routes main.go mounts rather than a second copy of them.
func registerPublic(
	r chi.Router, store *Store, signer *auth.Signer, accessTTL time.Duration,
) {
	// Builds the decoy hash now rather than during the first unregistered
	// sign-in, which would otherwise be the one request whose timing gave the
	// answer the shared error message exists to withhold.
	warmDecoy()

	r.Post("/accounts", func(w http.ResponseWriter, r *http.Request) {
		SignUp(w, r, store, signer, accessTTL)
	})
	r.Post("/sessions", func(w http.ResponseWriter, r *http.Request) {
		SignIn(w, r, store, signer, accessTTL)
	})
	r.Post("/sessions/refresh", func(w http.ResponseWriter, r *http.Request) {
		Refresh(w, r, store, signer, accessTTL)
	})
}

// RegisterRoutes mounts everything that needs a signed-in account.
//
// Mounted by main.go inside a group running auth.AccountMiddleware, which is a
// different group from the device-key one: an account access token and a
// device token are not interchangeable, and the audience in each is what keeps
// them apart.
func RegisterRoutes(r chi.Router, db *sql.DB) {
	registerAuthenticated(r, NewStore(db))
}

func registerAuthenticated(r chi.Router, store *Store) {
	r.Delete("/sessions", func(w http.ResponseWriter, r *http.Request) { SignOut(w, r, store) })
	r.Get("/accounts/me", func(w http.ResponseWriter, r *http.Request) { Me(w, r, store) })
	r.Put("/accounts/me/password", func(w http.ResponseWriter, r *http.Request) {
		ChangePassword(w, r, store)
	})
	r.Put("/accounts/me/driver", func(w http.ResponseWriter, r *http.Request) {
		LinkDriver(w, r, store)
	})
}
