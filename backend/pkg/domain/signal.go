package domain

import "time"

// What one driver can say to another at a junction.
//
// Tapping a phrase, not holding a microphone. Live voice broadcast to
// strangers you are in a traffic dispute with is an abuse channel and a
// distraction at the worst possible moment; a fixed list of intents is
// neither, works with the screen locked, can be read aloud, and covers the
// case this feature exists for — two cars at a four-way stop, both waiting,
// communicating by headlight flash and guesswork.
//
// Live voice is still possible, but only on a channel both drivers accept,
// and it goes phone to phone rather than through this service.

// SignalKind is one of the things a driver can say.
type SignalKind string

const (
	// SignalAfterYou yields right of way. The common case.
	SignalAfterYou SignalKind = "after_you"
	// SignalGoAhead is the same thing said the other way, for when both
	// drivers are waving each other on and neither will move.
	SignalGoAhead SignalKind = "go_ahead"
	SignalThanks  SignalKind = "thanks"
	SignalSorry   SignalKind = "sorry"
	// SignalWaiting says "I am not moving yet", which is what resolves the
	// standoff when both sides have offered to yield.
	SignalWaiting SignalKind = "waiting"
	// SignalHazard warns about something ahead. The only one that is about
	// the road rather than about the two of you.
	SignalHazard SignalKind = "hazard_ahead"
)

var AllSignalKinds = []SignalKind{
	SignalAfterYou, SignalGoAhead, SignalThanks,
	SignalSorry, SignalWaiting, SignalHazard,
}

func (k SignalKind) Valid() bool {
	for _, candidate := range AllSignalKinds {
		if candidate == k {
			return true
		}
	}
	return false
}

// Text is what the receiving driver sees and hears.
//
// Phrased here so all three clients say the same words, and so the wording
// can be corrected without an app release — which matters more than usual
// for a message read aloud to somebody who is driving.
func (k SignalKind) Text() string {
	switch k {
	case SignalAfterYou:
		return "After you"
	case SignalGoAhead:
		return "Go ahead"
	case SignalThanks:
		return "Thanks"
	case SignalSorry:
		return "Sorry"
	case SignalWaiting:
		return "I'm waiting"
	case SignalHazard:
		return "Hazard ahead"
	}
	return string(k)
}

// SignalRangeMetres is how far a signal carries.
//
// A junction, not a neighbourhood. Wide enough to reach the car opposite you
// at a four-way stop or two back in a queue; narrow enough that you are
// speaking to people who can see you, which is most of what keeps this civil.
const SignalRangeMetres = 150.0

// SignalTTL is how long a signal stays deliverable.
//
// Short, because a signal is about this moment at this junction. One that
// arrived two minutes late would be worse than silence: the driver it was
// meant for has gone, and whoever receives it acts on a situation that no
// longer exists.
const SignalTTL = 30 * time.Second

// Signal is one thing said, once.
//
// Both ends are session pseudonyms. A signal therefore cannot be traced to a
// person, and the record of it dies with the drive.
type Signal struct {
	ID     string
	FromID string
	// ToID addresses one driver. Empty means everyone in range.
	ToID      string
	Kind      SignalKind
	SentAt    time.Time
	ExpiresAt time.Time
}

func (s Signal) IsBroadcast() bool { return s.ToID == "" }

func (s Signal) IsExpired(now time.Time) bool { return !now.Before(s.ExpiresAt) }

// SignalAudience decides who hears a signal.
//
// Addressed signals reach one driver; broadcasts reach everyone in range. In
// both cases the sender is excluded — hearing your own signal read back
// would be confusing at exactly the wrong moment.
func SignalAudience(signal Signal, nearby []NearbyDriver) []NearbyDriver {
	audience := make([]NearbyDriver, 0, len(nearby))

	for _, driver := range nearby {
		if driver.SessionID == signal.FromID {
			continue
		}
		if !signal.IsBroadcast() && driver.SessionID != signal.ToID {
			continue
		}
		audience = append(audience, driver)
	}
	return audience
}

// DescribeSignal is the sentence a driver hears.
//
// "The silver sedan says: after you" — the descriptor and the phrase, built
// in one place so the apps render rather than compose. A driver who shared
// no descriptor is still referable by position.
func DescribeSignal(signal Signal, from NearbyDriver) string {
	return from.Describe() + " says: " + signal.Kind.Text()
}
