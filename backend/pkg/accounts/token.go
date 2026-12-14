package accounts

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"net/mail"
	"strings"
	"unicode/utf8"
)

// MinPasswordLength is twelve, from the contract.
//
// Length is the only password rule here. There is no character-class
// requirement, because composition rules push people towards the handful of
// substitutions a cracking dictionary already knows and away from the long
// ordinary phrases that are actually hard to guess. NIST SP 800-63B has said
// so since 2017.
const MinPasswordLength = 12

// MaxPasswordLength stops a caller spending the server's memory.
//
// Argon2's cost does not grow with input length, so this is not about the
// hash; it is about not reading an unbounded string into memory on an
// unauthenticated endpoint. Generous enough that no real passphrase or
// password-manager output comes close.
const MaxPasswordLength = 1024

// maxEmailLength is the RFC 5321 ceiling, so an over-long address fails in the
// handler rather than at the database.
//
// Shared with the sign-in path, which does not otherwise validate the address
// it is given: an address longer than this can never have been registered, so
// refusing to use it as a throttle key gives nothing away, and it keeps
// signin_attempts from taking a sixteen-kilobyte row per request.
const maxEmailLength = 254

// NewRefreshToken returns a fresh opaque token and the digest to store.
//
// 32 bytes from crypto/rand, base64url so it survives a JSON body and an HTTP
// header unmangled. The service keeps only the digest: a dump of
// refresh_tokens is then a list of hashes of secrets it no longer holds, and
// lets nobody sign in. The token is returned to its owner exactly once, by the
// handler that minted it.
func NewRefreshToken() (token, digest string, err error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", "", fmt.Errorf("generate refresh token: %w", err)
	}
	token = base64.RawURLEncoding.EncodeToString(raw)
	return token, RefreshDigest(token), nil
}

// RefreshDigest is how a presented token is looked up.
//
// Plain SHA-256, not argon2id, and deliberately: the input is 256 bits of
// machine-generated entropy, so there is no dictionary to grind and a slow
// hash would buy nothing while making every token refresh cost as much as a
// sign-in. Slow hashing is for secrets a human chose.
func RefreshDigest(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// NormaliseEmail trims and lowercases.
//
// Both halves matter and for different reasons. Trimming absorbs the space an
// iOS keyboard adds after an autocompleted address. Lowercasing means the
// value stored matches what the apps will show. The CITEXT column makes the
// comparison case-insensitive regardless, so this is belt and braces rather
// than the only line of defence — which is the right arrangement, because a
// row inserted by hand should land in the same bucket as one inserted by a
// handler.
func NormaliseEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

// validateEmail accepts what net/mail can parse and insists on a dot in the
// domain.
//
// net/mail alone accepts "someone@localhost", which is a valid address and not
// one a phone will ever receive mail at. There is no attempt here to decide
// whether an address is deliverable: only a verification email can establish
// that, and this service has no mail sender — which is the gap the contract
// names rather than one this validation closes.
func validateEmail(email string) error {
	if email == "" {
		return fmt.Errorf("email is required")
	}
	if len(email) > maxEmailLength {
		return fmt.Errorf("that email address is too long")
	}
	address, err := mail.ParseAddress(email)
	if err != nil || address.Address != email {
		// address.Address != email rejects "Someone <a@b.com>", which parses
		// but is a display name plus an address rather than an address.
		return fmt.Errorf("that does not look like an email address")
	}
	at := strings.LastIndex(email, "@")
	if at <= 0 || !strings.Contains(email[at+1:], ".") {
		return fmt.Errorf("that does not look like an email address")
	}
	return nil
}

// validatePassword checks length only, counted in characters.
//
// utf8.RuneCountInString rather than len: a twelve-character passphrase in a
// non-Latin script is twelve characters, and counting its bytes instead would
// quietly hold some alphabets to a shorter rule than others.
func validatePassword(password string) error {
	if utf8.RuneCountInString(password) < MinPasswordLength {
		return fmt.Errorf("password must be at least %d characters", MinPasswordLength)
	}
	if len(password) > MaxPasswordLength {
		return fmt.Errorf("password must be at most %d bytes", MaxPasswordLength)
	}
	return nil
}
