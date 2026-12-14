package auth

import (
	"context"
	"crypto/ed25519"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// Auth ships switched off, which is exactly how an unused code path rots. So
// every test here runs the enabled path too: if `required` stops working,
// these fail long before anyone tries to turn it on.

var testKey = []byte("a-test-signing-key-at-least-32-bytes-long")

// Only the two exact words are a mode. Everything else is invalid, and
// pkg/config turns invalid into a refusal to start — see
// TestATypoFailsClosed there, which is where this rule is now enforced.
func TestOnlyTheExactWordsAreModes(t *testing.T) {
	for _, value := range []string{"off", "required"} {
		if !Mode(value).Valid() {
			t.Errorf("%q should be a valid mode", value)
		}
	}
	for _, value := range []string{"on", "true", "enabled", "requried", "OFF ", "Off", ""} {
		if Mode(value).Valid() {
			t.Errorf("%q must not be accepted as a mode — a typo must not reach the router",
				value)
		}
	}
}

func TestTokenRoundTrips(t *testing.T) {
	signer := NewSignerWithKey(testKey)
	now := time.Now()

	token, expiry, err := signer.Issue("driver-1", now)
	if err != nil {
		t.Fatal(err)
	}
	if !expiry.After(now) {
		t.Error("token expires in the past")
	}

	subject, err := signer.Verify(token, now)
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	if subject != "driver-1" {
		t.Errorf("subject = %q, want driver-1", subject)
	}
}

func TestAnExpiredTokenIsRefused(t *testing.T) {
	signer := NewSignerWithKey(testKey)
	issued := time.Now()

	token, _, err := signer.Issue("driver-1", issued)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := signer.Verify(token, issued.Add(TokenLifetime+time.Second)); err != ErrTokenExpired {
		t.Errorf("err = %v, want ErrTokenExpired", err)
	}
}

func TestATokenSignedWithAnotherKeyIsRefused(t *testing.T) {
	mine := NewSignerWithKey(testKey)
	theirs := NewSignerWithKey([]byte("a-different-key-also-32-bytes-long!!"))

	token, _, err := theirs.Issue("driver-1", time.Now())
	if err != nil {
		t.Fatal(err)
	}

	if _, err := mine.Verify(token, time.Now()); err != ErrTokenSignature {
		t.Errorf("err = %v, want ErrTokenSignature", err)
	}
}

// The classic JWT forgery: swap the algorithm to "none" and drop the
// signature. This implementation never reads alg, so the signature check
// fails regardless — pinned so a future rewrite cannot reintroduce it.
func TestAnUnsignedTokenIsRefused(t *testing.T) {
	signer := NewSignerWithKey(testKey)

	forged := encodeSegment([]byte(`{"alg":"none","typ":"JWT"}`)) + "." +
		encodeSegment([]byte(`{"sub":"victim","exp":99999999999}`)) + "."

	if _, err := signer.Verify(forged, time.Now()); err == nil {
		t.Error("an alg=none token verified")
	}
}

func TestMalformedTokensAreRefused(t *testing.T) {
	signer := NewSignerWithKey(testKey)

	for _, token := range []string{
		"", "not-a-token", "a.b", "a.b.c.d",
		"!!!.???.***",
	} {
		if _, err := signer.Verify(token, time.Now()); err == nil {
			t.Errorf("%q verified", token)
		}
	}
}

func TestShortSecretsAreRefused(t *testing.T) {
	if _, err := NewSignerWithSecret("too-short"); err == nil {
		t.Error("a 9-byte signing secret was accepted")
	}

	if _, err := NewSignerWithSecret(""); err != ErrNoSigningKey {
		t.Errorf("err = %v, want ErrNoSigningKey", err)
	}

	// Whitespace is not a secret, however long it is.
	if _, err := NewSignerWithSecret(strings.Repeat(" ", 64)); err != ErrNoSigningKey {
		t.Errorf("err = %v, want ErrNoSigningKey", err)
	}
}

// MayActAs is what handlers call, and it has to be right in both modes.
func TestMayActAs(t *testing.T) {
	cases := []struct {
		name     string
		ctx      context.Context
		driverID string
		want     bool
	}{
		{"matching subject", WithSubject(context.Background(),
			Subject{DriverID: "a"}), "a", true},
		{"different subject", WithSubject(context.Background(),
			Subject{DriverID: "a"}), "b", false},
		{"no subject at all", context.Background(), "a", false},
		{"empty subject", WithSubject(context.Background(),
			Subject{DriverID: ""}), "a", false},
		// An empty target must never match an empty subject, or a request
		// with no id would authorize against a context with no subject.
		{"empty target", WithSubject(context.Background(),
			Subject{DriverID: ""}), "", false},
	}

	for _, tc := range cases {
		if got := MayActAs(tc.ctx, tc.driverID); got != tc.want {
			t.Errorf("%s: MayActAs = %v, want %v", tc.name, got, tc.want)
		}
	}
}

// MARK: the middleware, in both modes

func probe() (http.Handler, *Subject) {
	seen := &Subject{}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s, ok := SubjectFrom(r.Context()); ok {
			*seen = s
		}
		w.WriteHeader(http.StatusOK)
	}), seen
}

func TestOffModeLetsEveryoneThroughWithAClaimedSubject(t *testing.T) {
	next, seen := probe()
	handler := Middleware(ModeOff, nil)(next)

	request := httptest.NewRequest(http.MethodGet, "/api/v1/drivers/driver-7", nil)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", recorder.Code)
	}
	if seen.DriverID != "driver-7" {
		t.Errorf("subject = %q, want the driver from the path", seen.DriverID)
	}
	if seen.Verified {
		t.Error("off mode must not claim a subject was verified")
	}
}

func TestOffModeReadsTheDriverHeader(t *testing.T) {
	next, seen := probe()
	handler := Middleware(ModeOff, nil)(next)

	request := httptest.NewRequest(http.MethodGet, "/api/v1/nearby-drivers", nil)
	request.Header.Set("X-Maple-Lane-Driver", "driver-9")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	if seen.DriverID != "driver-9" {
		t.Errorf("subject = %q, want driver-9 from the header", seen.DriverID)
	}
}

func TestRequiredModeRefusesAnUntokenedRequest(t *testing.T) {
	next, _ := probe()
	handler := Middleware(ModeRequired, NewSignerWithKey(testKey))(next)

	request := httptest.NewRequest(http.MethodGet, "/api/v1/drivers/driver-7", nil)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", recorder.Code)
	}
	if recorder.Header().Get("WWW-Authenticate") == "" {
		t.Error("a 401 should say how to authenticate")
	}
}

// The attack the path-sniffing in off mode would otherwise enable: claiming
// to be somebody else simply by putting their id in the URL.
func TestRequiredModeIgnoresAClaimedIdentity(t *testing.T) {
	next, seen := probe()
	signer := NewSignerWithKey(testKey)
	handler := Middleware(ModeRequired, signer)(next)

	token, _, err := signer.Issue("the-real-caller", time.Now())
	if err != nil {
		t.Fatal(err)
	}

	request := httptest.NewRequest(http.MethodGet, "/api/v1/drivers/somebody-else", nil)
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("X-Maple-Lane-Driver", "somebody-else")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", recorder.Code)
	}
	if seen.DriverID != "the-real-caller" {
		t.Errorf("subject = %q — the path or header overrode the token", seen.DriverID)
	}
	if !seen.Verified {
		t.Error("a token-verified subject should be marked verified")
	}

	// And the authorization check then refuses the impersonation.
	if MayActAs(WithSubject(context.Background(), *seen), "somebody-else") {
		t.Error("a verified caller was allowed to act for another driver")
	}
}

func TestRequiredModeRefusesAnExpiredToken(t *testing.T) {
	next, _ := probe()
	signer := NewSignerWithKey(testKey)

	issued := time.Now().Add(-TokenLifetime - time.Hour)
	token, _, err := signer.Issue("driver-1", issued)
	if err != nil {
		t.Fatal(err)
	}

	handler := Middleware(ModeRequired, signer)(next)
	request := httptest.NewRequest(http.MethodGet, "/api/v1/drivers/driver-1", nil)
	request.Header.Set("Authorization", "Bearer "+token)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401 for an expired token", recorder.Code)
	}
}

func TestBearerTokenParsing(t *testing.T) {
	if _, err := BearerToken(""); err != ErrNoToken {
		t.Error("empty header should produce ErrNoToken")
	}
	if _, err := BearerToken("Basic abc"); err != ErrNoToken {
		t.Error("a non-bearer scheme should produce ErrNoToken")
	}
	if _, err := BearerToken("Bearer   "); err != ErrNoToken {
		t.Error("a blank bearer value should produce ErrNoToken")
	}
	got, err := BearerToken("Bearer abc.def.ghi")
	if err != nil || got != "abc.def.ghi" {
		t.Errorf("got %q, %v", got, err)
	}
}

// The signing half of enrolment, so the client contract is pinned: the
// signature is over the raw nonce bytes.
func TestTheChallengeIsSignedOverRawNonceBytes(t *testing.T) {
	public, private, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}

	nonce, err := NewNonce()
	if err != nil {
		t.Fatal(err)
	}

	signature := ed25519.Sign(private, []byte(nonce))
	if !ed25519.Verify(public, []byte(nonce), signature) {
		t.Error("a signature over the raw nonce did not verify")
	}

	// A signature over a different nonce must not verify, which is what makes
	// consuming the nonce meaningful.
	other, err := NewNonce()
	if err != nil {
		t.Fatal(err)
	}
	if ed25519.Verify(public, []byte(other), signature) {
		t.Error("a signature verified against the wrong nonce")
	}
}

func TestNoncesAreUnique(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 500; i++ {
		nonce, err := NewNonce()
		if err != nil {
			t.Fatal(err)
		}
		if seen[nonce] {
			t.Fatal("NewNonce repeated a value")
		}
		seen[nonce] = true
	}
}
