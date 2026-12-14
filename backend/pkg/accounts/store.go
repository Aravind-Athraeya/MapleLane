package accounts

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/lib/pq"
)

// Store is the accounts, refresh_tokens and signin_attempts tables.
//
// Hand-written SQL for the same reason pkg/drivers gives: two tables and a
// dozen short statements are not worth several thousand generated lines. The
// difference here is that two of those statements have to be transactional —
// rotating a refresh token and changing a password both have a state in the
// middle that must never be observable — so this store opens transactions
// where the others do not.
type Store struct {
	db *sql.DB
	// params are the hashing costs new hashes are made with. A field rather
	// than a constant so a test can lower them and so raising them is a change
	// at the wiring rather than inside the hash code.
	params Params
}

func NewStore(db *sql.DB) *Store { return &Store{db: db, params: DefaultParams} }

// Errors a handler maps onto a status code.
var (
	ErrNoAccount      = errors.New("no account with that email")
	ErrEmailTaken     = errors.New("that email is already registered")
	ErrDriverTaken    = errors.New("that driver profile is already linked to an account")
	ErrNoDriver       = errors.New("no such driver profile")
	ErrRefreshUnknown = errors.New("refresh token is unknown, expired or already used")
	ErrLockedOut      = errors.New("too many failed attempts")
)

// LockoutThreshold and LockoutWindow bound online guessing.
//
// Ten and fifteen minutes come from the contract. The pair is what makes
// argon2id's cost meaningful against an online attacker: a tenth of a second
// per guess still allows thousands of guesses a day, whereas ten guesses per
// fifteen minutes allows about a thousand a day spread across every account an
// attacker is willing to lock out of their own service.
const (
	LockoutThreshold = 10
	LockoutWindow    = 15 * time.Minute
)

// RefreshLifetime is how long an unrotated refresh token stays usable.
//
// Thirty days, from the contract. Long because the alternative is asking a
// driver for a password at a traffic light; survivable because every use
// rotates, so a token that sat stolen for a fortnight is still only good until
// the legitimate client next refreshes.
const RefreshLifetime = 30 * 24 * time.Hour

// account is one row of the accounts table, with no password hash in it and no
// json tags on it.
//
// Both absences are deliberate. The hash is read by exactly one query, into a
// local variable, and never travels in a struct — so there is no type in this
// package that could carry it into an encoder by accident. The lack of json
// tags means this type cannot be returned from a handler at all: a handler must
// build an explicit response type, and what that response contains is then a
// visible decision rather than a default.
type account struct {
	id          string
	email       string
	driverID    sql.NullString
	createdAt   time.Time
	lastLoginAt sql.NullTime
}

const accountColumns = `
	id, email, driver_id, created_at, last_login_at`

func scanAccount(scanner interface{ Scan(...any) error }) (account, error) {
	var a account
	err := scanner.Scan(&a.id, &a.email, &a.driverID, &a.createdAt, &a.lastLoginAt)
	return a, err
}

// throttle is one row of signin_attempts: what this email string has been
// doing at the door, whether or not an account stands behind it.
type throttle struct {
	failedAttempts int
	lockedUntil    sql.NullTime
}

// lockedAt reports whether this address is inside its lockout window.
func (t throttle) lockedAt(now time.Time) bool {
	return t.lockedUntil.Valid && t.lockedUntil.Time.After(now)
}

// isUniqueViolation reports a Postgres 23505 against a named constraint.
//
// Checked by constraint name rather than by "any unique violation": the
// accounts table has two unique constraints, and a conflict on the email means
// something quite different to the caller than a conflict on the driver link.
func isUniqueViolation(err error, constraint string) bool {
	var pqErr *pq.Error
	return errors.As(err, &pqErr) && pqErr.Code == "23505" &&
		(constraint == "" || pqErr.Constraint == constraint)
}

func isForeignKeyViolation(err error) bool {
	var pqErr *pq.Error
	return errors.As(err, &pqErr) && pqErr.Code == "23503"
}

// isInvalidTextRepresentation is a Postgres 22P02, which is what a malformed
// UUID looks like coming back from the driver.
func isInvalidTextRepresentation(err error) bool {
	var pqErr *pq.Error
	return errors.As(err, &pqErr) && pqErr.Code == "22P02"
}

// Create registers an account.
//
// Takes the already-hashed password rather than the password: a store method
// that accepted plaintext would be one careless call away from writing it.
func (s *Store) Create(ctx context.Context, email, passwordHash string) (account, error) {
	query := `
		INSERT INTO accounts (email, password_hash)
		VALUES ($1, $2)
		RETURNING ` + accountColumns

	a, err := scanAccount(s.db.QueryRowContext(ctx, query, email, passwordHash))
	if err != nil {
		if isUniqueViolation(err, "") {
			return account{}, ErrEmailTaken
		}
		return account{}, fmt.Errorf("create account: %w", err)
	}
	return a, nil
}

// credentialsByEmail returns an account and its password hash.
//
// The hash comes back as a bare string, not a field, and the only callers are
// the two handlers that must verify a password. It is never stored anywhere
// that outlives the request.
func (s *Store) credentialsByEmail(ctx context.Context, email string) (account, string, error) {
	query := `SELECT ` + accountColumns + `, password_hash FROM accounts WHERE email = $1`

	var a account
	var hash string
	err := s.db.QueryRowContext(ctx, query, email).Scan(
		&a.id, &a.email, &a.driverID, &a.createdAt, &a.lastLoginAt, &hash,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return account{}, "", ErrNoAccount
	}
	if err != nil {
		return account{}, "", fmt.Errorf("find account: %w", err)
	}
	return a, hash, nil
}

// credentialsByID is the same for a signed-in caller changing their password.
func (s *Store) credentialsByID(ctx context.Context, id string) (account, string, error) {
	query := `SELECT ` + accountColumns + `, password_hash FROM accounts WHERE id = $1`

	var a account
	var hash string
	err := s.db.QueryRowContext(ctx, query, id).Scan(
		&a.id, &a.email, &a.driverID, &a.createdAt, &a.lastLoginAt, &hash,
	)
	if errors.Is(err, sql.ErrNoRows) || isInvalidTextRepresentation(err) {
		return account{}, "", ErrNoAccount
	}
	if err != nil {
		return account{}, "", fmt.Errorf("find account: %w", err)
	}
	return a, hash, nil
}

// Find returns one account without its hash, for GET /accounts/me.
func (s *Store) Find(ctx context.Context, id string) (account, error) {
	query := `SELECT ` + accountColumns + ` FROM accounts WHERE id = $1`

	a, err := scanAccount(s.db.QueryRowContext(ctx, query, id))
	if errors.Is(err, sql.ErrNoRows) || isInvalidTextRepresentation(err) {
		return account{}, ErrNoAccount
	}
	if err != nil {
		return account{}, fmt.Errorf("find account: %w", err)
	}
	return a, nil
}

// Throttle reads what this email string has been doing at the door.
//
// Keyed on the normalised email rather than on an account id, and that is the
// whole point: an address nobody has registered has a row here exactly like one
// that is, so the lockout cannot be used to tell the two apart. A missing row
// is simply a clean slate, which is also what an address swept for idleness
// looks like.
func (s *Store) Throttle(ctx context.Context, email string) (throttle, error) {
	var t throttle
	err := s.db.QueryRowContext(ctx,
		`SELECT failed_attempts, locked_until FROM signin_attempts WHERE email = $1`,
		email).Scan(&t.failedAttempts, &t.lockedUntil)
	if errors.Is(err, sql.ErrNoRows) {
		return throttle{}, nil
	}
	if err != nil {
		return throttle{}, fmt.Errorf("read sign-in attempts: %w", err)
	}
	return t, nil
}

// RecordFailure counts a wrong guess against an email and locks it at the
// threshold.
//
// An upsert, because the first failure for an address may be the first time
// this service has ever seen it. The arithmetic is in SQL rather than in Go
// because two concurrent wrong guesses read-then-writing in the handler would
// each see the same count and write the same number, which is how a lockout
// threshold quietly becomes twice what it says; ON CONFLICT DO UPDATE makes the
// pair of them serialise on the row instead.
//
// The CASE appears on the insert branch as well as the update branch. At a
// threshold of ten the first failure can never lock, so that branch looks like
// dead arithmetic — it is there so that lowering LockoutThreshold to one
// remains a change to a constant rather than a silent off-by-one.
func (s *Store) RecordFailure(ctx context.Context, email string) error {
	window := fmt.Sprintf("%d seconds", int(LockoutWindow.Seconds()))
	query := `
		INSERT INTO signin_attempts (email, failed_attempts, locked_until, updated_at)
		VALUES ($1, 1, CASE WHEN 1 >= $2 THEN now() + $3::interval END, now())
		ON CONFLICT (email) DO UPDATE
		   SET failed_attempts = signin_attempts.failed_attempts + 1,
		       locked_until = CASE
		           WHEN signin_attempts.failed_attempts + 1 >= $2
		               THEN now() + $3::interval
		           ELSE signin_attempts.locked_until
		       END,
		       updated_at = now()`

	if _, err := s.db.ExecContext(ctx, query, email, LockoutThreshold, window); err != nil {
		return fmt.Errorf("record failed attempt: %w", err)
	}
	return nil
}

// ClearAttempts forgets an address's failures, which a correct password does.
//
// A delete rather than a reset to zero: a row of zeroes is indistinguishable
// in effect from no row at all, and leaving one behind would mean every
// address that ever signed in successfully kept a row for the sweeper to visit.
func (s *Store) ClearAttempts(ctx context.Context, email string) error {
	if _, err := s.db.ExecContext(ctx,
		`DELETE FROM signin_attempts WHERE email = $1`, email); err != nil {
		return fmt.Errorf("clear sign-in attempts: %w", err)
	}
	return nil
}

// SweepSignInAttempts removes rows that are idle and no longer locked.
//
// This is what stops the table being a denial-of-service vector rather than a
// defence against one. Every unauthenticated sign-in attempt can create a row,
// so without a sweep an attacker rotating through made-up addresses writes to
// this table for free and for ever. Three things bound it together: the key is
// an upsert, so repeating an address costs no new row; the handler refuses to
// key on anything longer than an address could legally be, so a row is a few
// hundred bytes at most; and this delete caps how long one survives. What is
// left is bounded by the number of distinct addresses one attacker can send in
// an hour, which is the same quantity their request rate already bounds.
//
// An hour of idleness rather than fifteen minutes: deleting a row the moment
// its lock expires would hand an attacker a fresh ten guesses on the stroke of
// the window, and the row has to outlive the lock for the count to mean
// anything. Rows still inside a lock are never deleted, whatever their age,
// because deleting one would end the lockout early.
func (s *Store) SweepSignInAttempts(ctx context.Context) (int64, error) {
	result, err := s.db.ExecContext(ctx, `
		DELETE FROM signin_attempts
		 WHERE updated_at <= now() - INTERVAL '1 hour'
		   AND (locked_until IS NULL OR locked_until <= now())`)
	if err != nil {
		return 0, fmt.Errorf("sweep sign-in attempts: %w", err)
	}
	return result.RowsAffected()
}

// RecordSuccess stamps the login.
//
// The failure count is not touched here, because it no longer lives on this
// row: clearing it is ClearAttempts, keyed on the email.
func (s *Store) RecordSuccess(ctx context.Context, id string) (time.Time, error) {
	query := `
		UPDATE accounts
		   SET last_login_at = now(),
		       updated_at = now()
		 WHERE id = $1
		RETURNING last_login_at`

	var at time.Time
	if err := s.db.QueryRowContext(ctx, query, id).Scan(&at); err != nil {
		return time.Time{}, fmt.Errorf("record login: %w", err)
	}
	return at, nil
}

// IssueRefresh stores the digest of a freshly minted refresh token.
func (s *Store) IssueRefresh(
	ctx context.Context, accountID, tokenHash, userAgent string, expiresAt time.Time,
) error {
	query := `
		INSERT INTO refresh_tokens (account_id, token_hash, expires_at, user_agent)
		VALUES ($1, $2, $3, $4)`

	_, err := s.db.ExecContext(ctx, query, accountID, tokenHash, expiresAt,
		nullableString(userAgent))
	if err != nil {
		return fmt.Errorf("issue refresh token: %w", err)
	}
	return nil
}

// RotateRefresh spends one refresh token and mints its replacement.
//
// One transaction, and the revocation happens first. If the insert fails the
// revocation rolls back with it, so there is no outcome where a client's token
// is dead and it holds no replacement. The other order — insert then revoke —
// would leave two live tokens if the revoke failed, which is the state
// rotation exists to make impossible.
//
// The UPDATE is also the lookup: `WHERE revoked_at IS NULL` inside the
// statement means two simultaneous presentations of the same token race in the
// database, and exactly one of them gets a row.
func (s *Store) RotateRefresh(
	ctx context.Context, presentedHash, replacementHash, userAgent string, expiresAt time.Time,
) (string, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return "", fmt.Errorf("rotate refresh token: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var accountID string
	err = tx.QueryRowContext(ctx, `
		UPDATE refresh_tokens
		   SET revoked_at = now()
		 WHERE token_hash = $1
		   AND revoked_at IS NULL
		   AND expires_at > now()
		RETURNING account_id`, presentedHash).Scan(&accountID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrRefreshUnknown
	}
	if err != nil {
		return "", fmt.Errorf("rotate refresh token: %w", err)
	}

	_, err = tx.ExecContext(ctx, `
		INSERT INTO refresh_tokens (account_id, token_hash, expires_at, user_agent)
		VALUES ($1, $2, $3, $4)`,
		accountID, replacementHash, expiresAt, nullableString(userAgent))
	if err != nil {
		return "", fmt.Errorf("rotate refresh token: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return "", fmt.Errorf("rotate refresh token: %w", err)
	}
	return accountID, nil
}

// RevokeRefresh revokes one of an account's tokens.
//
// Scoped by account id as well as by digest, so that holding somebody else's
// token is not by itself authority to end their session.
func (s *Store) RevokeRefresh(ctx context.Context, accountID, tokenHash string) error {
	_, err := s.db.ExecContext(ctx, `
		UPDATE refresh_tokens
		   SET revoked_at = now()
		 WHERE account_id = $1 AND token_hash = $2 AND revoked_at IS NULL`,
		accountID, tokenHash)
	if err != nil {
		return fmt.Errorf("revoke refresh token: %w", err)
	}
	return nil
}

// RevokeAllRefresh ends every session an account has.
func (s *Store) RevokeAllRefresh(ctx context.Context, accountID string) error {
	_, err := s.db.ExecContext(ctx, `
		UPDATE refresh_tokens
		   SET revoked_at = now()
		 WHERE account_id = $1 AND revoked_at IS NULL`, accountID)
	if err != nil {
		return fmt.Errorf("revoke refresh tokens: %w", err)
	}
	return nil
}

// ChangePassword writes a new hash and logs every device out.
//
// Both in one transaction, because the only reason a person changes a password
// in a hurry is that they think somebody else has the old one. A new hash
// without the revocation would leave the intruder's refresh token live — the
// user would have done the thing the interface told them to do and would still
// be compromised.
func (s *Store) ChangePassword(ctx context.Context, accountID, passwordHash string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("change password: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	result, err := tx.ExecContext(ctx, `
		UPDATE accounts
		   SET password_hash = $2, updated_at = now()
		 WHERE id = $1`, accountID, passwordHash)
	if err != nil {
		return fmt.Errorf("change password: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("change password: %w", err)
	}
	if affected == 0 {
		return ErrNoAccount
	}

	if _, err := tx.ExecContext(ctx, `
		UPDATE refresh_tokens
		   SET revoked_at = now()
		 WHERE account_id = $1 AND revoked_at IS NULL`, accountID); err != nil {
		return fmt.Errorf("change password: %w", err)
	}

	// And the lockout goes with it. Somebody whose address has been guessed at
	// ten times is locked out of an account they can still reach with a live
	// access token, and changing the password is the one action that both
	// invalidates whatever the guesser was aiming at and should let the owner
	// back in. The subselect is how a statement holding an account id reaches a
	// table keyed on an email; it is in the same transaction so there is no
	// moment where the password is new and the lock is still standing.
	if _, err := tx.ExecContext(ctx, `
		DELETE FROM signin_attempts
		 WHERE email = (SELECT email FROM accounts WHERE id = $1)`,
		accountID); err != nil {
		return fmt.Errorf("change password: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("change password: %w", err)
	}
	return nil
}

// LinkDriver attaches a driver profile to an account.
//
// The 409 the contract promises comes from the partial unique index on
// driver_id rather than from a prior SELECT, so two accounts claiming the same
// profile at once cannot both succeed.
func (s *Store) LinkDriver(ctx context.Context, accountID, driverID string) error {
	result, err := s.db.ExecContext(ctx, `
		UPDATE accounts SET driver_id = $2, updated_at = now() WHERE id = $1`,
		accountID, driverID)
	if err != nil {
		switch {
		case isUniqueViolation(err, "accounts_driver_id_unique"):
			return ErrDriverTaken
		case isForeignKeyViolation(err):
			return ErrNoDriver
		case isInvalidTextRepresentation(err):
			return ErrNoDriver
		}
		return fmt.Errorf("link driver: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("link driver: %w", err)
	}
	if affected == 0 {
		return ErrNoAccount
	}
	return nil
}

// SweepRefreshTokens removes tokens nobody can use again.
//
// Expired or revoked and a fortnight past it: kept for a while after
// revocation so that a presented-but-dead token is still recognisable as one
// this service issued, which is what makes refresh-token reuse detectable
// rather than merely unsuccessful.
func (s *Store) SweepRefreshTokens(ctx context.Context) (int64, error) {
	result, err := s.db.ExecContext(ctx, `
		DELETE FROM refresh_tokens
		 WHERE expires_at <= now() - INTERVAL '14 days'
		    OR revoked_at <= now() - INTERVAL '14 days'`)
	if err != nil {
		return 0, fmt.Errorf("sweep refresh tokens: %w", err)
	}
	return result.RowsAffected()
}

func nullableString(value string) any {
	if value == "" {
		return nil
	}
	return value
}
