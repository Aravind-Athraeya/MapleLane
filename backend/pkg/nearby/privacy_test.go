package nearby

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"maplelane/pkg/domain"
)

// The iOS and Android privacy tests reflect over a type. These go one better
// and serialise it, because the wire format is what a client actually sees —
// a field could be absent from the struct and still reach a client through a
// custom MarshalJSON, an embedded type, or a map.

// forbidden are substrings that must not appear anywhere in a response
// describing somebody other than you.
//
// Note that bare "name" is not on this list: band_display_name and friends are
// legitimate. A bare "name" key is caught by TestNearbyDriverResponseKeysArePinned
// instead, which checks keys exactly rather than by substring.
var forbidden = []string{
	"score", "history", "years_licensed",
	"at_fault", "insurance", "claims",
	"\"name\"", "plate", "licence_number", "license_number",
	"email", "phone", "address", "vehicle",
}

func sampleResponse(t *testing.T) NearbyDriverResponse {
	t.Helper()
	history, err := domain.NewDrivingHistory(25, domain.LicenceG, 0, 0) // a perfect 100
	if err != nil {
		t.Fatal(err)
	}
	driver := domain.Driver{ID: "11111111-1111-1111-1111-111111111111", History: history}
	if driver.Score().Value != 100 {
		t.Fatalf("precondition: score = %d, want 100", driver.Score().Value)
	}
	return NewNearbyDriverResponse(
		driver.AsNearby(domain.MountHope, domain.LaneRight, 34),
	)
}

func TestNearbyDriverResponseCarriesNoScore(t *testing.T) {
	encoded, err := json.Marshal(sampleResponse(t))
	if err != nil {
		t.Fatal(err)
	}

	body := strings.ToLower(string(encoded))
	for _, bad := range forbidden {
		if strings.Contains(body, bad) {
			t.Errorf("the nearby-driver wire format contains %q.\n"+
				"Another driver's record must never cross the wire.\nBody: %s",
				bad, encoded)
		}
	}

	// And the exact number must not appear anywhere, under any key.
	if strings.Contains(body, "100") {
		t.Errorf("the score 100 leaked into the nearby-driver response: %s", encoded)
	}
}

func TestNearbyDriverResponseKeysArePinned(t *testing.T) {
	encoded, err := json.Marshal(sampleResponse(t))
	if err != nil {
		t.Fatal(err)
	}

	var decoded map[string]any
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatal(err)
	}

	// The entire public surface of another driver. Adding to this list is a
	// product decision and should be argued for, not slipped in.
	want := map[string]bool{
		"id":                       true,
		"band":                     true,
		"band_display_name":        true,
		"band_guidance":            true,
		"licence_class":            true,
		"licence_display_name":     true,
		"coordinate":               true,
		"lane":                     true,
		"lane_display_name":        true,
		"relative_distance_metres": true,
		"is_immediate":             true,
		"is_ahead":                 true,
	}

	for key := range decoded {
		if !want[key] {
			t.Errorf("the nearby-driver response gained an unreviewed key %q", key)
		}
	}
	for key := range want {
		if _, ok := decoded[key]; !ok {
			t.Errorf("the nearby-driver response lost the key %q", key)
		}
	}
}

func TestTwoDriversInTheSameBandAreIndistinguishable(t *testing.T) {
	// 62 and 60 are different numbers in the same band. Across the wire they
	// must be the same thing.
	a, err := domain.NewDrivingHistory(4, domain.LicenceG2, 0, 1) // 62
	if err != nil {
		t.Fatal(err)
	}
	b, err := domain.NewDrivingHistory(5, domain.LicenceG2, 0, 3) // 60
	if err != nil {
		t.Fatal(err)
	}

	driverA := domain.Driver{ID: "a", History: a}
	driverB := domain.Driver{ID: "b", History: b}

	if driverA.Score().Value == driverB.Score().Value {
		t.Fatal("test needs two different scores to be meaningful")
	}
	if driverA.Band() != driverB.Band() {
		t.Fatal("test needs both drivers in the same band to be meaningful")
	}

	responseA := NewNearbyDriverResponse(driverA.AsNearby(domain.MountHope, domain.LaneLeft, 10))
	responseB := NewNearbyDriverResponse(driverB.AsNearby(domain.MountHope, domain.LaneLeft, 10))

	// Blank the one field that legitimately differs.
	responseA.ID, responseB.ID = "", ""

	if !reflect.DeepEqual(responseA, responseB) {
		t.Errorf("two drivers in the same band are distinguishable on the wire:\n"+
			"  a = %+v\n  b = %+v", responseA, responseB)
	}
}

func TestStoreHasNoMethodReturningAFullDriver(t *testing.T) {
	// A method on this store that returned a domain.Driver would be a method
	// somebody could wire to a handler by mistake. There must not be one.
	storeType := reflect.TypeOf(&Store{})
	driverType := reflect.TypeOf(domain.Driver{})

	for i := 0; i < storeType.NumMethod(); i++ {
		method := storeType.Method(i)
		signature := method.Type
		for out := 0; out < signature.NumOut(); out++ {
			returned := signature.Out(out)
			// Unwrap slices and pointers.
			for returned.Kind() == reflect.Slice || returned.Kind() == reflect.Ptr {
				returned = returned.Elem()
			}
			if returned == driverType {
				t.Errorf("nearby.Store.%s returns a domain.Driver. "+
					"This package must only ever produce NearbyDriver.", method.Name)
			}
		}
	}
}
