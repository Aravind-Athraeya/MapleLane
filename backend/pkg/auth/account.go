package auth

import (
	"context"
	"net/http"
	"time"
)

// This file is the second way to authenticate, added alongside the first
// rather than in place of it. Everything in auth.go and token.go about device
// keys still holds; what follows is what an email account needs on top.

// AccountFrom returns the account this request was authenticated as.
//
// Separate from SubjectFrom because the answer is categorically different: a
// handler asking "which account is this" must not be satisfied by a device-key
// caller who has a driver id and no account at all.
func AccountFrom(ctx context.Context) (string, bool) {
	subject, ok := SubjectFrom(ctx)
	if !ok || subject.AccountID == "" || !subject.Verified {
		return "", false
	}
	return subject.AccountID, true
}

// AccountMiddleware requires a valid account access token.
//
// Unlike Middleware this does not consult Mode, and the reason is the
// chicken-and-egg that Optional exists to solve going the other way. Device
// enrolment has to be reachable without a token, so it has to be possible to
// run with enforcement off. An account endpoint has no such problem: signing up
// and signing in are public and both hand back a token, so there is never a
// moment when a caller needs /accounts/me and cannot have a token. Honouring
// `off` here would mean either refusing every request — the endpoint needs an
// account id and nothing untrusted can supply one — or inventing an account
// from a header, which is an impersonation endpoint with extra steps.
//
// The practical consequence is that MAPLELANE_AUTH_MODE=off does not weaken
// account endpoints. It still governs everything it governed before.
func AccountMiddleware(signer *Signer) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if signer == nil {
				Unauthorized(w, "Accounts are not available on this deployment.")
				return
			}

			token, err := BearerToken(r.Header.Get("Authorization"))
			if err != nil {
				Unauthorized(w, "A bearer token is required.")
				return
			}

			accountID, err := signer.VerifyFor(token, AudienceAccount, nowFunc())
			if err != nil {
				if err == ErrTokenExpired {
					// Named, because the apps act on it: a 401 saying this is
					// the signal to spend the refresh token rather than to
					// throw the session away.
					Unauthorized(w, "That token has expired. Refresh it.")
					return
				}
				// A device token presented here lands in this branch, and is
				// reported as simply invalid. Saying "that is the wrong kind
				// of token" would be friendlier and would also confirm to an
				// attacker that a token they hold is genuine.
				Unauthorized(w, "That token is not valid.")
				return
			}

			next.ServeHTTP(w, r.WithContext(
				WithSubject(r.Context(), Subject{AccountID: accountID, Verified: true}),
			))
		})
	}
}

// Unauthorized writes the standard 401, with the challenge header a 401 is
// required to carry.
//
// Exported so pkg/accounts refuses in exactly the words the device-key
// middleware uses. Two packages inventing their own 401 body is how clients
// end up with two code paths for the same condition.
func Unauthorized(w http.ResponseWriter, message string) { unauthorized(w, message) }

// Now is the clock this package uses, exported so that callers which must
// agree with token expiry — refresh token lifetimes, lockout windows — can
// read the same one rather than keeping a second.
func Now() time.Time { return nowFunc() }
