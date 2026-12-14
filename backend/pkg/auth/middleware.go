package auth

import (
	"encoding/json"
	"log"
	"net/http"
	"strings"
)

// Middleware establishes who is calling.
//
// In ModeRequired a valid token is the only way through. In ModeOff the
// request is let past with a subject taken on trust, so that the
// authorization checks in the handlers still have something to compare
// against and still run. That is the whole trick: the handlers do not know
// which mode is in force, so enabling auth later is a config change rather
// than a sweep through the codebase.
func Middleware(mode Mode, signer *Signer) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if mode == ModeOff {
				next.ServeHTTP(w, r.WithContext(
					WithSubject(r.Context(), Subject{
						DriverID: claimedDriverID(r),
						Verified: false,
					}),
				))
				return
			}

			token, err := BearerToken(r.Header.Get("Authorization"))
			if err != nil {
				unauthorized(w, "A bearer token is required.")
				return
			}

			subject, err := signer.Verify(token, nowFunc())
			if err != nil {
				switch {
				case err == ErrTokenExpired:
					unauthorized(w, "That token has expired. Request a new one.")
				default:
					// Everything else is reported identically: telling a
					// caller whether a token was malformed or merely
					// mis-signed helps nobody but somebody probing.
					unauthorized(w, "That token is not valid.")
				}
				return
			}

			next.ServeHTTP(w, r.WithContext(
				WithSubject(r.Context(), Subject{DriverID: subject, Verified: true}),
			))
		})
	}
}

// Optional verifies a token when one is present and lets the request through
// when it is not.
//
// For the bootstrap endpoints, which cannot require a token without a
// chicken-and-egg: you cannot enrol a device key without a token, and you
// cannot obtain a token without an enrolled key. A bad token is still
// rejected — "optional" means absent is allowed, not that forgery is.
//
// Handlers behind this must decide for themselves what an unverified caller
// may do. RegisterKey is the one that matters: first enrolment is open,
// replacing an existing key is not.
func Optional(mode Mode, signer *Signer) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			header := r.Header.Get("Authorization")

			if header == "" {
				subject := Subject{Verified: false}
				if mode == ModeOff {
					subject.DriverID = claimedDriverID(r)
				}
				next.ServeHTTP(w, r.WithContext(WithSubject(r.Context(), subject)))
				return
			}

			token, err := BearerToken(header)
			if err != nil {
				unauthorized(w, "That Authorization header is not a bearer token.")
				return
			}
			subject, err := signer.Verify(token, nowFunc())
			if err == ErrTokenAudience {
				// An account token, presented to a bootstrap endpoint. The
				// apps keep one in memory and attach it to everything, so
				// POST /sessions/refresh and POST /accounts arrive carrying
				// one; refusing it would 401 the very call a client makes to
				// recover from a 401. It establishes an account rather than a
				// driver, which is no authority over a driver profile —
				// MayActAs still refuses, because DriverID stays empty.
				if accountID, accountErr := signer.VerifyFor(
					token, AudienceAccount, nowFunc()); accountErr == nil {
					next.ServeHTTP(w, r.WithContext(WithSubject(r.Context(),
						Subject{AccountID: accountID, Verified: true})))
					return
				}
			}
			if err != nil {
				unauthorized(w, "That token is not valid.")
				return
			}
			next.ServeHTTP(w, r.WithContext(
				WithSubject(r.Context(), Subject{DriverID: subject, Verified: true}),
			))
		})
	}
}

// claimedDriverID finds the driver this request is acting for, without
// verifying anything. Only ever used in ModeOff.
//
// Checks the path first (/drivers/{id}, /drive-sessions/{id}), then an
// explicit header, then a body field. The header exists so a client can carry
// its identity through calls whose path has no id in it.
func claimedDriverID(r *http.Request) string {
	if id := strings.TrimSpace(r.Header.Get("X-Maple-Lane-Driver")); id != "" {
		return id
	}

	// /api/v1/drivers/{id}/...
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	for i, part := range parts {
		if part == "drivers" && i+1 < len(parts) {
			return parts[i+1]
		}
	}

	// A create or a session start carries it in the body. Peeking would
	// consume the body the handler needs, so this deliberately does not: in
	// ModeOff those handlers authorize trivially anyway, and in ModeRequired
	// the subject comes from the token instead.
	return ""
}

func unauthorized(w http.ResponseWriter, message string) {
	w.Header().Set("WWW-Authenticate", `Bearer realm="maplelane"`)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusUnauthorized)
	if err := json.NewEncoder(w).Encode(map[string]string{
		"code":    "unauthorized",
		"message": message,
	}); err != nil {
		log.Printf("auth: writing 401 failed: %v", err)
	}
}
