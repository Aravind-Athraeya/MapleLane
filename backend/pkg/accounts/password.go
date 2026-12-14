package accounts

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"sync"

	"golang.org/x/crypto/argon2"
)

// Errors this file reports.
var (
	// ErrPasswordMismatch is the only thing a caller learns from a failed
	// verification. Never surfaced to a client as itself — see signIn, which
	// answers a wrong password and an unknown email identically.
	ErrPasswordMismatch = errors.New("password does not match")
	// ErrHashMalformed means a stored hash is not a PHC string this code can
	// read. Our bug or a hand-edited row, never the caller's doing.
	ErrHashMalformed = errors.New("stored password hash is malformed")
)

// Params are the argon2id cost parameters.
//
// Stored in the hash rather than assumed at verification time, which is the
// whole reason for using the PHC string format: raising these tomorrow leaves
// every existing hash verifiable under the parameters it was made with, and a
// re-hash can happen quietly on the owner's next sign-in.
type Params struct {
	// Memory in KiB, Time in passes, Threads in lanes.
	Memory  uint32
	Time    uint32
	Threads uint8
	// SaltLength and KeyLength in bytes.
	SaltLength uint32
	KeyLength  uint32
}

// DefaultParams is what new hashes are made with as of 2026.
//
// 64 MiB, three passes, one lane. The reasoning, since a number pulled from
// nowhere is worse than no number:
//
//   - 64 MiB is the memory cost that matters. Argon2's defence against a GPU
//     or an ASIC is memory per guess, not arithmetic; RFC 9106's second
//     recommended configuration is exactly m=64 MiB, t=3. At that size a
//     commodity GPU can hold a few hundred concurrent guesses rather than
//     the tens of thousands a bcrypt-sized working set allows.
//   - Three passes, because t and m trade against each other and memory is
//     the half an attacker finds hard to buy. Two passes at 64 MiB would also
//     be defensible; three costs us about fifty milliseconds and costs an
//     attacker the same proportion.
//   - One lane rather than RFC 9106's four. Parallelism helps a defender with
//     spare cores and helps an attacker with many more of them, and Go's
//     implementation spends a goroutine per lane. One lane makes the cost of a
//     sign-in predictable under concurrency, which matters here because the
//     timing-equalisation below depends on two hashes costing the same.
//
// Together this lands near a tenth of a second per verification on the kind of
// machine this service runs on. That is the budget: slow enough that offline
// guessing against a stolen table is expensive, fast enough that a sign-in does
// not feel broken, and bounded by the ten-attempt lockout online.
var DefaultParams = Params{
	Memory:     64 * 1024,
	Time:       3,
	Threads:    1,
	SaltLength: 16,
	KeyLength:  32,
}

// HashPassword returns a PHC-formatted argon2id hash.
//
// The salt is fresh per call, so the same password hashed twice gives two
// different strings and a stolen table cannot be attacked by sorting it.
func HashPassword(password string, params Params) (string, error) {
	salt := make([]byte, params.SaltLength)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("generate salt: %w", err)
	}
	return encodeHash(password, salt, params), nil
}

func encodeHash(password string, salt []byte, params Params) string {
	key := argon2.IDKey(
		[]byte(password), salt,
		params.Time, params.Memory, params.Threads, params.KeyLength,
	)

	// The reference implementation's format, byte for byte, so that a hash
	// written here can be read by anything else that speaks PHC and this
	// service is not the only thing that can ever verify its own rows.
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, params.Memory, params.Time, params.Threads,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(key),
	)
}

// VerifyPassword checks a password against a stored PHC string.
//
// Returns ErrPasswordMismatch for a wrong password and ErrHashMalformed for a
// hash this code cannot read. The caller must not report those differently to
// a client; the distinction exists so that a malformed row shows up in a log
// as our problem rather than as a user's.
func VerifyPassword(password, encoded string) error {
	params, salt, key, err := decodeHash(encoded)
	if err != nil {
		return err
	}

	candidate := argon2.IDKey(
		[]byte(password), salt,
		params.Time, params.Memory, params.Threads, params.KeyLength,
	)

	// Constant time. A byte-at-a-time comparison leaks how much of a guess
	// was right, which is enough to reconstruct the digest one byte per
	// request for anybody patient enough to measure.
	if subtle.ConstantTimeCompare(candidate, key) != 1 {
		return ErrPasswordMismatch
	}
	return nil
}

// decodeHash reads a PHC string back into its parts.
func decodeHash(encoded string) (Params, []byte, []byte, error) {
	parts := strings.Split(encoded, "$")
	// "", "argon2id", "v=19", "m=...,t=...,p=...", salt, hash
	if len(parts) != 6 || parts[0] != "" {
		return Params{}, nil, nil, ErrHashMalformed
	}
	// argon2i and argon2d are refused rather than accommodated: argon2id is
	// the only variant this service has ever written, so one appearing here
	// is a row from somewhere else.
	if parts[1] != "argon2id" {
		return Params{}, nil, nil, fmt.Errorf("%w: not argon2id", ErrHashMalformed)
	}

	var version int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil {
		return Params{}, nil, nil, ErrHashMalformed
	}
	if version != argon2.Version {
		return Params{}, nil, nil, fmt.Errorf(
			"%w: argon2 version %d, this build speaks %d",
			ErrHashMalformed, version, argon2.Version)
	}

	var params Params
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d",
		&params.Memory, &params.Time, &params.Threads); err != nil {
		return Params{}, nil, nil, ErrHashMalformed
	}
	// A hash claiming a gigabyte of memory would otherwise be an invitation to
	// exhaust the process on demand. The ceiling is well above DefaultParams
	// so that raising the cost later needs no change here.
	if params.Memory == 0 || params.Memory > 1024*1024 ||
		params.Time == 0 || params.Threads == 0 {
		return Params{}, nil, nil, fmt.Errorf("%w: implausible parameters", ErrHashMalformed)
	}

	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil || len(salt) == 0 {
		return Params{}, nil, nil, ErrHashMalformed
	}
	key, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil || len(key) == 0 {
		return Params{}, nil, nil, ErrHashMalformed
	}

	params.SaltLength = uint32(len(salt))
	params.KeyLength = uint32(len(key))
	return params, salt, key, nil
}

// decoyHash is verified when no account matches the email offered.
//
// Without it, sign-in returns in a microsecond for an unregistered address and
// in a tenth of a second for a registered one, and the response time is a
// perfectly good answer to "does this person have an account here" — which is
// the thing the single shared error message exists to refuse. Verifying a real
// hash against the offered password spends the same time on the same work.
//
// Computed once, from random bytes nobody holds, so there is no password for
// which this returns success. sync.OnceValue rather than init() because paying
// a tenth of a second at process start for something a deployment with no
// sign-ins never needs is a poor trade; warmDecoy exists to move that cost off
// the first failed sign-in.
var decoyHash = sync.OnceValue(func() string {
	secret := make([]byte, 32)
	if _, err := rand.Read(secret); err != nil {
		// Unreachable short of a broken kernel CSPRNG, and a decoy that is not
		// random is still a decoy of the right cost.
		secret = []byte("maple lane decoy, no account holds this")
	}
	salt := make([]byte, DefaultParams.SaltLength)
	if _, err := rand.Read(salt); err != nil {
		salt = []byte("maple lane decoy")
	}
	return encodeHash(string(secret), salt, DefaultParams)
})

// burnTime does the work a real verification would have done, and discards the
// answer. Called on the no-such-account path.
func burnTime(password string) {
	_ = VerifyPassword(password, decoyHash())
}

// warmDecoy builds the decoy hash ahead of the first sign-in.
//
// Called when routes are mounted. Otherwise the first unregistered email a
// deployment ever sees pays for both the decoy and its verification, and is
// measurably slower than the registered case — the one request where the
// equalisation would have failed.
func warmDecoy() { _ = decoyHash() }
