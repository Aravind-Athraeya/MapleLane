package auth

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// These cover the one thing adding a second way to authenticate could break:
// the two kinds of token both name a UUID, and nothing but the audience keeps
// a driver id from being read as an account id.

func testSigner() *Signer { return NewSignerWithKey([]byte("a test signing key of thirty-two")) }

func TestADeviceTokenDoesNotVerifyAsAnAccountToken(t *testing.T) {
	signer := testSigner()
	now := time.Now()

	token, _, err := signer.Issue("1c2d3e4f-5a6b-4c8d-9e0f-7c3f1a2e5b6d", now)
	if err != nil {
		t.Fatalf("issue: %v", err)
	}

	if _, err := signer.Verify(token, now); err != nil {
		t.Errorf("a device token does not verify as one: %v", err)
	}
	if _, err := signer.VerifyFor(token, AudienceAccount, now); err != ErrTokenAudience {
		t.Errorf("VerifyFor(account) = %v, want ErrTokenAudience", err)
	}
}

func TestAnAccountTokenDoesNotVerifyAsADeviceToken(t *testing.T) {
	signer := testSigner()
	now := time.Now()

	const accountID = "7c3f1a2e-5b6d-4e8f-9a0b-1c2d3e4f5a6b"
	token, expiry, err := signer.IssueFor(accountID, AudienceAccount, time.Hour, now)
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	if !expiry.Equal(now.Add(time.Hour)) {
		t.Errorf("expiry = %s, want the lifetime it was issued with", expiry)
	}

	subject, err := signer.VerifyFor(token, AudienceAccount, now)
	if err != nil {
		t.Fatalf("an account token does not verify as one: %v", err)
	}
	if subject != accountID {
		t.Errorf("subject = %q, want %q", subject, accountID)
	}

	// The failure this prevents: without the audience the account id below
	// would reach MayActAs as a driver id, and an account would be authority
	// over whichever driver profile happened to share its id.
	if _, err := signer.Verify(token, now); err != ErrTokenAudience {
		t.Errorf("Verify = %v, want ErrTokenAudience", err)
	}
}

// TestATokenWithNoAudienceIsStillADeviceToken is the compatibility clause.
// Every token issued before accounts existed is in that shape, and rejecting
// them would have signed out every enrolled phone on deploy.
func TestATokenWithNoAudienceIsStillADeviceToken(t *testing.T) {
	signer := testSigner()
	now := time.Now()

	// Hand-built, because Issue cannot produce one any more.
	header := encodeSegment([]byte(`{"alg":"HS256","typ":"JWT"}`))
	payload, err := json.Marshal(map[string]any{
		"sub": "1c2d3e4f-5a6b-4c8d-9e0f-7c3f1a2e5b6d",
		"iat": now.Unix(),
		"exp": now.Add(time.Hour).Unix(),
	})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	signing := header + "." + encodeSegment(payload)
	legacy := signing + "." + encodeSegment(signer.sign(signing))

	if _, err := signer.Verify(legacy, now); err != nil {
		t.Errorf("a token issued before accounts existed stopped verifying: %v", err)
	}
	if _, err := signer.VerifyFor(legacy, AudienceAccount, now); err != ErrTokenAudience {
		t.Errorf("a legacy token was accepted as an account token: %v", err)
	}
}

func TestAccountMiddlewareEstablishesTheAccountAndNotADriver(t *testing.T) {
	signer := testSigner()
	const accountID = "7c3f1a2e-5b6d-4e8f-9a0b-1c2d3e4f5a6b"

	token, _, err := signer.IssueFor(accountID, AudienceAccount, time.Hour, time.Now())
	if err != nil {
		t.Fatalf("issue: %v", err)
	}

	var seen Subject
	var sawAccount bool
	handler := AccountMiddleware(signer)(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			seen, _ = SubjectFrom(r.Context())
			_, sawAccount = AccountFrom(r.Context())
			w.WriteHeader(http.StatusOK)
		}))

	request := httptest.NewRequest(http.MethodGet, "/api/v1/accounts/me", nil)
	request.Header.Set("Authorization", "Bearer "+token)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: %s", recorder.Code, recorder.Body.String())
	}
	if !sawAccount {
		t.Error("AccountFrom found no account")
	}
	if seen.AccountID != accountID {
		t.Errorf("AccountID = %q, want %q", seen.AccountID, accountID)
	}
	// The important half: an account token confers no authority over a driver
	// profile, so MayActAs must refuse even for the account's own id.
	if seen.DriverID != "" {
		t.Errorf("DriverID = %q, want empty for an account caller", seen.DriverID)
	}
	if MayActAs(request.Context(), accountID) {
		t.Error("an account token was treated as authority over a driver profile")
	}
}

func TestAccountMiddlewareRefusesWhatItShould(t *testing.T) {
	signer := testSigner()
	deviceToken, _, err := signer.Issue("1c2d3e4f-5a6b-4c8d-9e0f-7c3f1a2e5b6d", time.Now())
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	expired, _, err := signer.IssueFor("7c3f1a2e-5b6d-4e8f-9a0b-1c2d3e4f5a6b",
		AudienceAccount, time.Hour, time.Now().Add(-2*time.Hour))
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	// A token signed by somebody else's key, which is the forgery case.
	forged, _, err := NewSignerWithKey([]byte("a different key, also thirty-two")).
		IssueFor("7c3f1a2e-5b6d-4e8f-9a0b-1c2d3e4f5a6b", AudienceAccount, time.Hour, time.Now())
	if err != nil {
		t.Fatalf("issue: %v", err)
	}

	cases := map[string]string{
		"no header":    "",
		"device token": deviceToken,
		"expired":      expired,
		"forged":       forged,
		"nonsense":     "not.a.token",
		"empty bearer": " ",
		"base64 noise": base64.RawURLEncoding.EncodeToString([]byte("nonsense")),
	}

	for name, token := range cases {
		t.Run(name, func(t *testing.T) {
			reached := false
			handler := AccountMiddleware(signer)(http.HandlerFunc(
				func(w http.ResponseWriter, r *http.Request) { reached = true }))

			request := httptest.NewRequest(http.MethodGet, "/api/v1/accounts/me", nil)
			if token != "" {
				request.Header.Set("Authorization", "Bearer "+token)
			}
			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, request)

			if reached {
				t.Fatal("the handler ran")
			}
			if recorder.Code != http.StatusUnauthorized {
				t.Errorf("status = %d, want 401", recorder.Code)
			}
			if !strings.Contains(recorder.Header().Get("WWW-Authenticate"), "Bearer") {
				t.Error("a 401 with no WWW-Authenticate challenge")
			}
			if code := recorder.Body.String(); !strings.Contains(code, `"unauthorized"`) {
				t.Errorf("body = %s, want the unauthorized envelope", code)
			}
		})
	}
}

// TestAccountMiddlewareIgnoresTheAuthMode records the deliberate divergence
// from Middleware: there is no chicken-and-egg for accounts, so `off` does not
// weaken these endpoints.
func TestAccountMiddlewareIgnoresTheAuthMode(t *testing.T) {
	// AccountMiddleware takes no Mode at all, which is the assertion. What is
	// checked here is the consequence: a request with no token is refused, in
	// a process where auth.Mode would have been `off`.
	handler := AccountMiddleware(testSigner())(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) }))

	request := httptest.NewRequest(http.MethodGet, "/api/v1/accounts/me", nil)
	request.Header.Set("X-Maple-Lane-Driver", "1c2d3e4f-5a6b-4c8d-9e0f-7c3f1a2e5b6d")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401: the claimed-driver header must not "+
			"stand in for an account", recorder.Code)
	}
}

// TestOptionalAcceptsAnAccountTokenWithoutGrantingDriverAuthority covers the
// interop case the apps will actually hit: they keep an access token in memory
// and attach it to every request, so a refresh or a sign-up arrives carrying
// one. Refusing it would 401 the call a client makes to recover from a 401.
func TestOptionalAcceptsAnAccountTokenWithoutGrantingDriverAuthority(t *testing.T) {
	signer := testSigner()
	const accountID = "7c3f1a2e-5b6d-4e8f-9a0b-1c2d3e4f5a6b"

	token, _, err := signer.IssueFor(accountID, AudienceAccount, time.Hour, time.Now())
	if err != nil {
		t.Fatalf("issue: %v", err)
	}

	var seen Subject
	handler := Optional(ModeOff, signer)(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			seen, _ = SubjectFrom(r.Context())
			w.WriteHeader(http.StatusOK)
		}))

	request := httptest.NewRequest(http.MethodPost, "/api/v1/sessions/refresh", nil)
	request.Header.Set("Authorization", "Bearer "+token)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200: an attached account token must not "+
			"break the bootstrap endpoints", recorder.Code)
	}
	if seen.AccountID != accountID {
		t.Errorf("AccountID = %q, want %q", seen.AccountID, accountID)
	}
	if seen.DriverID != "" {
		t.Errorf("DriverID = %q, want empty: an account token is not authority "+
			"over a driver profile", seen.DriverID)
	}
}
