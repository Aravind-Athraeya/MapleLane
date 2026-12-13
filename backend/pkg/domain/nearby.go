package domain

import (
	"math"
	"sort"
)

// LanePosition is a lane relative to your own, not an absolute carriageway
// position.
type LanePosition string

const (
	LaneLeft   LanePosition = "left"
	LaneCentre LanePosition = "centre"
	LaneRight  LanePosition = "right"
)

var AllLanes = []LanePosition{LaneLeft, LaneCentre, LaneRight}

func (l LanePosition) Valid() bool {
	switch l {
	case LaneLeft, LaneCentre, LaneRight:
		return true
	}
	return false
}

func (l LanePosition) DisplayName() string {
	switch l {
	case LaneLeft:
		return "Left"
	case LaneCentre:
		return "Your lane"
	case LaneRight:
		return "Right"
	}
	return string(l)
}

// ImmediateThresholdMetres is how close another driver has to be to matter for
// a lane decision.
const ImmediateThresholdMetres = 60.0

// NearbyDriver is another Maple Lane driver on the road around you.
//
// This type is the privacy model, written as code — and on this service it is
// the privacy model written as a wire format. It carries a band and a licence
// class and **no score**, so another driver's exact number does not merely go
// unrendered: it never leaves this process.
//
// On iOS and Android the same guarantee was enforced by the type system, which
// was only ever as strong as the client build. Here it is enforced at the
// boundary, which is stronger: a malicious or modified client cannot ask for
// what the handler does not serialise.
//
// As of v0.4.0 the ID is a per-drive pseudonym rather than the driver's
// permanent UUID. A stable opaque identifier was itself a tracking vector:
// a follower never needed to know who you were, only that today's car was
// yesterday's car. Encrypting the old id would not have helped, because
// deterministic ciphertext is just as stable as its input.
//
// If a future change adds a Score field — or puts DriverID back — that change
// is the bug.
type NearbyDriver struct {
	// SessionID is the pseudonym: stable within one drive, unlinkable across
	// drives. This is what goes on the wire as "id".
	SessionID    string
	Band         ExperienceBand
	LicenceClass LicenceClass
	// Vehicle is the opt-in descriptor for this drive, or nil.
	Vehicle                *Vehicle
	Coordinate             Coordinate
	Lane                   LanePosition
	RelativeDistanceMetres float64 // Metres ahead of you. Negative means behind.
}

// Describe is how this driver is referred to out loud: "the silver sedan", or
// "the driver on your left" when they shared no descriptor.
func (d NearbyDriver) Describe() string {
	return DescribeOrPosition(d.Vehicle, d.Lane, d.IsAhead())
}

func (d NearbyDriver) IsAhead() bool { return d.RelativeDistanceMetres > 0 }

func (d NearbyDriver) IsImmediate() bool {
	return math.Abs(d.RelativeDistanceMetres) <= ImmediateThresholdMetres
}

// SortNearbyByProximity puts the nearest first, so the map and Drive mode
// agree on what matters most. Ported from FetchNearbyDriversUseCase.
func SortNearbyByProximity(drivers []NearbyDriver) {
	sort.SliceStable(drivers, func(i, j int) bool {
		return math.Abs(drivers[i].RelativeDistanceMetres) <
			math.Abs(drivers[j].RelativeDistanceMetres)
	})
}
