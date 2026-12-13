package domain

import "time"

// Driver is you.
//
// The only type in this service where a road score and a full driving history
// sit together. Everyone else is a NearbyDriver, which deliberately carries
// neither — and the handler that serves other drivers can only serve that type.
type Driver struct {
	ID       string
	History  DrivingHistory
	JoinedAt time.Time
}

// Score is derived, never stored. There is no way for a score to drift out of
// sync with the history it came from, and no migration to run when the
// weighting changes.
func (d Driver) Score() RoadScore { return NewRoadScore(d.History) }

func (d Driver) Band() ExperienceBand { return d.Score().Band }

func (d Driver) Contributions() []Contribution { return Contributions(d.History) }

// Updating returns a new value with the same identity — you are the same
// driver after a birthday.
func (d Driver) Updating(history DrivingHistory) Driver {
	return Driver{ID: d.ID, History: history, JoinedAt: d.JoinedAt}
}

// AsNearby projects a driver down to what everyone else is allowed to see.
//
// This is the narrowing that makes the privacy promise true. It is the only
// supported way to turn a Driver into a NearbyDriver, so the band is always
// derived from the real history and the score is always left behind.
//
// It takes the session deliberately: the identity on the result comes from
// the pseudonym, never from d.ID. Passing the session rather than reading the
// driver's own id is what makes "the permanent id cannot reach the wire" a
// property of the signature instead of a thing to remember.
func (d Driver) AsNearby(
	session DriveSession,
	coordinate Coordinate,
	lane LanePosition,
	relativeDistanceMetres float64,
) NearbyDriver {
	return NearbyDriver{
		SessionID:              session.ID,
		Band:                   d.Band(),
		LicenceClass:           d.History.LicenceClass,
		Vehicle:                session.Vehicle,
		Coordinate:             coordinate,
		Lane:                   lane,
		RelativeDistanceMetres: relativeDistanceMetres,
	}
}
