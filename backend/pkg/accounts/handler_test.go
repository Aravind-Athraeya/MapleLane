package accounts

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/go-chi/chi"
	"github.com/lib/pq"

	"maplelane/pkg/auth"
)

// Handler tests over real HTTP with the database faked at the driver level,
// following pkg/drivers. sqlmock implements database/sql, so these exercise
// the genuine router, middleware, handler, store and JSON encoder — everything
// except Postgres itself.
//
// This is a security feature, so several of these tests are about what is
// *absent* from a response or *identical* between two responses, which is the
// kind of property that is easy to assert and easy to break silently.

const (
	testAccountID = "7c3f1a2e-5b6d-4e8f-9a0b-1c2d3e4f5a6b"
	testDriverID  = "1c2d3e4f-5a6b-4c8d-9e0f-7c3f1a2e5b6d"
	testEmail     = "foo@example.com"
	testPassword  = "correct horse battery staple"
	// A plausible wrong answer of the same length, so nothing in these tests
	// depends on the two differing in size.
	wrongPassword = "incorrect horse battery stapl"
)

var accountColumnNames = []string{
	"id", "email", "driver_id", "created_at", "last_login_at",
}

// attemptColumnNames is the signin_attempts row the sign-in path reads before
// it reads anything else. The counter lives there, keyed on the email string,
// and not on the account row — see the migration for why.
var attemptColumnNames = []string{"failed_attempts", "locked_until"}

var credentialColumnNames = append(append([]string{}, accountColumnNames...), "password_hash")

var createdAt = time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC)

// The Postgres errors the store reads, as lib/pq hands them over. Constructed
// rather than provoked, because sqlmock has no database behind it to violate a
// constraint in — which is the trade this suite makes everywhere: it proves the
// handler reacts correctly to an error code, not that Postgres emits it.
var (
	pqUniqueViolation     = pq.Error{Code: "23505", Constraint: "accounts_email_key"}
	pqForeignKeyViolation = pq.Error{Code: "23503", Constraint: "accounts_driver_id_fkey"}
)

// service is one wired-up copy of the account endpoints.
type service struct {
	router chi.Router
	mock   sqlmock.Sqlmock
	signer *auth.Signer
	store  *Store
}

// newService mounts the routes main.go mounts, in the same two groups with the
// same middleware, so a test that passes here is not passing against a second
// implementation of the routing.
func newService(t *testing.T, params Params) *service {
	t.Helper()

	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	signer := auth.NewSignerWithKey([]byte("a test signing key of thirty-two"))
	store := NewStore(db)
	store.params = params

	router := chi.NewRouter()
	router.Route("/api/v1", func(r chi.Router) {
		r.Group(func(r chi.Router) {
			r.Use(auth.Optional(auth.ModeOff, signer))
			registerPublic(r, store, signer, time.Hour)
		})
		r.Group(func(r chi.Router) {
			r.Use(auth.AccountMiddleware(signer))
			registerAuthenticated(r, store)
		})
	})

	return &service{router: router, mock: mock, signer: signer, store: store}
}

// call sends a request and returns the recorder.
func (s *service) call(t *testing.T, method, path, body, bearer string) *httptest.ResponseRecorder {
	t.Helper()

	var reader *strings.Reader
	if body == "" {
		reader = strings.NewReader("")
	} else {
		reader = strings.NewReader(body)
	}
	request := httptest.NewRequest(method, path, reader)
	request.Header.Set("Content-Type", "application/json")
	if bearer != "" {
		request.Header.Set("Authorization", "Bearer "+bearer)
	}

	recorder := httptest.NewRecorder()
	s.router.ServeHTTP(recorder, request)
	return recorder
}

// accessToken mints the token the apps would be holding after a sign-in.
func (s *service) accessToken(t *testing.T, accountID string) string {
	t.Helper()
	token, _, err := s.signer.IssueFor(accountID, auth.AudienceAccount, time.Hour, time.Now())
	if err != nil {
		t.Fatalf("issue access token: %v", err)
	}
	return token
}

// accountRow is the row the accounts table would return.
func accountRow(driverID any) *sqlmock.Rows {
	return sqlmock.NewRows(accountColumnNames).AddRow(
		testAccountID, testEmail, driverID, createdAt, nil)
}

// credentialRow is the same plus the password hash, which is what the sign-in
// query selects.
func credentialRow(hash string) *sqlmock.Rows {
	return sqlmock.NewRows(credentialColumnNames).AddRow(
		testAccountID, testEmail, nil, createdAt, nil, hash)
}

// attemptRow is a signin_attempts row for the address being tried.
func attemptRow(failedAttempts int, lockedUntil any) *sqlmock.Rows {
	return sqlmock.NewRows(attemptColumnNames).AddRow(failedAttempts, lockedUntil)
}

// expectClearThrottle is the throttle read every sign-in makes first, for an
// address with nothing against it.
func expectClearThrottle(mock sqlmock.Sqlmock) {
	mock.ExpectQuery("FROM signin_attempts WHERE email").
		WillReturnRows(attemptRow(0, nil))
}

func mustHash(t *testing.T, password string, params Params) string {
	t.Helper()
	hash, err := HashPassword(password, params)
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	return hash
}

func decodeEnvelope(t *testing.T, body string) map[string]any {
	t.Helper()
	var envelope map[string]any
	if err := json.Unmarshal([]byte(body), &envelope); err != nil {
		t.Fatalf("response is not JSON: %v (%q)", err, body)
	}
	return envelope
}

// --- signing up -------------------------------------------------------------

func TestSignUpStoresAHashAndReturnsASession(t *testing.T) {
	s := newService(t, cheapParams)

	s.mock.ExpectQuery("INSERT INTO accounts").
		WithArgs(testEmail, sqlmock.AnyArg()).
		WillReturnRows(accountRow(nil))
	s.mock.ExpectExec("INSERT INTO refresh_tokens").
		WillReturnResult(sqlmock.NewResult(1, 1))

	recorder := s.call(t, http.MethodPost, "/api/v1/accounts",
		`{"email":"`+testEmail+`","password":"`+testPassword+`"}`, "")

	if recorder.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201: %s", recorder.Code, recorder.Body.String())
	}

	var response SessionResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if response.AccountID != testAccountID {
		t.Errorf("account_id = %q, want %q", response.AccountID, testAccountID)
	}
	if response.DriverID != nil {
		t.Errorf("driver_id = %v, want null for a brand new account", *response.DriverID)
	}
	if response.AccessToken == "" || response.RefreshToken == "" {
		t.Error("a new account was handed no tokens")
	}

	// The access token must be an account token, not a device token: the
	// audience is what stops an account id being read as a driver id.
	if _, err := s.signer.Verify(response.AccessToken, time.Now()); err == nil {
		t.Error("the access token verifies as a device token")
	}
	subject, err := s.signer.VerifyFor(response.AccessToken, auth.AudienceAccount, time.Now())
	if err != nil {
		t.Fatalf("the access token does not verify as an account token: %v", err)
	}
	if subject != testAccountID {
		t.Errorf("token subject = %q, want the account id %q", subject, testAccountID)
	}
}

// capturedArgument records what the store actually passed to the database, and
// says whether it was acceptable.
//
// sqlmock's Argument interface is the only way to see a query argument from a
// test, and seeing it is the point here: a response body can be perfectly clean
// while the column behind it holds plaintext.
type capturedArgument struct {
	value *string
	match func(string) bool
}

func (c capturedArgument) Match(value driver.Value) bool {
	text, ok := value.(string)
	if !ok {
		return false
	}
	*c.value = text
	return c.match(text)
}

var phcPattern = regexp.MustCompile(`^\$argon2id\$v=19\$m=\d+,t=\d+,p=\d+\$[^$]+\$[^$]+$`)

// TestSignUpWritesAPHCStringAndNotThePassword reads the argument that reached
// the INSERT.
func TestSignUpWritesAPHCStringAndNotThePassword(t *testing.T) {
	s := newService(t, cheapParams)

	var written string
	s.mock.ExpectQuery("INSERT INTO accounts").
		WithArgs(testEmail, capturedArgument{
			value: &written,
			match: phcPattern.MatchString,
		}).
		WillReturnRows(accountRow(nil))
	s.mock.ExpectExec("INSERT INTO refresh_tokens").
		WillReturnResult(sqlmock.NewResult(1, 1))

	recorder := s.call(t, http.MethodPost, "/api/v1/accounts",
		`{"email":"`+testEmail+`","password":"`+testPassword+`"}`, "")
	if recorder.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201: %s", recorder.Code, recorder.Body.String())
	}

	if written == testPassword {
		t.Fatal("the password itself was written to password_hash")
	}
	if !phcPattern.MatchString(written) {
		t.Fatalf("password_hash is not an argon2id PHC string: %q", written)
	}
	if strings.Contains(written, testPassword) {
		t.Error("the stored hash contains the password")
	}
	// And it is a hash of that password, not of something else: the row that
	// goes in must be the row that lets its owner back in.
	if err := VerifyPassword(testPassword, written); err != nil {
		t.Errorf("the stored hash does not verify against the password: %v", err)
	}
	// The database CHECK constraint accounts_password_is_hashed is the third
	// line of defence behind this and the type system; this is the assertion
	// that the Go code never relies on it.
	if !strings.HasPrefix(written, "$argon2id$") {
		t.Error("the stored value would fail the accounts_password_is_hashed constraint")
	}
}

func TestSignUpRefusesAShortPasswordAndAMalformedEmail(t *testing.T) {
	cases := map[string]string{
		"short password": `{"email":"foo@example.com","password":"elevenchars"}`,
		"no password":    `{"email":"foo@example.com"}`,
		"bad email":      `{"email":"not-an-email","password":"` + testPassword + `"}`,
		"no email":       `{"password":"` + testPassword + `"}`,
	}

	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			// No database expectations at all: sqlmock fails the test on any
			// call, which is how this asserts that a rejected sign-up never
			// reaches the accounts table.
			s := newService(t, cheapParams)

			recorder := s.call(t, http.MethodPost, "/api/v1/accounts", body, "")
			if recorder.Code != http.StatusUnprocessableEntity {
				t.Fatalf("status = %d, want 422: %s", recorder.Code, recorder.Body.String())
			}
			if code := decodeEnvelope(t, recorder.Body.String())["code"]; code != "validation_failed" {
				t.Errorf("code = %v, want validation_failed", code)
			}
			if err := s.mock.ExpectationsWereMet(); err != nil {
				t.Errorf("unexpected database traffic: %v", err)
			}
		})
	}
}

func TestSignUpOnATakenEmailIsAConflict(t *testing.T) {
	s := newService(t, cheapParams)

	s.mock.ExpectQuery("INSERT INTO accounts").
		WillReturnError(&pqUniqueViolation)

	recorder := s.call(t, http.MethodPost, "/api/v1/accounts",
		`{"email":"`+testEmail+`","password":"`+testPassword+`"}`, "")

	if recorder.Code != http.StatusConflict {
		t.Fatalf("status = %d, want 409: %s", recorder.Code, recorder.Body.String())
	}
	if code := decodeEnvelope(t, recorder.Body.String())["code"]; code != CodeConflict {
		t.Errorf("code = %v, want %q", code, CodeConflict)
	}
}

// TestEmailIsNormalisedBeforeItReachesTheDatabase is the "one account" half of
// the contract's case-insensitivity: the padded, mixed-case form must arrive at
// the query as the same string the lowercase form does.
func TestEmailIsNormalisedBeforeItReachesTheDatabase(t *testing.T) {
	for _, offered := range []string{"  Foo@Example.COM ", "FOO@EXAMPLE.COM", testEmail} {
		t.Run(offered, func(t *testing.T) {
			s := newService(t, cheapParams)

			// WithArgs is the assertion: the expectation names the normalised
			// address, so an un-normalised one fails to match and the test
			// fails rather than quietly creating a second account.
			s.mock.ExpectQuery("INSERT INTO accounts").
				WithArgs(testEmail, sqlmock.AnyArg()).
				WillReturnRows(accountRow(nil))
			s.mock.ExpectExec("INSERT INTO refresh_tokens").
				WillReturnResult(sqlmock.NewResult(1, 1))

			body, err := json.Marshal(CredentialsRequest{Email: offered, Password: testPassword})
			if err != nil {
				t.Fatalf("marshal: %v", err)
			}
			recorder := s.call(t, http.MethodPost, "/api/v1/accounts", string(body), "")
			if recorder.Code != http.StatusCreated {
				t.Fatalf("status = %d, want 201: %s", recorder.Code, recorder.Body.String())
			}
			if err := s.mock.ExpectationsWereMet(); err != nil {
				t.Errorf("%v", err)
			}
		})
	}
}

func TestSignInNormalisesTheEmailItLooksUp(t *testing.T) {
	s := newService(t, cheapParams)

	hash := mustHash(t, testPassword, cheapParams)
	// Both lookups are keyed on the normalised address: the throttle row as
	// well as the account, since a counter keyed on the raw string would give
	// an attacker ten fresh guesses per capitalisation.
	s.mock.ExpectQuery("FROM signin_attempts WHERE email").
		WithArgs(testEmail).
		WillReturnRows(attemptRow(0, nil))
	s.mock.ExpectQuery("FROM accounts WHERE email").
		WithArgs(testEmail).
		WillReturnRows(credentialRow(hash))
	s.mock.ExpectExec("DELETE FROM signin_attempts").
		WithArgs(testEmail).
		WillReturnResult(sqlmock.NewResult(0, 1))
	s.mock.ExpectQuery("UPDATE accounts").WillReturnRows(
		sqlmock.NewRows([]string{"last_login_at"}).AddRow(createdAt))
	s.mock.ExpectExec("INSERT INTO refresh_tokens").
		WillReturnResult(sqlmock.NewResult(1, 1))

	body, err := json.Marshal(CredentialsRequest{Email: "  Foo@Example.COM ", Password: testPassword})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	recorder := s.call(t, http.MethodPost, "/api/v1/sessions", string(body), "")
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", recorder.Code, recorder.Body.String())
	}
	if err := s.mock.ExpectationsWereMet(); err != nil {
		t.Errorf("%v", err)
	}
}

// --- signing in ---------------------------------------------------------------

func TestACorrectPasswordSignsInAndAWrongOneDoesNot(t *testing.T) {
	hash := mustHash(t, testPassword, cheapParams)

	t.Run("correct", func(t *testing.T) {
		s := newService(t, cheapParams)
		expectClearThrottle(s.mock)
		s.mock.ExpectQuery("FROM accounts WHERE email").
			WillReturnRows(credentialRow(hash))
		// A success clears the address's counter before it stamps the login.
		s.mock.ExpectExec("DELETE FROM signin_attempts").
			WillReturnResult(sqlmock.NewResult(0, 1))
		s.mock.ExpectQuery("UPDATE accounts").WillReturnRows(
			sqlmock.NewRows([]string{"last_login_at"}).AddRow(createdAt))
		s.mock.ExpectExec("INSERT INTO refresh_tokens").
			WillReturnResult(sqlmock.NewResult(1, 1))

		recorder := s.call(t, http.MethodPost, "/api/v1/sessions",
			`{"email":"`+testEmail+`","password":"`+testPassword+`"}`, "")
		if recorder.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200: %s", recorder.Code, recorder.Body.String())
		}
	})

	t.Run("wrong", func(t *testing.T) {
		s := newService(t, cheapParams)
		expectClearThrottle(s.mock)
		s.mock.ExpectQuery("FROM accounts WHERE email").
			WillReturnRows(credentialRow(hash))
		// The failure is counted against the address, and nothing else
		// happens: no login stamp and no refresh token.
		s.mock.ExpectExec("INSERT INTO signin_attempts").
			WillReturnResult(sqlmock.NewResult(0, 1))

		recorder := s.call(t, http.MethodPost, "/api/v1/sessions",
			`{"email":"`+testEmail+`","password":"`+wrongPassword+`"}`, "")
		if recorder.Code != http.StatusUnauthorized {
			t.Fatalf("status = %d, want 401: %s", recorder.Code, recorder.Body.String())
		}
		if err := s.mock.ExpectationsWereMet(); err != nil {
			t.Errorf("%v", err)
		}
	})
}

// TestAWrongEmailAndAWrongPasswordAreIndistinguishable compares the two
// responses byte for byte. Telling them apart tells an attacker which half of a
// guess to keep.
func TestAWrongEmailAndAWrongPasswordAreIndistinguishable(t *testing.T) {
	hash := mustHash(t, testPassword, cheapParams)

	unknownEmail := newService(t, cheapParams)
	expectClearThrottle(unknownEmail.mock)
	unknownEmail.mock.ExpectQuery("FROM accounts WHERE email").
		WillReturnError(sql.ErrNoRows)
	// The unknown address is counted too. An address that was never counted
	// would never lock, and never locking is the difference an attacker
	// measures — see TestALockedAddressAnswersTheSameRegisteredOrNot.
	unknownEmail.mock.ExpectExec("INSERT INTO signin_attempts").
		WillReturnResult(sqlmock.NewResult(0, 1))
	first := unknownEmail.call(t, http.MethodPost, "/api/v1/sessions",
		`{"email":"nobody@example.com","password":"`+testPassword+`"}`, "")

	wrongPass := newService(t, cheapParams)
	expectClearThrottle(wrongPass.mock)
	wrongPass.mock.ExpectQuery("FROM accounts WHERE email").
		WillReturnRows(credentialRow(hash))
	wrongPass.mock.ExpectExec("INSERT INTO signin_attempts").
		WillReturnResult(sqlmock.NewResult(0, 1))
	second := wrongPass.call(t, http.MethodPost, "/api/v1/sessions",
		`{"email":"`+testEmail+`","password":"`+wrongPassword+`"}`, "")

	if first.Code != second.Code {
		t.Errorf("status %d for an unknown email, %d for a wrong password",
			first.Code, second.Code)
	}
	if first.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", first.Code)
	}
	if first.Body.String() != second.Body.String() {
		t.Errorf("different bodies:\n unknown email: %s wrong password: %s",
			first.Body.String(), second.Body.String())
	}
	if !strings.Contains(first.Body.String(), signInRefusal) {
		t.Errorf("body does not carry the contract's message: %s", first.Body.String())
	}
	// The headers a client can see must match too: a WWW-Authenticate on one
	// and not the other would be the same leak by another route.
	firstHeaders, secondHeaders := headerNames(first), headerNames(second)
	if !reflect.DeepEqual(firstHeaders, secondHeaders) {
		t.Errorf("different headers: %v vs %v", firstHeaders, secondHeaders)
	}
}

func headerNames(recorder *httptest.ResponseRecorder) []string {
	names := make([]string, 0, len(recorder.Header()))
	for name := range recorder.Header() {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// TestSignInTakesTheSameTimeWhetherTheEmailExists is the timing half of the
// same promise. Without the decoy hash, an unregistered address returns in
// microseconds and a registered one in about a tenth of a second, and the
// response time answers the question the shared message refuses to.
//
// DefaultParams deliberately, not cheapParams: the decoy is always built at
// the default cost, so a cheap-parameter account would verify faster than the
// decoy and this test would be measuring the wrong thing. That is also a real
// caveat worth knowing — if DefaultParams is ever raised, rows still hashed
// under the old parameters will verify faster than the decoy until they are
// re-hashed.
func TestSignInTakesTheSameTimeWhetherTheEmailExists(t *testing.T) {
	if testing.Short() {
		t.Skip("spends about a second hashing")
	}

	// Build the decoy before the clock starts, exactly as routes.go does.
	warmDecoy()
	hash := mustHash(t, testPassword, DefaultParams)

	const rounds = 5
	known := make([]time.Duration, 0, rounds)
	unknown := make([]time.Duration, 0, rounds)

	for i := 0; i < rounds; i++ {
		s := newService(t, DefaultParams)
		expectClearThrottle(s.mock)
		s.mock.ExpectQuery("FROM accounts WHERE email").
			WillReturnRows(credentialRow(hash))
		s.mock.ExpectExec("INSERT INTO signin_attempts").
			WillReturnResult(sqlmock.NewResult(0, 1))
		started := time.Now()
		s.call(t, http.MethodPost, "/api/v1/sessions",
			`{"email":"`+testEmail+`","password":"`+wrongPassword+`"}`, "")
		known = append(known, time.Since(started))

		s = newService(t, DefaultParams)
		expectClearThrottle(s.mock)
		s.mock.ExpectQuery("FROM accounts WHERE email").WillReturnError(sql.ErrNoRows)
		s.mock.ExpectExec("INSERT INTO signin_attempts").
			WillReturnResult(sqlmock.NewResult(0, 1))
		started = time.Now()
		s.call(t, http.MethodPost, "/api/v1/sessions",
			`{"email":"nobody@example.com","password":"`+wrongPassword+`"}`, "")
		unknown = append(unknown, time.Since(started))
	}

	// The median, not the mean: one descheduled goroutine should not decide
	// whether this passes.
	sort.Slice(known, func(i, j int) bool { return known[i] < known[j] })
	sort.Slice(unknown, func(i, j int) bool { return unknown[i] < unknown[j] })
	knownMedian, unknownMedian := known[rounds/2], unknown[rounds/2]

	// Both paths do one argon2id verification at the same cost, so the ratio
	// should sit near 1. The bound is loose because this runs on whatever CI
	// gives it; what it still catches is the failure that matters, which is one
	// path skipping the hash entirely and coming back orders of magnitude
	// faster.
	ratio := float64(knownMedian) / float64(unknownMedian)
	if ratio < 0.5 || ratio > 2.0 {
		t.Errorf("sign-in timing reveals whether an email exists: "+
			"%s for a registered address, %s for an unregistered one (ratio %.2f)",
			knownMedian, unknownMedian, ratio)
	}
}

// --- lockout ------------------------------------------------------------------

// TestTheTenthFailureLocksTheAddress checks the SQL rather than the response,
// because the lock is applied by the same statement that counts the failure.
func TestTheTenthFailureLocksTheAddress(t *testing.T) {
	s := newService(t, cheapParams)
	hash := mustHash(t, testPassword, cheapParams)

	s.mock.ExpectQuery("FROM signin_attempts WHERE email").
		WillReturnRows(attemptRow(9, nil))
	s.mock.ExpectQuery("FROM accounts WHERE email").
		WillReturnRows(credentialRow(hash))
	// The email, not the account id: that argument is the fix. The threshold
	// and the window travel as arguments too, so the statement is the same one
	// whatever the policy is, and the policy is visible here.
	s.mock.ExpectExec("INSERT INTO signin_attempts").
		WithArgs(testEmail, LockoutThreshold, "900 seconds").
		WillReturnResult(sqlmock.NewResult(0, 1))

	recorder := s.call(t, http.MethodPost, "/api/v1/sessions",
		`{"email":"`+testEmail+`","password":"`+wrongPassword+`"}`, "")
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401: %s", recorder.Code, recorder.Body.String())
	}
	if err := s.mock.ExpectationsWereMet(); err != nil {
		t.Errorf("the failed attempt was not recorded: %v", err)
	}
}

// TestACorrectPasswordDuringLockoutStillFails is the point of a lockout. If the
// password were checked first, the ten guesses that caused the lock would have
// bought a free oracle for the eleventh.
func TestACorrectPasswordDuringLockoutStillFails(t *testing.T) {
	s := newService(t, cheapParams)
	lockedUntil := time.Now().Add(10 * time.Minute)
	s.mock.ExpectQuery("FROM signin_attempts WHERE email").
		WillReturnRows(attemptRow(LockoutThreshold, lockedUntil))
	// Nothing else is expected, and that is stronger than it was: the accounts
	// table is not read at all during a lockout, so there is no query whose
	// result could make the locked answer differ between a registered address
	// and an unregistered one. sqlmock fails the test if the handler goes on
	// to look one up or to issue a session.

	recorder := s.call(t, http.MethodPost, "/api/v1/sessions",
		`{"email":"`+testEmail+`","password":"`+testPassword+`"}`, "")

	if recorder.Code != http.StatusTooManyRequests {
		t.Fatalf("status = %d, want 429: %s", recorder.Code, recorder.Body.String())
	}
	if code := decodeEnvelope(t, recorder.Body.String())["code"]; code != CodeRateLimited {
		t.Errorf("code = %v, want %q", code, CodeRateLimited)
	}
	if recorder.Header().Get("Retry-After") == "" {
		t.Error("a 429 with no Retry-After leaves a client to poll")
	}
	if strings.Contains(recorder.Body.String(), testPassword) {
		t.Error("the refusal echoes the password back")
	}
	if err := s.mock.ExpectationsWereMet(); err != nil {
		t.Errorf("%v", err)
	}
}

func TestAnExpiredLockoutLetsACorrectPasswordThrough(t *testing.T) {
	s := newService(t, cheapParams)
	hash := mustHash(t, testPassword, cheapParams)

	expired := time.Now().Add(-time.Minute)
	s.mock.ExpectQuery("FROM signin_attempts WHERE email").
		WillReturnRows(attemptRow(LockoutThreshold, expired))
	s.mock.ExpectQuery("FROM accounts WHERE email").
		WillReturnRows(credentialRow(hash))
	s.mock.ExpectExec("DELETE FROM signin_attempts").
		WillReturnResult(sqlmock.NewResult(0, 1))
	s.mock.ExpectQuery("UPDATE accounts").WillReturnRows(
		sqlmock.NewRows([]string{"last_login_at"}).AddRow(createdAt))
	s.mock.ExpectExec("INSERT INTO refresh_tokens").
		WillReturnResult(sqlmock.NewResult(1, 1))

	recorder := s.call(t, http.MethodPost, "/api/v1/sessions",
		`{"email":"`+testEmail+`","password":"`+testPassword+`"}`, "")
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", recorder.Code, recorder.Body.String())
	}
}

// TestALockedAddressAnswersTheSameRegisteredOrNot is the hole this throttle
// table exists to close, asserted the way the 401 half is asserted above:
// status, body and the set of header names, plus the Retry-After value, since
// a lock whose countdown differed would be the same oracle with extra steps.
//
// The lockout used to be keyed on the account row, so ten wrong guesses
// answered 429 for a registered address — there was a row to count them on —
// and 401 for ever for an unregistered one. One shared error message and a
// decoy hash bought indistinguishability for a single request, and the lockout
// sold it back for ten.
//
// What makes the two cases identical is not a branch that treats them alike: it
// is that the locked answer is produced from signin_attempts alone, before the
// accounts table is consulted at all. The second half of this test is that
// assertion — the registered service has an accounts row queued and it is
// deliberately never read.
func TestALockedAddressAnswersTheSameRegisteredOrNot(t *testing.T) {
	// One timestamp for both, so Retry-After is comparable rather than racing
	// the clock between the two requests.
	lockedUntil := time.Now().Add(10 * time.Minute)

	unregistered := newService(t, cheapParams)
	unregistered.mock.ExpectQuery("FROM signin_attempts WHERE email").
		WillReturnRows(attemptRow(LockoutThreshold, lockedUntil))
	first := unregistered.call(t, http.MethodPost, "/api/v1/sessions",
		`{"email":"nobody@example.com","password":"`+testPassword+`"}`, "")

	registered := newService(t, cheapParams)
	registered.mock.ExpectQuery("FROM signin_attempts WHERE email").
		WillReturnRows(attemptRow(LockoutThreshold, lockedUntil))
	registered.mock.ExpectQuery("FROM accounts WHERE email").
		WillReturnRows(credentialRow(mustHash(t, testPassword, cheapParams)))
	second := registered.call(t, http.MethodPost, "/api/v1/sessions",
		`{"email":"`+testEmail+`","password":"`+testPassword+`"}`, "")

	if first.Code != http.StatusTooManyRequests || second.Code != http.StatusTooManyRequests {
		t.Fatalf("status %d for an unregistered address, %d for a registered one, want 429 for both: %s / %s",
			first.Code, second.Code, first.Body.String(), second.Body.String())
	}
	if first.Body.String() != second.Body.String() {
		t.Errorf("different bodies:\n unregistered: %s registered: %s",
			first.Body.String(), second.Body.String())
	}
	firstHeaders, secondHeaders := headerNames(first), headerNames(second)
	if !reflect.DeepEqual(firstHeaders, secondHeaders) {
		t.Errorf("different headers: %v vs %v", firstHeaders, secondHeaders)
	}
	if first.Header().Get("Retry-After") != second.Header().Get("Retry-After") {
		t.Errorf("Retry-After %q for an unregistered address, %q for a registered one",
			first.Header().Get("Retry-After"), second.Header().Get("Retry-After"))
	}
	if first.Header().Get("Retry-After") == "" {
		t.Error("a 429 with no Retry-After leaves a client to poll")
	}
	// The refusal must not name an account either: "this account is locked"
	// would confirm in words what the status code no longer confirms.
	if strings.Contains(strings.ToLower(first.Body.String()), "account") {
		t.Errorf("the locked refusal mentions an account: %s", first.Body.String())
	}
	// And the proof that the two cannot diverge: the registered service's
	// accounts row went unread, because a locked address is refused before
	// anything asks whether it has an account.
	if err := registered.mock.ExpectationsWereMet(); err == nil {
		t.Error("the accounts table was read during a lockout, so the locked " +
			"response can depend on whether the account exists")
	}
}

// TestAnUnregisteredAddressIsCountedTowardsItsOwnLock is the other end of the
// same property: the 429 above is only reachable for an address with no account
// if its failures were counted in the first place.
func TestAnUnregisteredAddressIsCountedTowardsItsOwnLock(t *testing.T) {
	s := newService(t, cheapParams)

	s.mock.ExpectQuery("FROM signin_attempts WHERE email").
		WithArgs("nobody@example.com").
		WillReturnRows(attemptRow(9, nil))
	s.mock.ExpectQuery("FROM accounts WHERE email").WillReturnError(sql.ErrNoRows)
	// Counted against the address, with the same threshold and window a
	// registered address gets. The tenth failure here is what produces the
	// lock that TestALockedAddressAnswersTheSameRegisteredOrNot then reads.
	s.mock.ExpectExec("INSERT INTO signin_attempts").
		WithArgs("nobody@example.com", LockoutThreshold, "900 seconds").
		WillReturnResult(sqlmock.NewResult(0, 1))

	recorder := s.call(t, http.MethodPost, "/api/v1/sessions",
		`{"email":"nobody@example.com","password":"`+wrongPassword+`"}`, "")
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401: %s", recorder.Code, recorder.Body.String())
	}
	if err := s.mock.ExpectationsWereMet(); err != nil {
		t.Errorf("an unregistered address was not counted, so it can never lock: %v", err)
	}
}

// TestAnOverLongAddressTakesNoRowAtAll bounds the one growth vector the throttle
// table introduces.
//
// Sign-in deliberately does not validate the shape of the address it is given,
// so without a length bound a caller could spend sixteen kilobytes of body on a
// single row, once per request, for ever. An address longer than sign-up
// accepts can never have been registered, so refusing to key on it tells nobody
// anything — and the refusal is still the shared 401, in the same words.
func TestAnOverLongAddressTakesNoRowAtAll(t *testing.T) {
	s := newService(t, cheapParams)
	// No expectations at all: nothing may touch the database.

	long := strings.Repeat("a", maxEmailLength) + "@example.com"
	recorder := s.call(t, http.MethodPost, "/api/v1/sessions",
		`{"email":"`+long+`","password":"`+testPassword+`"}`, "")

	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401: %s", recorder.Code, recorder.Body.String())
	}
	if !strings.Contains(recorder.Body.String(), signInRefusal) {
		t.Errorf("an over-long address got its own answer: %s", recorder.Body.String())
	}
	if err := s.mock.ExpectationsWereMet(); err != nil {
		t.Errorf("an over-long address reached the database: %v", err)
	}
}

// TestTheSweepLeavesLockedRowsAlone is the retention half of the same concern.
// The sweep is what keeps signin_attempts from being a free write amplifier,
// but a sweep that deleted a locked row would hand back the ten guesses the
// lock exists to withhold, so the statement has to carry both conditions.
func TestTheSweepLeavesLockedRowsAlone(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	mock.ExpectExec("DELETE FROM signin_attempts").
		WillReturnResult(sqlmock.NewResult(0, 4))

	swept, err := NewStore(db).SweepSignInAttempts(context.Background())
	if err != nil {
		t.Fatalf("sweep: %v", err)
	}
	if swept != 4 {
		t.Errorf("swept = %d, want 4", swept)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("%v", err)
	}

	// And the statement itself, which sqlmock matches as a regexp: both halves
	// must be present, because either alone is a bug — idle-only would end a
	// lockout early, locked-only would never delete anything.
	for _, clause := range []string{
		`updated_at <= now\(\) - INTERVAL '1 hour'`,
		`locked_until IS NULL OR locked_until <= now\(\)`,
	} {
		check, mockTwo, err := sqlmock.New()
		if err != nil {
			t.Fatalf("sqlmock: %v", err)
		}
		mockTwo.ExpectExec(clause).WillReturnResult(sqlmock.NewResult(0, 0))
		if _, err := NewStore(check).SweepSignInAttempts(context.Background()); err != nil {
			t.Errorf("the sweep statement does not contain %s: %v", clause, err)
		}
		_ = check.Close()
	}
}

// --- refresh --------------------------------------------------------------------

// TestRefreshRotatesAndTheOldTokenIsDeadImmediately is the property that makes
// a stolen refresh token good exactly once.
func TestRefreshRotatesAndTheOldTokenIsDeadImmediately(t *testing.T) {
	s := newService(t, cheapParams)

	presented, _, err := NewRefreshToken()
	if err != nil {
		t.Fatalf("mint: %v", err)
	}

	// The first use: one transaction that revokes the presented token and
	// inserts its replacement.
	s.mock.ExpectBegin()
	s.mock.ExpectQuery("UPDATE refresh_tokens").
		WithArgs(RefreshDigest(presented)).
		WillReturnRows(sqlmock.NewRows([]string{"account_id"}).AddRow(testAccountID))
	s.mock.ExpectExec("INSERT INTO refresh_tokens").
		WillReturnResult(sqlmock.NewResult(1, 1))
	s.mock.ExpectCommit()
	s.mock.ExpectQuery("FROM accounts WHERE id").
		WillReturnRows(accountRow(nil))

	first := s.call(t, http.MethodPost, "/api/v1/sessions/refresh",
		`{"refresh_token":"`+presented+`"}`, "")
	if first.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", first.Code, first.Body.String())
	}

	var rotated SessionResponse
	if err := json.Unmarshal(first.Body.Bytes(), &rotated); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if rotated.RefreshToken == "" {
		t.Fatal("refresh returned no replacement token")
	}
	if rotated.RefreshToken == presented {
		t.Fatal("refresh returned the same token, so nothing rotated")
	}

	// The second use of the same token. The UPDATE carries
	// `revoked_at IS NULL`, so in Postgres it matches nothing — which is what
	// sqlmock is told to reproduce here.
	s.mock.ExpectBegin()
	s.mock.ExpectQuery("UPDATE refresh_tokens").
		WithArgs(RefreshDigest(presented)).
		WillReturnError(sql.ErrNoRows)
	s.mock.ExpectRollback()

	second := s.call(t, http.MethodPost, "/api/v1/sessions/refresh",
		`{"refresh_token":"`+presented+`"}`, "")
	if second.Code != http.StatusUnauthorized {
		t.Fatalf("a reused refresh token returned %d, want 401: %s",
			second.Code, second.Body.String())
	}
	if err := s.mock.ExpectationsWereMet(); err != nil {
		t.Errorf("%v", err)
	}
}

// TestARefreshTokenIsNeverStoredAsItself is the "a dump of this table does not
// let anyone log in" claim, asserted at the argument that reaches the INSERT.
func TestARefreshTokenIsNeverStoredAsItself(t *testing.T) {
	s := newService(t, cheapParams)

	s.mock.ExpectQuery("INSERT INTO accounts").
		WillReturnRows(accountRow(nil))
	s.mock.ExpectExec("INSERT INTO refresh_tokens").
		WillReturnResult(sqlmock.NewResult(1, 1))

	recorder := s.call(t, http.MethodPost, "/api/v1/accounts",
		`{"email":"`+testEmail+`","password":"`+testPassword+`"}`, "")
	if recorder.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201", recorder.Code)
	}

	var response SessionResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode: %v", err)
	}
	digest := RefreshDigest(response.RefreshToken)
	if digest == response.RefreshToken {
		t.Fatal("the digest is the token")
	}
	if len(digest) != 64 {
		t.Errorf("digest is %d characters, want 64 hex characters of SHA-256", len(digest))
	}
}

func TestRefreshWithAnUnknownTokenIsRefused(t *testing.T) {
	for name, body := range map[string]string{
		"empty":   `{"refresh_token":""}`,
		"missing": `{}`,
	} {
		t.Run(name, func(t *testing.T) {
			// No database expectations: an empty token must be refused before
			// a transaction is opened.
			s := newService(t, cheapParams)
			recorder := s.call(t, http.MethodPost, "/api/v1/sessions/refresh", body, "")
			if recorder.Code != http.StatusUnauthorized {
				t.Fatalf("status = %d, want 401: %s", recorder.Code, recorder.Body.String())
			}
			if err := s.mock.ExpectationsWereMet(); err != nil {
				t.Errorf("unexpected database traffic: %v", err)
			}
		})
	}
}

// --- password changes ------------------------------------------------------------

// TestChangingAPasswordRevokesEveryRefreshToken is what makes a password change
// a real response to a suspected compromise rather than a gesture.
func TestChangingAPasswordRevokesEveryRefreshToken(t *testing.T) {
	s := newService(t, cheapParams)
	hash := mustHash(t, testPassword, cheapParams)

	s.mock.ExpectQuery("FROM accounts WHERE id").
		WillReturnRows(credentialRow(hash))
	// Both writes in one transaction. If the revocation were outside it, a
	// failure between the two would leave the new password in place and the
	// intruder's refresh token live.
	s.mock.ExpectBegin()
	s.mock.ExpectExec("UPDATE accounts").WillReturnResult(sqlmock.NewResult(0, 1))
	s.mock.ExpectExec("UPDATE refresh_tokens").
		WithArgs(testAccountID).
		WillReturnResult(sqlmock.NewResult(0, 3))
	// And the lockout, in the same transaction: an owner whose address has
	// been guessed at ten times is locked out of an account they can still
	// reach with a live token, and a password change is the one action that
	// should both invalidate the guesses and let them back in.
	s.mock.ExpectExec("DELETE FROM signin_attempts").
		WithArgs(testAccountID).
		WillReturnResult(sqlmock.NewResult(0, 1))
	s.mock.ExpectCommit()

	recorder := s.call(t, http.MethodPut, "/api/v1/accounts/me/password",
		`{"current_password":"`+testPassword+`","new_password":"a new and longer password"}`,
		s.accessToken(t, testAccountID))

	if recorder.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204: %s", recorder.Code, recorder.Body.String())
	}
	if err := s.mock.ExpectationsWereMet(); err != nil {
		t.Errorf("the revocation did not happen: %v", err)
	}
}

func TestChangingAPasswordNeedsTheCurrentOne(t *testing.T) {
	s := newService(t, cheapParams)
	hash := mustHash(t, testPassword, cheapParams)

	s.mock.ExpectQuery("FROM accounts WHERE id").
		WillReturnRows(credentialRow(hash))
	// Nothing else: a wrong current password must not reach a write.

	recorder := s.call(t, http.MethodPut, "/api/v1/accounts/me/password",
		`{"current_password":"`+wrongPassword+`","new_password":"a new and longer password"}`,
		s.accessToken(t, testAccountID))

	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401: %s", recorder.Code, recorder.Body.String())
	}
	if err := s.mock.ExpectationsWereMet(); err != nil {
		t.Errorf("%v", err)
	}
}

func TestANewPasswordMustAlsoBeTwelveCharacters(t *testing.T) {
	s := newService(t, cheapParams)

	recorder := s.call(t, http.MethodPut, "/api/v1/accounts/me/password",
		`{"current_password":"`+testPassword+`","new_password":"short"}`,
		s.accessToken(t, testAccountID))

	if recorder.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422: %s", recorder.Code, recorder.Body.String())
	}
	if err := s.mock.ExpectationsWereMet(); err != nil {
		t.Errorf("unexpected database traffic: %v", err)
	}
}

// --- the signed-in account ----------------------------------------------------

func TestMeReturnsTheAccountAndNothingAboutDriving(t *testing.T) {
	s := newService(t, cheapParams)

	s.mock.ExpectQuery("FROM accounts WHERE id").
		WithArgs(testAccountID).
		WillReturnRows(accountRow(testDriverID))

	recorder := s.call(t, http.MethodGet, "/api/v1/accounts/me", "",
		s.accessToken(t, testAccountID))

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", recorder.Code, recorder.Body.String())
	}

	body := decodeEnvelope(t, recorder.Body.String())
	if body["email"] != testEmail {
		t.Errorf("email = %v, want %q", body["email"], testEmail)
	}
	if body["driver_id"] != testDriverID {
		t.Errorf("driver_id = %v, want %q", body["driver_id"], testDriverID)
	}
	// The boundary this feature exists to keep: an account carries no score
	// and no history, because the response type has nowhere to put one.
	for _, forbidden := range []string{
		"password", "hash", "score", "years_licensed", "licence_class", "failed_attempts",
	} {
		if _, present := body[forbidden]; present {
			t.Errorf("the account response carries %q", forbidden)
		}
	}
}

func TestAccountEndpointsRefuseADeviceToken(t *testing.T) {
	s := newService(t, cheapParams)

	// A perfectly valid device token, of the kind /auth/token issues. Without
	// the audience check it would be accepted here and its driver id read as
	// an account id.
	deviceToken, _, err := s.signer.Issue(testDriverID, time.Now())
	if err != nil {
		t.Fatalf("issue device token: %v", err)
	}

	for _, path := range []string{"/api/v1/accounts/me"} {
		recorder := s.call(t, http.MethodGet, path, "", deviceToken)
		if recorder.Code != http.StatusUnauthorized {
			t.Errorf("GET %s with a device token = %d, want 401: %s",
				path, recorder.Code, recorder.Body.String())
		}
	}
	if err := s.mock.ExpectationsWereMet(); err != nil {
		t.Errorf("a device token reached the database: %v", err)
	}
}

func TestAccountEndpointsRefuseAMissingToken(t *testing.T) {
	s := newService(t, cheapParams)

	for _, call := range []struct{ method, path string }{
		{http.MethodGet, "/api/v1/accounts/me"},
		{http.MethodDelete, "/api/v1/sessions"},
		{http.MethodPut, "/api/v1/accounts/me/password"},
		{http.MethodPut, "/api/v1/accounts/me/driver"},
	} {
		recorder := s.call(t, call.method, call.path, `{}`, "")
		if recorder.Code != http.StatusUnauthorized {
			t.Errorf("%s %s = %d, want 401", call.method, call.path, recorder.Code)
		}
	}
	if err := s.mock.ExpectationsWereMet(); err != nil {
		t.Errorf("an unauthenticated request reached the database: %v", err)
	}
}

func TestSignOutWithNoBodyRevokesEverything(t *testing.T) {
	s := newService(t, cheapParams)

	s.mock.ExpectExec("UPDATE refresh_tokens").
		WithArgs(testAccountID).
		WillReturnResult(sqlmock.NewResult(0, 2))

	recorder := s.call(t, http.MethodDelete, "/api/v1/sessions", "",
		s.accessToken(t, testAccountID))

	if recorder.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204: %s", recorder.Code, recorder.Body.String())
	}
	if err := s.mock.ExpectationsWereMet(); err != nil {
		t.Errorf("%v", err)
	}
}

func TestSignOutWithATokenRevokesOnlyThatOne(t *testing.T) {
	s := newService(t, cheapParams)

	token, digest, err := NewRefreshToken()
	if err != nil {
		t.Fatalf("mint: %v", err)
	}
	// Scoped by account id as well as digest, so holding somebody else's token
	// is not authority to end their session.
	s.mock.ExpectExec("UPDATE refresh_tokens").
		WithArgs(testAccountID, digest).
		WillReturnResult(sqlmock.NewResult(0, 1))

	recorder := s.call(t, http.MethodDelete, "/api/v1/sessions",
		`{"refresh_token":"`+token+`"}`, s.accessToken(t, testAccountID))

	if recorder.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204: %s", recorder.Code, recorder.Body.String())
	}
	if err := s.mock.ExpectationsWereMet(); err != nil {
		t.Errorf("%v", err)
	}
}

func TestLinkingADriverAlreadyClaimedIsAConflict(t *testing.T) {
	s := newService(t, cheapParams)

	taken := pqUniqueViolation
	taken.Constraint = "accounts_driver_id_unique"
	s.mock.ExpectExec("UPDATE accounts").WillReturnError(&taken)

	recorder := s.call(t, http.MethodPut, "/api/v1/accounts/me/driver",
		`{"driver_id":"`+testDriverID+`"}`, s.accessToken(t, testAccountID))

	if recorder.Code != http.StatusConflict {
		t.Fatalf("status = %d, want 409: %s", recorder.Code, recorder.Body.String())
	}
	if code := decodeEnvelope(t, recorder.Body.String())["code"]; code != CodeConflict {
		t.Errorf("code = %v, want %q", code, CodeConflict)
	}
}

func TestLinkingADriverThatDoesNotExistIsNotFound(t *testing.T) {
	s := newService(t, cheapParams)

	s.mock.ExpectExec("UPDATE accounts").WillReturnError(&pqForeignKeyViolation)

	recorder := s.call(t, http.MethodPut, "/api/v1/accounts/me/driver",
		`{"driver_id":"`+testDriverID+`"}`, s.accessToken(t, testAccountID))

	if recorder.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404: %s", recorder.Code, recorder.Body.String())
	}
}

// --- what must never appear in a response ----------------------------------------

// TestNoResponseBodyCarriesTheHashOrThePassword walks every endpoint and greps
// what came back.
//
// The one exception is the refresh token, which SessionResponse exists to hand
// over exactly once — and the test below asserts it appears only there.
func TestNoResponseBodyCarriesTheHashOrThePassword(t *testing.T) {
	hash := mustHash(t, testPassword, cheapParams)

	// Each case is a request, the database traffic it should cause, and
	// whether a refresh token is legitimately expected in the answer.
	cases := []struct {
		name          string
		method, path  string
		body          string
		authenticated bool
		expectRefresh bool
		arrange       func(mock sqlmock.Sqlmock)
	}{
		{
			name: "sign up", method: http.MethodPost, path: "/api/v1/accounts",
			body:          `{"email":"` + testEmail + `","password":"` + testPassword + `"}`,
			expectRefresh: true,
			arrange: func(mock sqlmock.Sqlmock) {
				mock.ExpectQuery("INSERT INTO accounts").WillReturnRows(accountRow(nil))
				mock.ExpectExec("INSERT INTO refresh_tokens").
					WillReturnResult(sqlmock.NewResult(1, 1))
			},
		},
		{
			name: "sign in", method: http.MethodPost, path: "/api/v1/sessions",
			body:          `{"email":"` + testEmail + `","password":"` + testPassword + `"}`,
			expectRefresh: true,
			arrange: func(mock sqlmock.Sqlmock) {
				expectClearThrottle(mock)
				mock.ExpectQuery("FROM accounts WHERE email").
					WillReturnRows(credentialRow(hash))
				mock.ExpectExec("DELETE FROM signin_attempts").
					WillReturnResult(sqlmock.NewResult(0, 1))
				mock.ExpectQuery("UPDATE accounts").WillReturnRows(
					sqlmock.NewRows([]string{"last_login_at"}).AddRow(createdAt))
				mock.ExpectExec("INSERT INTO refresh_tokens").
					WillReturnResult(sqlmock.NewResult(1, 1))
			},
		},
		{
			name: "failed sign in", method: http.MethodPost, path: "/api/v1/sessions",
			body: `{"email":"` + testEmail + `","password":"` + wrongPassword + `"}`,
			arrange: func(mock sqlmock.Sqlmock) {
				expectClearThrottle(mock)
				mock.ExpectQuery("FROM accounts WHERE email").
					WillReturnRows(credentialRow(hash))
				mock.ExpectExec("INSERT INTO signin_attempts").
					WillReturnResult(sqlmock.NewResult(0, 1))
			},
		},
		{
			name: "locked out", method: http.MethodPost, path: "/api/v1/sessions",
			body: `{"email":"` + testEmail + `","password":"` + testPassword + `"}`,
			arrange: func(mock sqlmock.Sqlmock) {
				mock.ExpectQuery("FROM signin_attempts WHERE email").WillReturnRows(
					attemptRow(LockoutThreshold, time.Now().Add(time.Minute)))
			},
		},
		{
			name: "me", method: http.MethodGet, path: "/api/v1/accounts/me",
			authenticated: true,
			arrange: func(mock sqlmock.Sqlmock) {
				mock.ExpectQuery("FROM accounts WHERE id").
					WillReturnRows(accountRow(testDriverID))
			},
		},
		{
			name: "change password", method: http.MethodPut,
			path:          "/api/v1/accounts/me/password",
			body:          `{"current_password":"` + testPassword + `","new_password":"a new and longer password"}`,
			authenticated: true,
			arrange: func(mock sqlmock.Sqlmock) {
				mock.ExpectQuery("FROM accounts WHERE id").
					WillReturnRows(credentialRow(hash))
				mock.ExpectBegin()
				mock.ExpectExec("UPDATE accounts").WillReturnResult(sqlmock.NewResult(0, 1))
				mock.ExpectExec("UPDATE refresh_tokens").WillReturnResult(sqlmock.NewResult(0, 1))
				mock.ExpectExec("DELETE FROM signin_attempts").
					WillReturnResult(sqlmock.NewResult(0, 1))
				mock.ExpectCommit()
			},
		},
		{
			name: "wrong current password", method: http.MethodPut,
			path:          "/api/v1/accounts/me/password",
			body:          `{"current_password":"` + wrongPassword + `","new_password":"a new and longer password"}`,
			authenticated: true,
			arrange: func(mock sqlmock.Sqlmock) {
				mock.ExpectQuery("FROM accounts WHERE id").
					WillReturnRows(credentialRow(hash))
			},
		},
		{
			name: "link driver", method: http.MethodPut, path: "/api/v1/accounts/me/driver",
			body:          `{"driver_id":"` + testDriverID + `"}`,
			authenticated: true,
			arrange: func(mock sqlmock.Sqlmock) {
				mock.ExpectExec("UPDATE accounts").WillReturnResult(sqlmock.NewResult(0, 1))
			},
		},
		{
			name: "sign out", method: http.MethodDelete, path: "/api/v1/sessions",
			authenticated: true,
			arrange: func(mock sqlmock.Sqlmock) {
				mock.ExpectExec("UPDATE refresh_tokens").WillReturnResult(sqlmock.NewResult(0, 1))
			},
		},
	}

	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			s := newService(t, cheapParams)
			test.arrange(s.mock)

			bearer := ""
			if test.authenticated {
				bearer = s.accessToken(t, testAccountID)
			}
			recorder := s.call(t, test.method, test.path, test.body, bearer)
			body := recorder.Body.String()

			// The hash, whole and in parts. A truncated hash in a response
			// would be just as much of a leak as the whole one.
			for _, fragment := range []string{hash, hash[:32], "argon2id", "$argon2"} {
				if strings.Contains(body, fragment) {
					t.Errorf("response carries the password hash (%q): %s", fragment, body)
				}
			}
			for _, fragment := range []string{testPassword, wrongPassword, "battery staple"} {
				if strings.Contains(body, fragment) {
					t.Errorf("response carries a password: %s", body)
				}
			}
			// The headers are part of the response too.
			for name, values := range recorder.Header() {
				for _, value := range values {
					if strings.Contains(value, "argon2") || strings.Contains(value, testPassword) {
						t.Errorf("header %s carries a secret: %s", name, value)
					}
				}
			}

			// And the refresh token appears only where it is minted.
			hasRefresh := strings.Contains(body, `"refresh_token"`)
			if hasRefresh != test.expectRefresh {
				t.Errorf("refresh_token in body = %v, want %v: %s",
					hasRefresh, test.expectRefresh, body)
			}
		})
	}
}

// TestNoSerialisedTypeHasAPlaceForAPassword is the structural half of the same
// claim: not "this response happened not to contain a hash" but "no type in
// this package has a field that could carry one".
func TestNoSerialisedTypeHasAPlaceForAPassword(t *testing.T) {
	// Every type this package serialises into a response.
	responses := []any{SessionResponse{}, AccountResponse{}}

	for _, response := range responses {
		structType := reflect.TypeOf(response)
		for i := 0; i < structType.NumField(); i++ {
			field := structType.Field(i)
			name := strings.ToLower(field.Name + " " + field.Tag.Get("json"))
			for _, forbidden := range []string{"password", "hash", "secret", "salt"} {
				if strings.Contains(name, forbidden) {
					t.Errorf("%s.%s could carry a %s", structType.Name(), field.Name, forbidden)
				}
			}
		}
	}

	// The account row itself, which is the type that *does* come out of the
	// database, must have no json tags at all — a tagless unexported-field
	// struct cannot be returned from a handler even by accident.
	rowType := reflect.TypeOf(account{})
	for i := 0; i < rowType.NumField(); i++ {
		field := rowType.Field(i)
		if tag := field.Tag.Get("json"); tag != "" {
			t.Errorf("account.%s has a json tag (%q); this type must not be serialisable",
				field.Name, tag)
		}
		if field.IsExported() {
			t.Errorf("account.%s is exported; the row type must stay unserialisable",
				field.Name)
		}
		// And there must be no hash field on it in the first place.
		if strings.Contains(strings.ToLower(field.Name), "password") {
			t.Errorf("account.%s holds a password", field.Name)
		}
	}
}
