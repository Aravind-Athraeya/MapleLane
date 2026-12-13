package auth

import (
	"context"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"

	"github.com/lib/pq"
)

// isInvalidTextRepresentation reports a Postgres 22P02, which is what a
// malformed UUID looks like coming back from the driver.
func isInvalidTextRepresentation(err error) bool {
	var pqErr *pq.Error
	return errors.As(err, &pqErr) && pqErr.Code == "22P02"
}

// Store holds device public keys and one-shot challenges.
type Store struct {
	db *sql.DB
}

func NewStore(db *sql.DB) *Store { return &Store{db: db} }

var (
	ErrNoPublicKey      = errors.New("no device key registered for this driver")
	ErrChallengeUnknown = errors.New("challenge not found, already used, or expired")
	ErrBadPublicKey     = errors.New("public key is not a base64 Ed25519 key")
)

// RegisterKey attaches a device's public key to a driver.
//
// Replaces any existing key, which is how a reinstall recovers: the old key is
// gone with the old install, and the driver proves possession of the new one
// the same way. The trade is that anyone who can call this unauthenticated can
// take over a profile — which is exactly why ModeRequired must gate it before
// this service is reachable from anywhere but localhost.
func (s *Store) RegisterKey(ctx context.Context, driverID, publicKey string) error {
	raw, err := base64.StdEncoding.DecodeString(publicKey)
	if err != nil || len(raw) != 32 {
		return fmt.Errorf("%w: expected 32 bytes of base64", ErrBadPublicKey)
	}

	result, err := s.db.ExecContext(ctx,
		`UPDATE drivers SET public_key = $2 WHERE id = $1`, driverID, publicKey)
	if err != nil {
		if isInvalidTextRepresentation(err) {
			return fmt.Errorf("%w: %s", ErrNoPublicKey, driverID)
		}
		return fmt.Errorf("register device key: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("register device key: %w", err)
	}
	if affected == 0 {
		return fmt.Errorf("%w: %s", ErrNoPublicKey, driverID)
	}
	return nil
}

// PublicKey returns a driver's registered key.
func (s *Store) PublicKey(ctx context.Context, driverID string) ([]byte, error) {
	var stored sql.NullString
	err := s.db.QueryRowContext(ctx,
		`SELECT public_key FROM drivers WHERE id = $1`, driverID).Scan(&stored)
	if errors.Is(err, sql.ErrNoRows) || !stored.Valid || stored.String == "" {
		return nil, fmt.Errorf("%w: %s", ErrNoPublicKey, driverID)
	}
	if err != nil {
		// A driver id that is not a UUID fails here as a Postgres syntax
		// error. That is the caller sending nonsense, not the service
		// breaking, so it reports as "no key" rather than a 500.
		if isInvalidTextRepresentation(err) {
			return nil, fmt.Errorf("%w: %s", ErrNoPublicKey, driverID)
		}
		return nil, fmt.Errorf("read device key: %w", err)
	}

	raw, err := base64.StdEncoding.DecodeString(stored.String)
	if err != nil || len(raw) != 32 {
		return nil, fmt.Errorf("%w: stored key for %s", ErrBadPublicKey, driverID)
	}
	return raw, nil
}

// IssueChallenge stores a fresh nonce for a driver.
func (s *Store) IssueChallenge(ctx context.Context, driverID, nonce string) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO auth_challenges (nonce, driver_id) VALUES ($1, $2)`,
		nonce, driverID)
	if err != nil {
		return fmt.Errorf("issue challenge: %w", err)
	}
	return nil
}

// ConsumeChallenge deletes a nonce and reports who it belonged to.
//
// Delete-and-return in one statement: a challenge that could be read without
// being spent would let a captured signature be replayed for the rest of its
// validity window, which is the thing a nonce exists to prevent.
func (s *Store) ConsumeChallenge(ctx context.Context, nonce string) (string, error) {
	var driverID string
	err := s.db.QueryRowContext(ctx,
		`DELETE FROM auth_challenges
		  WHERE nonce = $1 AND expires_at > now()
		  RETURNING driver_id`, nonce).Scan(&driverID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrChallengeUnknown
	}
	if err != nil {
		return "", fmt.Errorf("consume challenge: %w", err)
	}
	return driverID, nil
}

// SweepChallenges removes expired nonces.
func (s *Store) SweepChallenges(ctx context.Context) (int64, error) {
	result, err := s.db.ExecContext(ctx,
		`DELETE FROM auth_challenges WHERE expires_at <= now()`)
	if err != nil {
		return 0, fmt.Errorf("sweep challenges: %w", err)
	}
	return result.RowsAffected()
}
