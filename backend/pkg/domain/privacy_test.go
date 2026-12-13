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
	"history", "drivinghistory",
	"yearslicensed", "atfaultcollisions", "insuranceclaims",
	"name", "plate", "licencenumber", "licensenumber",
	"email", "phone", "vehicle", "address",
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
		"ID":                     true,
		"Band":                   true,
		"LicenceClass":           true,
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

	nearbyA := a.AsNearby(MountHope, LaneLeft, 10)
	nearbyB := b.AsNearby(MountHope, LaneLeft, 10)

	if nearbyA.Band != nearbyB.Band {
		t.Fatal("test needs both drivers in the same band to be meaningful")
	}

	// Same band, same licence class: nothing distinguishes a 62 from a 60.
	if nearbyA.Band != nearbyB.Band || nearbyA.LicenceClass != nearbyB.LicenceClass {
		t.Error("two drivers in the same band leak a difference through the public surface")
	}
}

func TestDrivingHistoryCollectsNothingIdentifying(t *testing.T) {
	identifying := []string{
		"name", "plate", "licencenumber", "licensenumber",
		"email", "phone", "address", "vehicle", "dateofbirth", "postalcode",
	}

	for _, field := range fieldNames(reflect.TypeOf(DrivingHistory{})) {
		lower := strings.ToLower(field)
		for _, bad := range identifying {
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

	nearby := driver.AsNearby(MountHope, LaneCentre, 0)

	// The band survives; the number does not.
	if nearby.Band != BandSeasoned {
		t.Errorf("band = %q, want seasoned", nearby.Band)
	}

	// There is no field to read the 100 back out of. Proven structurally by
	// the two tests above; asserted here as intent.
	if reflect.TypeOf(nearby).NumField() != 6 {
		t.Error("the shape of the public surface changed; re-review the privacy model")
	}
}
