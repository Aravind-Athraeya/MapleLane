package domain

import (
	"math"
	"testing"
)

// Mirrors CoordinateTests.swift and CoordinateTest.kt. The three
// implementations must agree, or the map will label a hotspot as 420m away
// that Drive mode has already decided is out of range.

func TestDistanceToItselfIsZero(t *testing.T) {
	if got := MountHope.DistanceTo(MountHope); got != 0 {
		t.Errorf("distance = %v, want 0", got)
	}
}

func TestOneDegreeOfLatitudeIsRoughly111Kilometres(t *testing.T) {
	a := Coordinate{Latitude: 43.0, Longitude: -79.0}
	b := Coordinate{Latitude: 44.0, Longitude: -79.0}

	if got := a.DistanceTo(b); math.Abs(got-111_000) > 2_000 {
		t.Errorf("distance = %v, want roughly 111000", got)
	}
}

func TestDistanceIsSymmetric(t *testing.T) {
	a := MountHope
	b := Coordinate{Latitude: 43.2086, Longitude: -79.8850}

	if math.Abs(a.DistanceTo(b)-b.DistanceTo(a)) > 0.001 {
		t.Error("distance is not symmetric")
	}
}

// The worked value the Swift and Kotlin suites also pin.
func TestMountHopeToUpperJamesAndRymal(t *testing.T) {
	hotspot := Coordinate{Latitude: 43.2086, Longitude: -79.8850}

	if got := MountHope.DistanceTo(hotspot); math.Abs(got-6_598) > 5 {
		t.Errorf("distance = %v, want roughly 6598", got)
	}
}
