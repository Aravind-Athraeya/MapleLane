package domain

import "time"

// DriveSession is one drive, and the only identity other drivers ever see.
//
// ID is a pseudonym: stable for the length of an encounter, so a car can be
// addressed at a junction, and unlinkable across drives, so the same car
// cannot be recognised tomorrow. DriverID is the permanent identity and never
// leaves this process — there is no projection in this package that puts it
// on a wire, and `driver_positions` no longer has a column for it.
type DriveSession struct {
	ID        string
	DriverID  string
	StartedAt time.Time
	ExpiresAt time.Time
	// Vehicle is the opt-in descriptor for this drive only. Nil when the
	// driver chose to share nothing.
	Vehicle *Vehicle
}

// DefaultSessionLength is how long a drive is assumed to last before the
// pseudonym is retired on its own.
//
// Long enough for a commute, short enough that a forgotten session stops
// broadcasting on the same day. Ending a drive explicitly is the normal path;
// this is the backstop for an app that was killed mid-journey.
const DefaultSessionLength = 4 * time.Hour

// PositionTTL is how long a broadcast position stays current.
//
// "Only while moving" means a stale position is not a position. Two minutes
// is several times the broadcast interval, so a brief tunnel does not drop
// you off the map, and far shorter than a parked car would sit.
const PositionTTL = 2 * time.Minute

func (s DriveSession) IsExpired(now time.Time) bool {
	return !now.Before(s.ExpiresAt)
}

// Position is a driver's live place in traffic, tied to a session rather than
// to a person.
type Position struct {
	SessionID              string
	Coordinate             Coordinate
	Lane                   LanePosition
	RelativeDistanceMetres float64
	BroadcastAt            time.Time
	ExpiresAt              time.Time
}
