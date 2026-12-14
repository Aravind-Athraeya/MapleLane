package domain

import (
	"strings"
	"testing"
	"time"
)

// The four-way-stop standoff, which is the whole reason this feature exists.

func nearbyWith(sessionID string, vehicle *Vehicle, lane LanePosition, metres float64) NearbyDriver {
	return NearbyDriver{
		SessionID:              sessionID,
		Band:                   BandBuilding,
		LicenceClass:           LicenceG2,
		Vehicle:                vehicle,
		Coordinate:             MountHope,
		Lane:                   lane,
		RelativeDistanceMetres: metres,
	}
}

func TestABroadcastReachesEveryoneButTheSender(t *testing.T) {
	me := nearbyWith("me", nil, LaneCentre, 0)
	them := nearbyWith("them", nil, LaneLeft, 12)
	other := nearbyWith("other", nil, LaneRight, 30)

	signal := Signal{FromID: "me", Kind: SignalAfterYou}
	audience := SignalAudience(signal, []NearbyDriver{me, them, other})

	if len(audience) != 2 {
		t.Fatalf("audience = %d, want 2", len(audience))
	}
	for _, driver := range audience {
		if driver.SessionID == "me" {
			t.Error("the sender heard their own signal read back")
		}
	}
}

func TestAnAddressedSignalReachesOnlyThatDriver(t *testing.T) {
	them := nearbyWith("them", nil, LaneLeft, 12)
	other := nearbyWith("other", nil, LaneRight, 30)

	signal := Signal{FromID: "me", ToID: "them", Kind: SignalAfterYou}
	audience := SignalAudience(signal, []NearbyDriver{them, other})

	if len(audience) != 1 || audience[0].SessionID != "them" {
		t.Errorf("audience = %+v, want just \"them\"", audience)
	}
}

// A signal that arrived two minutes late is worse than silence: the driver
// it was meant for has gone, and whoever receives it acts on a situation
// that no longer exists.
func TestSignalsExpireQuickly(t *testing.T) {
	now := time.Now()
	signal := Signal{SentAt: now, ExpiresAt: now.Add(SignalTTL)}

	if signal.IsExpired(now.Add(SignalTTL / 2)) {
		t.Error("a signal expired inside its window")
	}
	if !signal.IsExpired(now.Add(SignalTTL + time.Second)) {
		t.Error("a signal outlived its window")
	}
	if SignalTTL > time.Minute {
		t.Errorf("SignalTTL is %v — a stale signal is worse than none", SignalTTL)
	}
}

func TestEverySignalHasWordsToSay(t *testing.T) {
	for _, kind := range AllSignalKinds {
		if !kind.Valid() {
			t.Errorf("%q is in the list but not valid", kind)
		}
		if kind.Text() == "" || kind.Text() == string(kind) {
			t.Errorf("%q has no phrasing of its own", kind)
		}
	}
	for _, kind := range []SignalKind{"", "move", "AFTER_YOU", "honk"} {
		if kind.Valid() {
			t.Errorf("%q should not be a valid signal", kind)
		}
	}
}

// Both halves of the standoff exist, or the feature only solves it from one
// side and two polite drivers still sit there.
func TestBothSidesOfTheStandoffCanBeExpressed(t *testing.T) {
	for _, kind := range []SignalKind{SignalAfterYou, SignalGoAhead, SignalWaiting} {
		if !kind.Valid() {
			t.Errorf("%q is needed to resolve a standoff and is missing", kind)
		}
	}
}

func TestASignalIsDescribedByTheCarNotThePerson(t *testing.T) {
	vehicle := Vehicle{Colour: ColourSilver, Body: BodySedan}
	from := nearbyWith("their-session", &vehicle, LaneLeft, 12)

	sentence := DescribeSignal(Signal{Kind: SignalAfterYou}, from)
	if sentence != "the silver sedan says: After you" {
		t.Errorf("sentence = %q", sentence)
	}

	// And the sentence must never carry the handle, which is noise to a
	// driver and a thing worth not repeating.
	if strings.Contains(sentence, "their-session") {
		t.Error("the session handle leaked into something read aloud")
	}
}

func TestADriverWhoSharedNothingIsStillAddressable(t *testing.T) {
	from := nearbyWith("their-session", nil, LaneRight, 8)

	sentence := DescribeSignal(Signal{Kind: SignalThanks}, from)
	if sentence != "the driver on your right says: Thanks" {
		t.Errorf("sentence = %q", sentence)
	}
}

// Range is a junction, not a neighbourhood.
func TestSignalRangeIsAJunction(t *testing.T) {
	if SignalRangeMetres > 200 {
		t.Errorf("range is %vm — beyond sight, which is most of what keeps this civil",
			SignalRangeMetres)
	}
	if SignalRangeMetres < 50 {
		t.Errorf("range is %vm — too short to reach the car opposite at a four-way stop",
			SignalRangeMetres)
	}
}
