package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Errors a caller can act on.
var (
	ErrNoToken        = errors.New("no bearer token")
	ErrTokenMalformed = errors.New("token is malformed")
	ErrTokenSignature = errors.New("token signature does not verify")
	ErrTokenExpired   = errors.New("token has expired")
	ErrTokenAudience  = errors.New("token was issued for something else")
	ErrNoSigningKey   = errors.New("no signing key configured")
)

// The two things a token can be about.
//
// There are now two ways to authenticate — a device key and an email account —
// and they name different subjects: a driver id and an account id. Both are
// UUIDs, so without an audience a token minted for one would be silently
// accepted as the other, and an account id would arrive at a handler asking
// "is the caller this driver?". The audience is what makes that a rejection
// rather than a confusion.
const (
	AudienceDevice  = "device"
	AudienceAccount = "account"
)

// TokenLifetime is how long a token is good for.
//
// A day: long enough that a phone is not re-signing a challenge at every
// traffic light, short enough that a stolen token is not a permanent one.
// Revocation is deleting the public key, which stops the *next* token rather
// than this one, so the window is the thing keeping that honest.
const TokenLifetime = 24 * time.Hour

// Signer issues and verifies tokens.
//
// HS256 over a single shared secret, because there is exactly one service.
// The moment a second service needs to verify these, this becomes asymmetric
// (EdDSA) so the verifier never holds the ability to mint — the shape here is
// deliberately small enough that the change is contained.
type Signer struct {
	key []byte
}

// NewSignerWithSecret builds a signer from a resolved secret.
//
// The secret is passed in rather than read here: pkg/config is the only
// place that knows where a setting comes from, and a package that reaches
// for its own environment variable cannot be configured by anything else.
//
// Returns an error rather than inventing a key: a service that silently
// generated one at boot would mint tokens that stop verifying on restart,
// and would look like it was working.
func NewSignerWithSecret(secret string) (*Signer, error) {
	secret = strings.TrimSpace(secret)
	if secret == "" {
		return nil, ErrNoSigningKey
	}
	if len(secret) < 32 {
		return nil, fmt.Errorf("%w: secret must be at least 32 bytes", ErrNoSigningKey)
	}
	return &Signer{key: []byte(secret)}, nil
}

// NewSignerWithKey is for tests.
func NewSignerWithKey(key []byte) *Signer { return &Signer{key: key} }

// NewEphemeralSigner mints a random key that lives only as long as this
// process.
//
// For development with auth off, where the enrolment flow should still be
// exercisable without anybody having to invent a secret. Tokens stop
// verifying on restart, which is the right outcome for a key nobody chose —
// and the caller is expected to say so in a log, loudly.
func NewEphemeralSigner() (*Signer, error) {
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return nil, fmt.Errorf("generate ephemeral signing key: %w", err)
	}
	return &Signer{key: key}, nil
}

// claims is the entire token payload.
//
// One subject, an audience and two timestamps. Nothing else is in here because
// nothing else is known: no name, no email, no role. A token that carried a
// profile would be a profile travelling through every proxy and log on the
// way — and that is now true of an email as well, which is exactly why the
// account token names an account id and not the address behind it.
type claims struct {
	Sub string `json:"sub"`
	Aud string `json:"aud,omitempty"`
	Iat int64  `json:"iat"`
	Exp int64  `json:"exp"`
}

// Issue mints a device token for a driver.
func (s *Signer) Issue(driverID string, now time.Time) (string, time.Time, error) {
	return s.IssueFor(driverID, AudienceDevice, TokenLifetime, now)
}

// IssueFor mints a token for a named audience with an explicit lifetime.
//
// The lifetime is a parameter rather than the constant above because the two
// audiences want different answers: a device re-signs a challenge in its
// secure element, which is cheap and silent, whereas an account refresh is a
// round trip against a rotating token. Accounts therefore take the shorter
// `auth.token_ttl` and lean on refresh; devices keep the day they had.
func (s *Signer) IssueFor(
	subject, audience string, lifetime time.Duration, now time.Time,
) (string, time.Time, error) {
	expiry := now.Add(lifetime)

	header := encodeSegment([]byte(`{"alg":"HS256","typ":"JWT"}`))
	payload, err := json.Marshal(claims{
		Sub: subject,
		Aud: audience,
		Iat: now.Unix(),
		Exp: expiry.Unix(),
	})
	if err != nil {
		return "", time.Time{}, fmt.Errorf("encode claims: %w", err)
	}

	signing := header + "." + encodeSegment(payload)
	return signing + "." + encodeSegment(s.sign(signing)), expiry, nil
}

// Verify checks a device token and returns the driver it is about.
func (s *Signer) Verify(token string, now time.Time) (string, error) {
	return s.VerifyFor(token, AudienceDevice, now)
}

// VerifyFor checks a token and returns its subject, refusing one minted for a
// different audience.
//
// A token with no `aud` at all counts as a device token: every token issued
// before accounts existed is in that shape, and rejecting them would have
// logged out every enrolled phone at deploy time for no security gain.
func (s *Signer) VerifyFor(token, audience string, now time.Time) (string, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return "", ErrTokenMalformed
	}

	signing := parts[0] + "." + parts[1]
	signature, err := decodeSegment(parts[2])
	if err != nil {
		return "", ErrTokenMalformed
	}

	// Constant time: a timing-variable comparison here leaks the signature
	// one byte at a time to anyone willing to measure.
	if subtle.ConstantTimeCompare(signature, s.sign(signing)) != 1 {
		return "", ErrTokenSignature
	}

	raw, err := decodeSegment(parts[1])
	if err != nil {
		return "", ErrTokenMalformed
	}
	var c claims
	if err := json.Unmarshal(raw, &c); err != nil {
		return "", ErrTokenMalformed
	}

	if c.Sub == "" {
		return "", ErrTokenMalformed
	}
	presented := c.Aud
	if presented == "" {
		presented = AudienceDevice
	}
	if presented != audience {
		return "", ErrTokenAudience
	}
	if now.Unix() >= c.Exp {
		return "", ErrTokenExpired
	}
	return c.Sub, nil
}

func (s *Signer) sign(signing string) []byte {
	mac := hmac.New(sha256.New, s.key)
	mac.Write([]byte(signing))
	return mac.Sum(nil)
}

func encodeSegment(b []byte) string {
	return base64.RawURLEncoding.EncodeToString(b)
}

func decodeSegment(s string) ([]byte, error) {
	return base64.RawURLEncoding.DecodeString(s)
}

// NewNonce returns a fresh challenge value.
func NewNonce() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("generate nonce: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

// BearerToken pulls the token out of an Authorization header.
func BearerToken(header string) (string, error) {
	const prefix = "Bearer "
	if !strings.HasPrefix(header, prefix) {
		return "", ErrNoToken
	}
	token := strings.TrimSpace(strings.TrimPrefix(header, prefix))
	if token == "" {
		return "", ErrNoToken
	}
	return token, nil
}
