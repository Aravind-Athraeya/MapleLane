// Package auth proves that a caller is the same anonymous client that created
// a profile, without ever learning who they are.
//
// # Why there are no passwords here
//
// Maple Lane collects no identity: no name, no email, no phone. A password
// would be the first identifying thing the app ever asked for, and the first
// thing it could leak. So enrolment is a device keypair instead — the client
// generates Ed25519 keys in its secure element, registers the public half, and
// signs a one-shot challenge to get a short-lived token. There is nothing to
// phish and nothing to reset; revoking a device is deleting one column.
//
// # Why it ships switched off
//
// Turning auth on breaks every client at once, and the clients are mid-flight.
// So the middleware is wired through every route now and gated by
// MAPLELANE_AUTH_MODE. The part that matters is that the *authorization*
// checks are not gated: a handler asks "is the subject this driver?" in both
// modes, and in `off` the middleware supplies a subject that satisfies it.
// Flipping the mode later changes no handler. That is the difference between
// auth that ships and auth that quietly rots next to the code it was meant to
// protect.
package auth

import (
	"context"
	"net/http"
	"os"
	"strings"
)

// Mode decides whether a request must prove anything.
type Mode string

const (
	// ModeOff accepts every request and attributes it to whatever driver it
	// claims to act for. The default while the clients catch up.
	ModeOff Mode = "off"
	// ModeRequired rejects any request without a valid token.
	ModeRequired Mode = "required"
)

func (m Mode) Valid() bool { return m == ModeOff || m == ModeRequired }

// ModeFromEnv reads MAPLELANE_AUTH_MODE, defaulting to off.
//
// An unrecognised value is treated as `required` on purpose: a typo in the
// deployment config should fail closed, not silently disable authentication.
func ModeFromEnv() Mode {
	switch value := Mode(strings.TrimSpace(os.Getenv("MAPLELANE_AUTH_MODE"))); {
	case value == "":
		return ModeOff
	case value.Valid():
		return value
	default:
		return ModeRequired
	}
}

type contextKey struct{}

var subjectKey contextKey

// Subject is who the service believes is calling.
type Subject struct {
	// DriverID is the profile this request acts for.
	DriverID string
	// Verified is true when a signature actually proved it. False in `off`
	// mode, where the subject is taken on trust from the request itself.
	Verified bool
}

// WithSubject attaches a subject to a request context.
func WithSubject(ctx context.Context, s Subject) context.Context {
	return context.WithValue(ctx, subjectKey, s)
}

// SubjectFrom returns the caller, and whether one was established at all.
func SubjectFrom(ctx context.Context) (Subject, bool) {
	s, ok := ctx.Value(subjectKey).(Subject)
	return s, ok
}

// MayActAs reports whether the caller is allowed to act for driverID.
//
// This is the function handlers call, and it behaves correctly in both modes:
// in `off` the middleware has already put the claimed driver in the context,
// so the check passes; in `required` the subject came from a verified token,
// so it bites. Handlers never ask which mode is running.
func MayActAs(ctx context.Context, driverID string) bool {
	subject, ok := SubjectFrom(ctx)
	if !ok {
		return false
	}
	if subject.DriverID == "" || driverID == "" {
		return false
	}
	return subject.DriverID == driverID
}

// Forbid writes the standard refusal.
//
// Deliberately 404-shaped in its wording rather than "that is not your
// profile": confirming a driver id exists to somebody who cannot act for it
// is itself a small leak.
func Forbid(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusForbidden)
	_, _ = w.Write([]byte(
		`{"code":"forbidden","message":"That profile is not available to this client."}` + "\n"))
}
