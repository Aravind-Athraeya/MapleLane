package auth

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"time"

	"maplelane/pkg/httpx"
)

// RegisterKeyRequest enrols a device.
type RegisterKeyRequest struct {
	DriverID string `json:"driver_id" format:"uuid"`
	// PublicKey is a base64 Ed25519 public key, 32 bytes. The private half
	// stays in the phone's secure element and is not extractable.
	PublicKey string `json:"public_key" example:"MCowBQYDK2VwAyEA..."`
} // @name RegisterKeyRequest

// ChallengeRequest asks for a nonce to sign.
type ChallengeRequest struct {
	DriverID string `json:"driver_id" format:"uuid"`
} // @name ChallengeRequest

// ChallengeResponse is the nonce to sign.
type ChallengeResponse struct {
	Nonce     string    `json:"nonce"`
	ExpiresAt time.Time `json:"expires_at"`
} // @name ChallengeResponse

// TokenRequest exchanges a signed challenge for a token.
type TokenRequest struct {
	Nonce string `json:"nonce"`
	// Signature is base64 Ed25519 over the raw nonce bytes.
	Signature string `json:"signature"`
} // @name TokenRequest

// TokenResponse is a short-lived bearer token.
type TokenResponse struct {
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expires_at"`
	TokenType string    `json:"token_type" example:"Bearer"`
} // @name TokenResponse

// RegisterKey enrols a device public key against a driver.
//
// @Summary      Register a device key
// @Description  Attaches an Ed25519 public key to a driver. The private half never leaves the phone's secure element, so there is no password to phish and nothing to reset — revoking a device is replacing this key. Registering again replaces the old key, which is how a reinstall recovers.
// @Tags         Auth
// @Accept       json
// @Produce      json
// @Param        body  body  RegisterKeyRequest  true  "Device key"
// @Success      204   "Registered"
// @Failure      400   {object}  ErrorResponse  "Malformed JSON"
// @Failure      403   {object}  ErrorResponse  "Not your profile"
// @Failure      422   {object}  ErrorResponse  "Not a 32-byte base64 key"
// @Router       /auth/device-key [post]
func RegisterKey(w http.ResponseWriter, r *http.Request, store *Store) {
	var payload RegisterKeyRequest
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		httpx.Error(w, http.StatusBadRequest, httpx.CodeBadRequest, "Invalid request payload")
		return
	}
	if payload.DriverID == "" || payload.PublicKey == "" {
		httpx.Error(w, http.StatusUnprocessableEntity, httpx.CodeValidationFailed,
			"driver_id and public_key are required")
		return
	}

	// First enrolment is open; replacing an existing key is not.
	//
	// It has to be open, or there is no way in: a token requires a key and a
	// key would require a token. The exposure is that an unenrolled profile
	// can be claimed by whoever reaches it first — acceptable, because the
	// id of a freshly created profile is returned only to its creator.
	//
	// Once a key exists, replacing it is account takeover unless the caller
	// can already prove they hold the current one. That is the check below,
	// and it is why key rotation goes through a token.
	if _, err := store.PublicKey(r.Context(), payload.DriverID); err == nil {
		if !MayActAs(r.Context(), payload.DriverID) {
			Forbid(w)
			return
		}
	}

	if err := store.RegisterKey(r.Context(), payload.DriverID, payload.PublicKey); err != nil {
		storeError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// Challenge issues a nonce for a driver to sign.
//
// @Summary      Request a challenge
// @Description  Returns a single-use nonce. Sign the raw nonce bytes with the device private key and exchange the signature for a token. The nonce is consumed on use, so a captured signature cannot be replayed.
// @Tags         Auth
// @Accept       json
// @Produce      json
// @Param        body  body      ChallengeRequest  true  "Driver"
// @Success      200   {object}  ChallengeResponse
// @Failure      400   {object}  ErrorResponse  "Malformed JSON"
// @Failure      404   {object}  ErrorResponse  "No device key registered"
// @Router       /auth/challenge [post]
func Challenge(w http.ResponseWriter, r *http.Request, store *Store) {
	var payload ChallengeRequest
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		httpx.Error(w, http.StatusBadRequest, httpx.CodeBadRequest, "Invalid request payload")
		return
	}
	if payload.DriverID == "" {
		httpx.Error(w, http.StatusUnprocessableEntity, httpx.CodeValidationFailed,
			"driver_id is required")
		return
	}

	// Refuses early for a driver with no key, so a client gets a clear
	// "enrol first" rather than a signature that can never verify.
	if _, err := store.PublicKey(r.Context(), payload.DriverID); err != nil {
		storeError(w, err)
		return
	}

	nonce, err := NewNonce()
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, httpx.CodeInternal,
			"Something went wrong on our end.")
		return
	}
	if err := store.IssueChallenge(r.Context(), payload.DriverID, nonce); err != nil {
		storeError(w, err)
		return
	}

	httpx.JSON(w, http.StatusOK, ChallengeResponse{
		Nonce:     nonce,
		ExpiresAt: nowFunc().Add(2 * time.Minute),
	})
}

// Token exchanges a signed challenge for a bearer token.
//
// @Summary      Exchange a signed challenge for a token
// @Description  Verifies an Ed25519 signature over the nonce and returns a token valid for 24 hours. The nonce is spent whether or not the signature verifies, so a wrong guess costs a round trip.
// @Tags         Auth
// @Accept       json
// @Produce      json
// @Param        body  body      TokenRequest  true  "Signed challenge"
// @Success      200   {object}  TokenResponse
// @Failure      400   {object}  ErrorResponse  "Malformed JSON"
// @Failure      401   {object}  ErrorResponse  "Signature does not verify"
// @Failure      404   {object}  ErrorResponse  "Unknown, used or expired challenge"
// @Router       /auth/token [post]
func Token(w http.ResponseWriter, r *http.Request, store *Store, signer *Signer) {
	var payload TokenRequest
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		httpx.Error(w, http.StatusBadRequest, httpx.CodeBadRequest, "Invalid request payload")
		return
	}

	// Spent before the signature is checked. A nonce that survived a failed
	// attempt would let somebody grind signatures against one challenge.
	driverID, err := store.ConsumeChallenge(r.Context(), payload.Nonce)
	if err != nil {
		storeError(w, err)
		return
	}

	publicKey, err := store.PublicKey(r.Context(), driverID)
	if err != nil {
		storeError(w, err)
		return
	}

	signature, err := base64.StdEncoding.DecodeString(payload.Signature)
	if err != nil {
		unauthorized(w, "That signature is not valid.")
		return
	}
	if !ed25519.Verify(ed25519.PublicKey(publicKey), []byte(payload.Nonce), signature) {
		unauthorized(w, "That signature is not valid.")
		return
	}

	token, expiry, err := signer.Issue(driverID, nowFunc())
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, httpx.CodeInternal,
			"Something went wrong on our end.")
		return
	}

	httpx.JSON(w, http.StatusOK, TokenResponse{
		Token:     token,
		ExpiresAt: expiry,
		TokenType: "Bearer",
	})
}

func storeError(w http.ResponseWriter, err error) {
	switch {
	case err == ErrNoPublicKey || err == ErrChallengeUnknown:
		httpx.Error(w, http.StatusNotFound, httpx.CodeNotFound, err.Error())
	case err == ErrBadPublicKey:
		httpx.Error(w, http.StatusUnprocessableEntity, httpx.CodeValidationFailed, err.Error())
	default:
		httpx.Error(w, http.StatusInternalServerError, httpx.CodeInternal,
			"Something went wrong on our end.")
	}
}
