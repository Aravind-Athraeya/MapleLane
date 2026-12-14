package accounts

import (
	"errors"
	"strings"
	"testing"
)

// What these prove is narrow and worth stating: that the thing written to the
// database is an argon2id hash of the password and not the password, that two
// accounts with the same password do not share a stored value, and that a
// verification failure is a failure rather than a crash. Everything above this
// — statuses, messages, timing — is in handler_test.go.

// cheapParams keeps the suite quick where the cost is not what is under test.
//
// 8 MiB and one pass instead of 64 MiB and three. Any test that is about the
// cost itself, which means the timing test, uses DefaultParams.
var cheapParams = Params{Memory: 8 * 1024, Time: 1, Threads: 1, SaltLength: 16, KeyLength: 32}

func TestACorrectPasswordVerifiesAndAWrongOneDoesNot(t *testing.T) {
	const password = "a quiet afternoon in dundas"

	hash, err := HashPassword(password, cheapParams)
	if err != nil {
		t.Fatalf("hash: %v", err)
	}

	if err := VerifyPassword(password, hash); err != nil {
		t.Errorf("the correct password did not verify: %v", err)
	}
	for _, wrong := range []string{
		"a quiet afternoon in dundaS",
		"a quiet afternoon in dunda",
		"a quiet afternoon in dundas ",
		"",
	} {
		if err := VerifyPassword(wrong, hash); !errors.Is(err, ErrPasswordMismatch) {
			t.Errorf("VerifyPassword(%q) = %v, want ErrPasswordMismatch", wrong, err)
		}
	}
}

func TestTheStoredHashIsArgon2idAndNotThePassword(t *testing.T) {
	const password = "twelve or more characters"

	hash, err := HashPassword(password, DefaultParams)
	if err != nil {
		t.Fatalf("hash: %v", err)
	}

	if !strings.HasPrefix(hash, "$argon2id$v=19$") {
		t.Errorf("hash does not announce itself as argon2id v19: %q", hash)
	}
	if !strings.Contains(hash, "m=65536,t=3,p=1") {
		t.Errorf("hash does not carry the default parameters: %q", hash)
	}
	// The point of the PHC string: the parameters travel with the hash, so
	// raising them later leaves old rows verifiable.
	if strings.Contains(hash, password) {
		t.Errorf("the password is inside its own hash: %q", hash)
	}
	// Anything derived from the password by a reversible transformation would
	// also be a leak, and the cheapest check for the worst case is that no
	// long run of the password's characters survives.
	for _, fragment := range []string{"twelve", "characters", "or more"} {
		if strings.Contains(hash, fragment) {
			t.Errorf("hash contains %q from the password: %q", fragment, hash)
		}
	}
}

func TestTheSamePasswordTwiceGivesTwoDifferentHashes(t *testing.T) {
	const password = "the same password twice"

	first, err := HashPassword(password, cheapParams)
	if err != nil {
		t.Fatalf("hash: %v", err)
	}
	second, err := HashPassword(password, cheapParams)
	if err != nil {
		t.Fatalf("hash: %v", err)
	}

	if first == second {
		t.Fatal("two hashes of the same password are identical, so the salt is not random")
	}
	// Both must still verify: a salt that broke verification would also make
	// them differ, and this is what tells the two apart.
	if err := VerifyPassword(password, first); err != nil {
		t.Errorf("first hash does not verify: %v", err)
	}
	if err := VerifyPassword(password, second); err != nil {
		t.Errorf("second hash does not verify: %v", err)
	}
	// And the salts themselves must differ, not merely the digests.
	_, firstSalt, _, err := decodeHash(first)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	_, secondSalt, _, err := decodeHash(second)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	if string(firstSalt) == string(secondSalt) {
		t.Error("the two hashes share a salt")
	}
}

// TestParametersAreReadFromTheHashRatherThanAssumed is what makes raising the
// cost later a deploy rather than a forced password reset for everybody.
func TestParametersAreReadFromTheHashRatherThanAssumed(t *testing.T) {
	const password = "hashed under the old parameters"

	old := Params{Memory: 8 * 1024, Time: 1, Threads: 1, SaltLength: 16, KeyLength: 32}
	hash, err := HashPassword(password, old)
	if err != nil {
		t.Fatalf("hash: %v", err)
	}

	// Verified by the same code that would be verifying DefaultParams hashes.
	// If it assumed the current cost, this would fail.
	if err := VerifyPassword(password, hash); err != nil {
		t.Errorf("a hash made with lower parameters stopped verifying: %v", err)
	}
}

func TestAnUnreadableHashIsNotReportedAsAWrongPassword(t *testing.T) {
	cases := map[string]string{
		"empty":            "",
		"not PHC":          "not-a-hash",
		"bcrypt":           "$2a$10$abcdefghijklmnopqrstuv",
		"argon2i":          "$argon2i$v=19$m=65536,t=3,p=1$c29tZXNhbHQ$c29tZWhhc2g",
		"future version":   "$argon2id$v=20$m=65536,t=3,p=1$c29tZXNhbHQ$c29tZWhhc2g",
		"absurd memory":    "$argon2id$v=19$m=99999999,t=3,p=1$c29tZXNhbHQ$c29tZWhhc2g",
		"bad base64 salt":  "$argon2id$v=19$m=65536,t=3,p=1$not base64!$c29tZWhhc2g",
		"zero passes":      "$argon2id$v=19$m=65536,t=0,p=1$c29tZXNhbHQ$c29tZWhhc2g",
		"plaintext in row": "correct horse battery staple",
	}

	for name, stored := range cases {
		t.Run(name, func(t *testing.T) {
			err := VerifyPassword("anything at all", stored)
			if !errors.Is(err, ErrHashMalformed) {
				t.Errorf("VerifyPassword against %q = %v, want ErrHashMalformed", stored, err)
			}
			// It must never be the other error: a malformed row is our bug,
			// and reporting it as a wrong password would hide it in the one
			// place nobody looks, a user's failed sign-in.
			if errors.Is(err, ErrPasswordMismatch) {
				t.Error("an unreadable hash was reported as a wrong password")
			}
		})
	}
}

// TestTheDecoyHashMatchesNoPassword guards the timing equalisation against the
// obvious way to get it wrong: a decoy that something can sign in against.
func TestTheDecoyHashMatchesNoPassword(t *testing.T) {
	decoy := decoyHash()

	if !strings.HasPrefix(decoy, "$argon2id$") {
		t.Fatalf("the decoy is not an argon2id hash: %q", decoy)
	}
	for _, guess := range []string{"", "password", "maple lane decoy", decoy} {
		if err := VerifyPassword(guess, decoy); err == nil {
			t.Errorf("the decoy hash verified against %q", guess)
		}
	}
	// And it must cost what a real verification costs, or it equalises
	// nothing. Compared by parameters rather than by stopwatch, which is the
	// stable half of that claim; the stopwatch half is in handler_test.go.
	params, _, _, err := decodeHash(decoy)
	if err != nil {
		t.Fatalf("decode decoy: %v", err)
	}
	if params.Memory != DefaultParams.Memory || params.Time != DefaultParams.Time {
		t.Errorf("decoy costs m=%d,t=%d, real hashes cost m=%d,t=%d",
			params.Memory, params.Time, DefaultParams.Memory, DefaultParams.Time)
	}
}

func TestEmailNormalisation(t *testing.T) {
	cases := map[string]string{
		"  Foo@Example.COM ":  "foo@example.com",
		"foo@example.com":     "foo@example.com",
		"FOO@EXAMPLE.COM":     "foo@example.com",
		"\tfoo@Example.com\n": "foo@example.com",
	}
	for input, want := range cases {
		if got := NormaliseEmail(input); got != want {
			t.Errorf("NormaliseEmail(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestEmailValidation(t *testing.T) {
	valid := []string{
		"foo@example.com",
		"foo.bar+tag@example.co.uk",
		"a@b.ca",
	}
	for _, email := range valid {
		if err := validateEmail(NormaliseEmail(email)); err != nil {
			t.Errorf("validateEmail(%q) = %v, want nil", email, err)
		}
	}

	invalid := []string{
		"",
		"not-an-email",
		"@example.com",
		"foo@",
		// Valid per the RFC and not an address a phone receives mail at.
		"someone@localhost",
		// A display name plus an address is not an address.
		"Someone <someone@example.com>",
		strings.Repeat("a", 250) + "@example.com",
	}
	for _, email := range invalid {
		if err := validateEmail(NormaliseEmail(email)); err == nil {
			t.Errorf("validateEmail(%q) = nil, want an error", email)
		}
	}
}

func TestPasswordLengthIsCountedInCharactersNotBytes(t *testing.T) {
	// Twelve characters, thirty-six bytes. A byte count would have held this
	// alphabet to a different rule from a Latin one.
	if err := validatePassword("日本語日本語日本語日本語"); err != nil {
		t.Errorf("a twelve-character passphrase was rejected: %v", err)
	}
	if err := validatePassword("短すぎる"); err == nil {
		t.Error("a four-character passphrase was accepted")
	}
	if err := validatePassword("elevenchars"); err == nil {
		t.Error("an eleven-character password was accepted")
	}
	if err := validatePassword("twelvechars!"); err != nil {
		t.Errorf("a twelve-character password was rejected: %v", err)
	}
	if err := validatePassword(strings.Repeat("a", MaxPasswordLength+1)); err == nil {
		t.Error("an unbounded password was accepted")
	}
}

func TestRefreshTokensAreOpaqueAndStoredOnlyAsADigest(t *testing.T) {
	token, digest, err := NewRefreshToken()
	if err != nil {
		t.Fatalf("mint: %v", err)
	}

	// base64url of 32 bytes, unpadded.
	if len(token) != 43 {
		t.Errorf("token is %d characters, want 43 (32 bytes base64url)", len(token))
	}
	if strings.ContainsAny(token, "+/=") {
		t.Errorf("token is not base64url-safe: %q", token)
	}
	if digest == token || strings.Contains(digest, token) {
		t.Error("the stored digest contains the token it is supposed to hide")
	}
	if digest != RefreshDigest(token) {
		t.Error("RefreshDigest does not reproduce the digest the token was issued with")
	}

	second, _, err := NewRefreshToken()
	if err != nil {
		t.Fatalf("mint: %v", err)
	}
	if second == token {
		t.Fatal("two refresh tokens are identical")
	}
}
