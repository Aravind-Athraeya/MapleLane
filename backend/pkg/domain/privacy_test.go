package domain

import (
	"reflect"
	"strings"
	"testing"
)

// Mirrors PrivacyModelTests.swift and PrivacyModelTest.kt.
//
// The product rests on one promise: you never learn another driver's exact
// score. A comment saying so would be worth nothing, so these tests reflect
// over the types and fail if a forbidden field ever appears. That is a mistake
// which would otherwise sail through review, because it would look like a
// harmless convenience.

// forbiddenOnNearby are the field names that must never exist on a type
// describing somebody other than you.
var forbiddenOnNearby = []string{
	"score", "roadscore", "value",
	// A durable identifier is a tracking vector even when nobody can decode
	// it: a follower never needs to know who you are, only that today's car
	// is yesterday's car. The public id must be the per-drive pseudonym.
	"driverid", "id",
	"history", "drivinghistory",
	"yearslicensed", "atfaultcollisions", "insuranceclaims",
	"name", "plate", "licencenumber", "licensenumber",
	"email", "phone", "address",
}

// identifyingOnProfile are fields that must never appear on the stored
// profile, vehicle included.
//
// "vehicle" is deliberately on this list and NOT on forbiddenOnNearby. A
// descriptor attached to one drive and discarded with it is a different thing
// from one attached to a person: the first helps a stranger point at a car at
// a junction, the second is a durable identifier. The split is the whole
// design, so the two lists differ on exactly this word.
var identifyingOnProfile = []string{
	"name", "plate", "licencenumber", "licensenumber",
	"email", "phone", "address", "vehicle", "dateofbirth", "postalcode",
}

func fieldNames(t reflect.Type) []string {
	var names []string
	for i := 0; i < t.NumField(); i++ {
		names = append(names, t.Field(i).Name)
	}
	return names
}

func TestNearbyDriverExposesNoScore(t *testing.T) {
	typ := reflect.TypeOf(NearbyDriver{})
	for _, name := range fieldNames(typ) {
		lower := strings.ToLower(name)
		for _, forbidden := range forbiddenOnNearby {
			if lower == forbidden {
				t.Errorf("NearbyDriver gained a %q field. "+
					"That field is the bug: another driver's record must never "+
					"cross the wire.", name)
			}
		}
	}
}

func TestNearbyDriverExposesNoIdentifyingDetail(t *testing.T) {
	// The whole public surface, pinned. Adding to this list is a product
	// decision and should be argued for, not slipped in.
	want := map[string]bool{
		"SessionID":              true,
		"Band":                   true,
		"LicenceClass":           true,
		"Vehicle":                true,
		"Coordinate":             true,
		"Lane":                   true,
		"RelativeDistanceMetres": true,
	}

	got := fieldNames(reflect.TypeOf(NearbyDriver{}))
	if len(got) != len(want) {
		t.Errorf("NearbyDriver has %d fields %v, want exactly %d",
			len(got), got, len(want))
	}
	for _, name := range got {
		if !want[name] {
			t.Errorf("NearbyDriver gained an unreviewed field %q", name)
		}
	}
}

func TestTheOnlyPublicSignalIsTheBandAndLicenceClass(t *testing.T) {
	// A driver with a very specific score must be indistinguishable, on the
	// public surface, from anyone else in the same band.
	precise, err := NewDrivingHistory(4, LicenceG2, 0, 1) // 62
	if err != nil {
		t.Fatal(err)
	}
	other, err := NewDrivingHistory(5, LicenceG2, 0, 3) // 60
	if err != nil {
		t.Fatal(err)
	}

	a := Driver{ID: "a", History: precise}
	b := Driver{ID: "b", History: other}

	if a.Score().Value == b.Score().Value {
		t.Fatal("test needs two different scores to be meaningful")
	}

	nearbyA := a.AsNearby(DriveSession{ID: "s-a"}, MountHope, LaneLeft, 10)
	nearbyB := b.AsNearby(DriveSession{ID: "s-b"}, MountHope, LaneLeft, 10)

	if nearbyA.Band != nearbyB.Band {
		t.Fatal("test needs both drivers in the same band to be meaningful")
	}

	// Same band, same licence class: nothing distinguishes a 62 from a 60.
	if nearbyA.Band != nearbyB.Band || nearbyA.LicenceClass != nearbyB.LicenceClass {
		t.Error("two drivers in the same band leak a difference through the public surface")
	}
}

func TestDrivingHistoryCollectsNothingIdentifying(t *testing.T) {
	for _, field := range fieldNames(reflect.TypeOf(DrivingHistory{})) {
		lower := strings.ToLower(field)
		for _, bad := range identifyingOnProfile {
			if lower == bad {
				t.Errorf("DrivingHistory gained a %q field. The app cannot leak "+
					"what it never collects, so it must not start collecting this.", field)
			}
		}
	}
}

func TestAsNearbyIsTheOnlyNarrowingAndItDropsTheScore(t *testing.T) {
	history, err := NewDrivingHistory(25, LicenceG, 0, 0) // a perfect 100
	if err != nil {
		t.Fatal(err)
	}
	driver := Driver{ID: "driver-1", History: history}

	if driver.Score().Value != 100 {
		t.Fatalf("precondition: score = %d, want 100", driver.Score().Value)
	}

	nearby := driver.AsNearby(DriveSession{ID: "session-1"}, MountHope, LaneCentre, 0)

	// The band survives; the number does not.
	if nearby.Band != BandSeasoned {
		t.Errorf("band = %q, want seasoned", nearby.Band)
	}

	// There is no field to read the 100 back out of. Proven structurally by
	// the two tests above; asserted here as intent.
	if reflect.TypeOf(nearby).NumField() != 7 {
		t.Error("the shape of the public surface changed; re-review the privacy model")
	}

	// And the identity that came out is the pseudonym, not the driver.
	if nearby.SessionID != "session-1" {
		t.Errorf("session id = %q, want the pseudonym", nearby.SessionID)
	}
	if nearby.SessionID == driver.ID {
		t.Error("the public id is the driver's permanent id")
	}
}

// The test that would have caught the leak this release fixes.
//
// AsNearby must take its identity from the session it is handed and never
// from the driver, so that two drives by the same person produce two
// unlinkable handles.
func TestTheSameDriverIsUnlinkableAcrossDrives(t *testing.T) {
	history, err := NewDrivingHistory(4, LicenceG2, 0, 1)
	if err != nil {
		t.Fatal(err)
	}
	driver := Driver{ID: "the-same-person", History: history}

	monday := driver.AsNearby(DriveSession{ID: "monday-session"}, MountHope, LaneLeft, 10)
	tuesday := driver.AsNearby(DriveSession{ID: "tuesday-session"}, MountHope, LaneLeft, 10)

	if monday.SessionID == tuesday.SessionID {
		t.Error("two drives produced the same handle; the driver is trackable across days")
	}
	for _, seen := range []string{monday.SessionID, tuesday.SessionID} {
		if seen == driver.ID {
			t.Errorf("a drive exposed the permanent driver id %q", seen)
		}
	}

	// Everything else about them is identical, which is the point: the band
	// is the whole public signal and it does not single anyone out.
	if monday.Band != tuesday.Band || monday.LicenceClass != tuesday.LicenceClass {
		t.Error("the same driver looked different on two drives")
	}
}

// The vehicle descriptor is allowed on a drive and forbidden on a profile.
//
// If somebody ever moves it onto Driver or DrivingHistory to save a round
// trip, this fails — and that convenience is exactly the mistake, because a
// descriptor that outlives the drive is a durable identifier again.
func TestTheVehicleDescriptorNeverReachesTheProfile(t *testing.T) {
	for _, typ := range []reflect.Type{
		reflect.TypeOf(Driver{}),
		reflect.TypeOf(DrivingHistory{}),
	} {
		for _, field := range fieldNames(typ) {
			if strings.Contains(strings.ToLower(field), "vehicle") {
				t.Errorf("%s gained a %q field. A vehicle belongs to a drive, "+
					"not to a person: on a profile it is a durable identifier.",
					typ.Name(), field)
			}
		}
	}

	// And it is colour plus body only. A make would be distinctive enough,
	// for an unusual car, to identify someone all on its own.
	want := map[string]bool{"Colour": true, "Body": true}
	got := fieldNames(reflect.TypeOf(Vehicle{}))
	if len(got) != len(want) {
		t.Errorf("Vehicle has fields %v, want exactly colour and body", got)
	}
	for _, field := range got {
		if !want[field] {
			t.Errorf("Vehicle gained a %q field; colour and body are the agreed surface", field)
		}
	}
}
