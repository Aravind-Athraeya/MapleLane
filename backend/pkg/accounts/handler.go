// Package accounts is email and password sign-in, added alongside device keys
// rather than in place of them.
//
// # The objection, and why it was overruled
//
// pkg/auth says there are no passwords here, and the migration that created it
// says a password "would be the first piece of identifying data the app ever
// collected, and the first thing it could leak". That reasoning has not become
// wrong. It was overruled deliberately, because accounts buy three things a
// device key cannot: a profile that survives a lost phone, the same driver on
// two devices, and a way to reach a person.
//
// # How the cost is contained
//
// An account is not a driver. This package reads `accounts`, `refresh_tokens`
// and `signin_attempts` and nothing else; `drivers` gained no identity column, and
// every endpoint that serves one driver's data to another — /nearby-drivers,
// drive sessions, signals, footage — queries tables with no path to this one.
// So the property that actually protects people survives: another driver cannot
// learn who you are, because the rows they are served never touch the table
// that knows.
//
// Nothing reversible is stored. The password is an argon2id PHC string; the
// refresh token is a SHA-256 digest of bytes the service hands over once and
// never keeps. The hash does not appear in any type with a json tag anywhere in
// this package, which TestNoResponseLeaksTheHash enforces rather than trusting.
//
// # What is deliberately missing
//
// No email verification, so an address here is unproven. No password reset, so
// a forgotten password is an unrecoverable account. Both are real gaps, both
// are named in docs/AUTH_CONTRACT.md, and both need a mail sender this service
// does not have.
//
// And one that is not about mail: sign-up still answers 409 for an address that
// is already registered, which tells an attacker in one request what the
// address-keyed sign-in lockout below costs them ten to learn. See the "Known
// gaps" section of docs/AUTH_CONTRACT.md for why that cannot honestly be fixed
// without verification, and for what it means for how much the lockout buys.
package accounts

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strconv"
	"time"

	"maplelane/pkg/auth"
	"maplelane/pkg/httpx"
)

// Error codes the contract names, which httpx does not already define.
//
// Declared here rather than added to pkg/httpx: these three are meaningful to
// this feature and to no other handler in the service, and httpx's list is the
// vocabulary every client already knows. "unauthorized" is spelled to match
// what pkg/auth's middleware writes, so a client sees one code for a failed
// authentication whichever layer refused it.
const (
	CodeUnauthorized = "unauthorized"
	CodeConflict     = "conflict"
	CodeRateLimited  = "rate_limited"
)

// signInRefusal is the one answer a failed sign-in ever gives.
//
// Wrong email and wrong password are reported identically, because telling
// them apart tells an attacker which half to keep. The timing is equalised to
// match — see burnTime in password.go — since a response that arrives in a
// microsecond for an unknown address and a tenth of a second for a known one
// answers the question this message refuses to.
const signInRefusal = "That email and password do not match."

// maxBodyBytes caps what an unauthenticated endpoint will read.
const maxBodyBytes = 16 * 1024

// CredentialsRequest is an email and a password.
type CredentialsRequest struct {
	Email string `json:"email" example:"someone@example.com"`
	// Password must be at least twelve characters. Length is the only rule:
	// composition requirements push people towards predictable substitutions
	// and away from the long ordinary phrases that are genuinely hard to guess.
	Password string `json:"password" example:"correct horse battery staple"`
} // @name CredentialsRequest

// RefreshRequest presents an opaque refresh token.
type RefreshRequest struct {
	RefreshToken string `json:"refresh_token"`
} // @name RefreshRequest

// ChangePasswordRequest changes a password, proving the old one first.
type ChangePasswordRequest struct {
	CurrentPassword string `json:"current_password"`
	NewPassword     string `json:"new_password"`
} // @name ChangePasswordRequest

// LinkDriverRequest attaches a driving profile to an account.
type LinkDriverRequest struct {
	DriverID string `json:"driver_id" format:"uuid"`
} // @name LinkDriverRequest

// SessionResponse is what signing up, signing in and refreshing all return.
//
// The only place in this service that a raw refresh token appears in a
// response body. It is handed over once; the service keeps a SHA-256 of it and
// cannot produce it again.
type SessionResponse struct {
	AccountID string `json:"account_id" example:"7c3f1a2e-5b6d-4e8f-9a0b-1c2d3e4f5a6b"`
	// DriverID is null until the account is linked to a driving profile. A
	// pointer rather than an empty string so "not linked" is not spelled the
	// same way as "linked to nothing".
	DriverID     *string   `json:"driver_id"`
	AccessToken  string    `json:"access_token"`
	RefreshToken string    `json:"refresh_token"`
	ExpiresAt    time.Time `json:"expires_at"`
} // @name SessionResponse

// AccountResponse is your own account. There is no endpoint that returns
// anybody else's, and no type here that could carry one.
type AccountResponse struct {
	AccountID   string     `json:"account_id" example:"7c3f1a2e-5b6d-4e8f-9a0b-1c2d3e4f5a6b"`
	Email       string     `json:"email" example:"someone@example.com"`
	DriverID    *string    `json:"driver_id"`
	CreatedAt   time.Time  `json:"created_at"`
	LastLoginAt *time.Time `json:"last_login_at"`
} // @name AccountResponse

func driverPointer(a account) *string {
	if !a.driverID.Valid {
		return nil
	}
	id := a.driverID.String
	return &id
}

// SignUp registers an account and signs it in.
//
// @Summary      Create an account
// @Description  Registers an email and a password and returns a signed-in session. The password is stored as an argon2id hash and the refresh token only as a SHA-256 digest, so neither can be recovered from the database. The email address is not verified — there is no mail sender — so an address here proves nothing beyond that somebody typed it.
// @Tags         Accounts
// @Accept       json
// @Produce      json
// @Param        body  body      CredentialsRequest  true  "Email and password"
// @Success      201   {object}  SessionResponse
// @Failure      400   {object}  ErrorResponse  "Malformed JSON"
// @Failure      409   {object}  ErrorResponse  "That email is already registered"
// @Failure      422   {object}  ErrorResponse  "Malformed email, or a password shorter than 12 characters"
// @Router       /accounts [post]
func SignUp(w http.ResponseWriter, r *http.Request, store *Store, signer *auth.Signer, ttl time.Duration) {
	var payload CredentialsRequest
	if !decode(w, r, &payload) {
		return
	}

	email := NormaliseEmail(payload.Email)
	if err := validateEmail(email); err != nil {
		httpx.Error(w, http.StatusUnprocessableEntity, httpx.CodeValidationFailed, err.Error())
		return
	}
	if err := validatePassword(payload.Password); err != nil {
		httpx.Error(w, http.StatusUnprocessableEntity, httpx.CodeValidationFailed, err.Error())
		return
	}

	hash, err := HashPassword(payload.Password, store.params)
	if err != nil {
		internal(w, "hash password", err)
		return
	}

	created, err := store.Create(r.Context(), email, hash)
	if err != nil {
		if errors.Is(err, ErrEmailTaken) {
			// A 409 here does confirm that an address is registered, which
			// POST /sessions goes to some trouble to avoid. There is no way
			// around it that is honest: an account creation that silently did
			// nothing would leave the app showing a signed-in screen for
			// somebody else's account. The contract chose the 409 knowingly.
			httpx.Error(w, http.StatusConflict, CodeConflict,
				"That email is already registered.")
			return
		}
		internal(w, "create account", err)
		return
	}

	issueSession(w, r, store, signer, ttl, created, http.StatusCreated)
}

// SignIn exchanges an email and password for tokens.
//
// @Summary      Sign in
// @Description  Returns an access token and a refresh token. A wrong email and a wrong password are refused identically, in the same words and in the same time, because telling them apart tells an attacker which half to keep. Ten consecutive failures lock that email address for fifteen minutes, and a correct password inside that window still fails. The lock is keyed on the address rather than on the account, so an address that was never registered locks and answers 429 identically — otherwise the lockout would tell an attacker in ten requests which addresses have accounts.
// @Tags         Accounts
// @Accept       json
// @Produce      json
// @Param        body  body      CredentialsRequest  true  "Email and password"
// @Success      200   {object}  SessionResponse
// @Failure      400   {object}  ErrorResponse  "Malformed JSON"
// @Failure      401   {object}  ErrorResponse  "That email and password do not match"
// @Failure      429   {object}  ErrorResponse  "Too many failed attempts; this email address is locked"
// @Router       /sessions [post]
func SignIn(w http.ResponseWriter, r *http.Request, store *Store, signer *auth.Signer, ttl time.Duration) {
	var payload CredentialsRequest
	if !decode(w, r, &payload) {
		return
	}

	email := NormaliseEmail(payload.Email)

	// Note what is not here: no validation of the email's shape, and no
	// length check on the password. A sign-in that answered "that is not an
	// email address" with a 422 and a wrong password with a 401 would have
	// two answers where the contract promises one, and the 422 would arrive
	// without the work that makes the timing match.
	//
	// The one concession is length, and it is not an answer to the caller.
	// An address longer than sign-up will accept can never be registered, so
	// it cannot be throttled into telling anybody anything; what it could do
	// is take a row in signin_attempts per request, which is why the key is
	// bounded here as well as by a CHECK on the column.
	if len(email) > maxEmailLength {
		burnTime(payload.Password)
		httpx.Error(w, http.StatusUnauthorized, CodeUnauthorized, signInRefusal)
		return
	}

	// The throttle is read before anything touches the accounts table, and it
	// is keyed on the email string rather than on an account row. That is the
	// whole fix: a counter living on the account meant ten wrong guesses
	// answered 429 for a registered address and 401 for an unregistered one,
	// which told an attacker in ten requests what the shared refusal message
	// and the decoy hash exist to withhold. Reading it first also means the
	// locked response is produced without consulting accounts at all, so there
	// is no path on which the two cases can diverge later.
	//
	// Checked before the password, so that a correct password inside the
	// lockout window still fails. Checking afterwards would hand an attacker a
	// free oracle for the ten guesses that triggered the lock.
	limit, err := store.Throttle(r.Context(), email)
	if err != nil {
		internal(w, "read sign-in attempts", err)
		return
	}
	if limit.lockedAt(auth.Now()) {
		rateLimited(w, limit.lockedUntil.Time)
		return
	}

	found, hash, err := store.credentialsByEmail(r.Context(), email)
	if err != nil {
		if errors.Is(err, ErrNoAccount) {
			burnTime(payload.Password)
			// Counted, exactly as a wrong password against a real account is.
			// An unregistered address that was never counted would never lock,
			// and never locking is the difference an attacker measures.
			if err := store.RecordFailure(r.Context(), email); err != nil {
				log.Printf("accounts: recording a failed attempt failed: %v", err)
			}
			httpx.Error(w, http.StatusUnauthorized, CodeUnauthorized, signInRefusal)
			return
		}
		internal(w, "find account", err)
		return
	}

	if err := VerifyPassword(payload.Password, hash); err != nil {
		if errors.Is(err, ErrHashMalformed) {
			// Our row is wrong, not the caller's password. Logged as a fault
			// and still refused in the same words, because a client has
			// nothing useful to do with the distinction.
			log.Printf("accounts: account %s has an unreadable password hash: %v", found.id, err)
		}
		if err := store.RecordFailure(r.Context(), email); err != nil {
			log.Printf("accounts: recording a failed attempt failed: %v", err)
		}
		httpx.Error(w, http.StatusUnauthorized, CodeUnauthorized, signInRefusal)
		return
	}

	// Cleared before the login is stamped, so that if the second write fails
	// the owner is not left holding a counter they did nothing to earn.
	if err := store.ClearAttempts(r.Context(), email); err != nil {
		internal(w, "clear sign-in attempts", err)
		return
	}

	loggedInAt, err := store.RecordSuccess(r.Context(), found.id)
	if err != nil {
		internal(w, "record login", err)
		return
	}
	found.lastLoginAt = sql.NullTime{Time: loggedInAt, Valid: true}

	issueSession(w, r, store, signer, ttl, found, http.StatusOK)
}

// Refresh rotates a refresh token.
//
// @Summary      Refresh a session
// @Description  Returns a new access token and a new refresh token. The presented token is revoked in the same transaction, so a stolen refresh token is good exactly once and the legitimate client's next refresh fails rather than silently sharing a session with whoever took it.
// @Tags         Accounts
// @Accept       json
// @Produce      json
// @Param        body  body      RefreshRequest  true  "The refresh token"
// @Success      200   {object}  SessionResponse
// @Failure      400   {object}  ErrorResponse  "Malformed JSON"
// @Failure      401   {object}  ErrorResponse  "Unknown, expired or already-used token"
// @Router       /sessions/refresh [post]
func Refresh(w http.ResponseWriter, r *http.Request, store *Store, signer *auth.Signer, ttl time.Duration) {
	var payload RefreshRequest
	if !decode(w, r, &payload) {
		return
	}
	if payload.RefreshToken == "" {
		auth.Unauthorized(w, "That refresh token is not valid.")
		return
	}

	replacement, replacementDigest, err := NewRefreshToken()
	if err != nil {
		internal(w, "mint refresh token", err)
		return
	}

	accountID, err := store.RotateRefresh(r.Context(),
		RefreshDigest(payload.RefreshToken), replacementDigest,
		r.UserAgent(), auth.Now().Add(RefreshLifetime))
	if err != nil {
		if errors.Is(err, ErrRefreshUnknown) {
			// Unknown, expired and already-revoked are one answer. A client
			// that learns its token was "already used" learns nothing it can
			// act on beyond signing out, which is what a plain refusal tells
			// it; an attacker holding a stolen token would learn that the
			// real owner has been active.
			auth.Unauthorized(w, "That refresh token is not valid.")
			return
		}
		internal(w, "rotate refresh token", err)
		return
	}

	found, err := store.Find(r.Context(), accountID)
	if err != nil {
		internal(w, "find account", err)
		return
	}

	accessToken, expiry, err := signer.IssueFor(accountID, auth.AudienceAccount, ttl, auth.Now())
	if err != nil {
		internal(w, "issue access token", err)
		return
	}

	httpx.JSON(w, http.StatusOK, SessionResponse{
		AccountID:    accountID,
		DriverID:     driverPointer(found),
		AccessToken:  accessToken,
		RefreshToken: replacement,
		ExpiresAt:    expiry,
	})
}

// SignOut revokes refresh tokens.
//
// @Summary      Sign out
// @Description  Revokes the refresh token in the body, or every refresh token this account has when the body is empty. Signing out everywhere is the useful case after a lost phone, which is why an empty body means all of them rather than nothing.
// @Tags         Accounts
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        body  body      RefreshRequest  false  "A single token to revoke; omit to revoke all"
// @Success      204   "Signed out"
// @Failure      401   {object}  ErrorResponse  "No valid access token"
// @Router       /sessions [delete]
func SignOut(w http.ResponseWriter, r *http.Request, store *Store) {
	accountID, ok := auth.AccountFrom(r.Context())
	if !ok {
		auth.Unauthorized(w, "A bearer token is required.")
		return
	}

	// A body is optional here, so a decode failure on an empty one is not an
	// error. Anything else malformed is treated as "no token named", which
	// revokes everything — the safe direction for a request whose whole
	// purpose is to end sessions.
	var payload RefreshRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, maxBodyBytes)).Decode(&payload); err != nil &&
		!errors.Is(err, io.EOF) {
		payload.RefreshToken = ""
	}

	var err error
	if payload.RefreshToken == "" {
		err = store.RevokeAllRefresh(r.Context(), accountID)
	} else {
		err = store.RevokeRefresh(r.Context(), accountID, RefreshDigest(payload.RefreshToken))
	}
	if err != nil {
		internal(w, "revoke refresh tokens", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// Me returns the signed-in account.
//
// @Summary      The signed-in account
// @Description  The account behind the access token. Carries no driving history and no score: those live on /drivers/{id}, and keeping them apart is what stops any endpoint joining identity to driving.
// @Tags         Accounts
// @Produce      json
// @Security     BearerAuth
// @Success      200  {object}  AccountResponse
// @Failure      401  {object}  ErrorResponse  "No valid access token"
// @Failure      404  {object}  ErrorResponse  "The account behind this token is gone"
// @Router       /accounts/me [get]
func Me(w http.ResponseWriter, r *http.Request, store *Store) {
	accountID, ok := auth.AccountFrom(r.Context())
	if !ok {
		auth.Unauthorized(w, "A bearer token is required.")
		return
	}

	found, err := store.Find(r.Context(), accountID)
	if err != nil {
		if errors.Is(err, ErrNoAccount) {
			// A valid token for a deleted account. Rare, and a 404 rather
			// than a 401 so the app does not loop trying to refresh its way
			// out of it.
			httpx.Error(w, http.StatusNotFound, httpx.CodeNotFound,
				"That account no longer exists.")
			return
		}
		internal(w, "find account", err)
		return
	}

	var lastLogin *time.Time
	if found.lastLoginAt.Valid {
		at := found.lastLoginAt.Time
		lastLogin = &at
	}

	httpx.JSON(w, http.StatusOK, AccountResponse{
		AccountID:   found.id,
		Email:       found.email,
		DriverID:    driverPointer(found),
		CreatedAt:   found.createdAt,
		LastLoginAt: lastLogin,
	})
}

// ChangePassword replaces a password and ends every other session.
//
// @Summary      Change the password
// @Description  Verifies the current password, writes a new argon2id hash and revokes every refresh token the account has, in one transaction. Changing a password is how somebody responds to a suspected compromise, so it has to actually log the other device out — a new password that left the intruder's refresh token live would be worse than useless, because the person would believe they had fixed it.
// @Tags         Accounts
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        body  body  ChangePasswordRequest  true  "Current and new password"
// @Success      204   "Changed; every session is now signed out"
// @Failure      400   {object}  ErrorResponse  "Malformed JSON"
// @Failure      401   {object}  ErrorResponse  "current_password is wrong"
// @Failure      422   {object}  ErrorResponse  "new_password is shorter than 12 characters"
// @Router       /accounts/me/password [put]
func ChangePassword(w http.ResponseWriter, r *http.Request, store *Store) {
	accountID, ok := auth.AccountFrom(r.Context())
	if !ok {
		auth.Unauthorized(w, "A bearer token is required.")
		return
	}

	var payload ChangePasswordRequest
	if !decode(w, r, &payload) {
		return
	}
	if err := validatePassword(payload.NewPassword); err != nil {
		httpx.Error(w, http.StatusUnprocessableEntity, httpx.CodeValidationFailed, err.Error())
		return
	}

	_, hash, err := store.credentialsByID(r.Context(), accountID)
	if err != nil {
		if errors.Is(err, ErrNoAccount) {
			httpx.Error(w, http.StatusNotFound, httpx.CodeNotFound,
				"That account no longer exists.")
			return
		}
		internal(w, "find account", err)
		return
	}

	if err := VerifyPassword(payload.CurrentPassword, hash); err != nil {
		// No failure counted here. The caller already holds a valid access
		// token, so this is not an avenue for guessing somebody else's
		// password, and counting it would let a stale app with a cached
		// password lock its own user out.
		auth.Unauthorized(w, "That password is not correct.")
		return
	}

	replacement, err := HashPassword(payload.NewPassword, store.params)
	if err != nil {
		internal(w, "hash password", err)
		return
	}
	if err := store.ChangePassword(r.Context(), accountID, replacement); err != nil {
		internal(w, "change password", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// LinkDriver attaches a driving profile to the signed-in account.
//
// @Summary      Link a driving profile
// @Description  Points the account at a driver profile, so a reinstall can find its history again. The link is one-directional and nullable: the driver row holds no account id, and deleting a driving history clears the link rather than deleting the account.
// @Tags         Accounts
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Param        body  body  LinkDriverRequest  true  "The driver profile"
// @Success      204   "Linked"
// @Failure      400   {object}  ErrorResponse  "Malformed JSON"
// @Failure      401   {object}  ErrorResponse  "No valid access token"
// @Failure      404   {object}  ErrorResponse  "No such driver profile"
// @Failure      409   {object}  ErrorResponse  "That profile is already linked to another account"
// @Failure      422   {object}  ErrorResponse  "driver_id is required"
// @Router       /accounts/me/driver [put]
func LinkDriver(w http.ResponseWriter, r *http.Request, store *Store) {
	accountID, ok := auth.AccountFrom(r.Context())
	if !ok {
		auth.Unauthorized(w, "A bearer token is required.")
		return
	}

	var payload LinkDriverRequest
	if !decode(w, r, &payload) {
		return
	}
	if payload.DriverID == "" {
		httpx.Error(w, http.StatusUnprocessableEntity, httpx.CodeValidationFailed,
			"driver_id is required")
		return
	}

	// Worth a reviewer's attention: this does not ask the caller to prove they
	// own the driver profile they are naming, because there is nothing to
	// prove it with — a profile created before accounts existed has no secret
	// but its id, and the id is what is being presented. The unique index is
	// what limits the damage: a profile can be claimed once, and whoever gets
	// there first keeps it. The contract specifies exactly this.
	err := store.LinkDriver(r.Context(), accountID, payload.DriverID)
	switch {
	case err == nil:
		w.WriteHeader(http.StatusNoContent)
	case errors.Is(err, ErrDriverTaken):
		httpx.Error(w, http.StatusConflict, CodeConflict,
			"That driving profile is already linked to another account.")
	case errors.Is(err, ErrNoDriver):
		httpx.Error(w, http.StatusNotFound, httpx.CodeNotFound, "No such driving profile.")
	case errors.Is(err, ErrNoAccount):
		httpx.Error(w, http.StatusNotFound, httpx.CodeNotFound, "That account no longer exists.")
	default:
		internal(w, "link driver", err)
	}
}

// issueSession mints both tokens and writes the one response that carries a
// raw refresh token.
func issueSession(
	w http.ResponseWriter, r *http.Request, store *Store, signer *auth.Signer,
	ttl time.Duration, a account, status int,
) {
	accessToken, expiry, err := signer.IssueFor(a.id, auth.AudienceAccount, ttl, auth.Now())
	if err != nil {
		internal(w, "issue access token", err)
		return
	}

	refreshToken, digest, err := NewRefreshToken()
	if err != nil {
		internal(w, "mint refresh token", err)
		return
	}
	if err := store.IssueRefresh(r.Context(), a.id, digest,
		r.UserAgent(), auth.Now().Add(RefreshLifetime)); err != nil {
		internal(w, "store refresh token", err)
		return
	}

	httpx.JSON(w, status, SessionResponse{
		AccountID:    a.id,
		DriverID:     driverPointer(a),
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
		ExpiresAt:    expiry,
	})
}

// decode reads a JSON body, bounded, and writes the refusal itself on failure.
func decode(w http.ResponseWriter, r *http.Request, into any) bool {
	if err := json.NewDecoder(io.LimitReader(r.Body, maxBodyBytes)).Decode(into); err != nil {
		httpx.Error(w, http.StatusBadRequest, httpx.CodeBadRequest, "Invalid request payload")
		return false
	}
	return true
}

// rateLimited refuses a locked address, and says when it unlocks.
//
// Retry-After is in seconds, per RFC 9110, so a client can wait rather than
// poll. The lockout is stated plainly: an attacker already knows they have
// been failing, and a person who has mistyped their own password ten times
// deserves to be told why the eleventh is not being read.
//
// The message says "address" and not "account", which is not delicacy. This
// response is produced for an address with no account behind it as well, and
// an answer saying "this account is locked" would confirm that an account
// exists — the one thing the whole sign-in path is arranged not to say.
func rateLimited(w http.ResponseWriter, until time.Time) {
	seconds := int(time.Until(until).Seconds())
	if seconds < 1 {
		seconds = 1
	}
	w.Header().Set("Retry-After", strconv.Itoa(seconds))
	httpx.Error(w, http.StatusTooManyRequests, CodeRateLimited,
		"Too many failed sign-ins for that address. Try again in a few minutes.")
}

// internal logs the cause and tells the client nothing about it.
func internal(w http.ResponseWriter, what string, err error) {
	log.Printf("accounts: %s: %v", what, err)
	httpx.Error(w, http.StatusInternalServerError, httpx.CodeInternal,
		"Something went wrong on our end.")
}
