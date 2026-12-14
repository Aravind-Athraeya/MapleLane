package domain

import (
	"testing"
	"time"
)

// The feature Google Maps cannot do: scoring a route against when you will
// actually be on it.

func hotspotAt(name string, lat, lon float64, total int, peakHour int) CollisionHotspot {
	hours := make([]int, 24)
	hours[peakHour] = total / 2
	hours[(peakHour+1)%24] = total - total/2
	return CollisionHotspot{
		Name:             name,
		Coordinate:       Coordinate{Latitude: lat, Longitude: lon},
		YearsOfData:      3,
		TotalCollisions:  total,
		CollisionsByHour: hours,
	}
}

func straightRoute(summary string, from, to Coordinate, distance float64, duration time.Duration) Route {
	// Three steps so closest-approach has intermediate points to work with.
	mid := Coordinate{
		Latitude:  (from.Latitude + to.Latitude) / 2,
		Longitude: (from.Longitude + to.Longitude) / 2,
	}
	quarter := Coordinate{
		Latitude:  (from.Latitude + mid.Latitude) / 2,
		Longitude: (from.Longitude + mid.Longitude) / 2,
	}

	return Route{
		Summary:  summary,
		Distance: distance,
		Duration: duration,
		Steps: []RouteStep{
			{Instruction: "Head north", Distance: distance / 4, Start: from, End: quarter},
			{Instruction: "Continue", Distance: distance / 4, Start: quarter, End: mid},
			{Instruction: "Continue", Distance: distance / 2, Start: mid, End: to},
		},
	}
}

func TestAHotspotOnTheRouteIsFound(t *testing.T) {
	from := MountHope
	to := Coordinate{Latitude: 43.2566, Longitude: -79.9242}
	route := straightRoute("via Upper James", from, to, 11_000, 20*time.Minute)

	// Sitting on the midpoint of the route.
	onPath := hotspotAt("Midway Junction", 43.2066, -79.9242, 48, 16)
	// Twenty kilometres east, nowhere near it.
	offPath := hotspotAt("Somewhere Else", 43.2066, -79.6000, 48, 16)

	scored := ScoreRoutes([]Route{route},
		[]CollisionHotspot{onPath, offPath}, time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC))

	if len(scored) != 1 {
		t.Fatalf("got %d routes", len(scored))
	}
	if len(scored[0].Hazards) != 1 {
		t.Fatalf("got %d hazards, want just the one on the path: %+v",
			len(scored[0].Hazards), scored[0].Hazards)
	}
	if scored[0].Hazards[0].Hotspot.Name != "Midway Junction" {
		t.Errorf("found %q", scored[0].Hazards[0].Hotspot.Name)
	}
}

// The whole claim of the feature: the same junction is a different
// proposition at 09:00 and at 16:30.
func TestArrivingInsideThePeakWindowIsFlagged(t *testing.T) {
	from := MountHope
	to := Coordinate{Latitude: 43.2566, Longitude: -79.9242}
	route := straightRoute("via Upper James", from, to, 11_000, 20*time.Minute)
	// Worst between 16:00 and 18:00.
	hotspot := hotspotAt("Upper James & Rymal", 43.2066, -79.9242, 48, 16)

	morning := ScoreRoutes([]Route{route}, []CollisionHotspot{hotspot},
		time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC))
	if morning[0].Hazards[0].InPeakWindow {
		t.Error("a 09:00 departure was flagged as arriving in the 16:00-18:00 peak")
	}

	afternoon := ScoreRoutes([]Route{route}, []CollisionHotspot{hotspot},
		time.Date(2026, 12, 13, 16, 5, 0, 0, time.UTC))
	if !afternoon[0].Hazards[0].InPeakWindow {
		t.Error("a 16:05 departure was not flagged, though it arrives inside the peak")
	}

	// And the risk score reflects it, or the flag is decorative.
	if afternoon[0].RiskScore() <= morning[0].RiskScore() {
		t.Errorf("afternoon risk %d is not above morning %d",
			afternoon[0].RiskScore(), morning[0].RiskScore())
	}
}

// Arrival is estimated from how far along the route a hazard sits, not from
// the departure time, or everything would be flagged by the departure hour.
func TestArrivalIsEstimatedFromPositionAlongTheRoute(t *testing.T) {
	from := MountHope
	to := Coordinate{Latitude: 43.4566, Longitude: -79.9242}
	// Two hours of driving, so the far end is well into the next hour.
	route := straightRoute("the long way", from, to, 120_000, 2*time.Hour)

	near := hotspotAt("Near the start", 43.1816, -79.9242, 20, 0)
	far := hotspotAt("Near the end", 43.4316, -79.9242, 20, 0)

	departAt := time.Date(2026, 12, 13, 14, 0, 0, 0, time.UTC)
	scored := ScoreRoutes([]Route{route}, []CollisionHotspot{near, far}, departAt)

	if len(scored[0].Hazards) != 2 {
		t.Fatalf("got %d hazards, want 2", len(scored[0].Hazards))
	}

	first, second := scored[0].Hazards[0], scored[0].Hazards[1]
	if !first.ArrivalAt.Before(second.ArrivalAt) {
		t.Errorf("arrival times are not ordered along the route: %v then %v",
			first.ArrivalAt, second.ArrivalAt)
	}
	if second.ArrivalAt.Sub(first.ArrivalAt) < 30*time.Minute {
		t.Errorf("two hazards an hour of driving apart were estimated %v apart",
			second.ArrivalAt.Sub(first.ArrivalAt))
	}
}

func TestHazardsComeBackInTheOrderYouMeetThem(t *testing.T) {
	from := MountHope
	to := Coordinate{Latitude: 43.3566, Longitude: -79.9242}
	route := straightRoute("north", from, to, 50_000, time.Hour)

	far := hotspotAt("Far", 43.3300, -79.9242, 20, 8)
	near := hotspotAt("Near", 43.1800, -79.9242, 20, 8)
	middle := hotspotAt("Middle", 43.2566, -79.9242, 20, 8)

	scored := ScoreRoutes([]Route{route},
		[]CollisionHotspot{far, near, middle}, time.Now())

	var names []string
	for _, hazard := range scored[0].Hazards {
		names = append(names, hazard.Hotspot.Name)
	}
	if len(names) != 3 || names[0] != "Near" || names[2] != "Far" {
		t.Errorf("order = %v, want Near, Middle, Far", names)
	}
}

// The quieter route should be visible rather than buried, even when slower.
func TestRoutesSortLeastRiskyFirst(t *testing.T) {
	from := MountHope
	to := Coordinate{Latitude: 43.2566, Longitude: -79.9242}

	direct := straightRoute("via Upper James", from, to, 11_000, 20*time.Minute)
	// A different corridor, far enough east to miss the hotspot.
	detourTo := Coordinate{Latitude: 43.2566, Longitude: -79.8000}
	detour := straightRoute("via Upper Wentworth",
		Coordinate{Latitude: 43.1566, Longitude: -79.8000}, detourTo, 14_000, 26*time.Minute)

	hotspot := hotspotAt("Upper James & Rymal", 43.2066, -79.9242, 60, 16)

	scored := ScoreRoutes([]Route{direct, detour},
		[]CollisionHotspot{hotspot}, time.Date(2026, 12, 13, 16, 0, 0, 0, time.UTC))
	SortRoutesBySafety(scored)

	if scored[0].Summary != "via Upper Wentworth" {
		t.Errorf("first route = %q, want the one that misses the hotspot", scored[0].Summary)
	}
	if scored[0].RiskScore() >= scored[1].RiskScore() {
		t.Errorf("risk scores not ordered: %d then %d",
			scored[0].RiskScore(), scored[1].RiskScore())
	}
}

// Equal risk should fall back to the faster route — safety first, but not at
// the cost of recommending a pointless detour.
func TestEqualRiskPrefersTheFasterRoute(t *testing.T) {
	from := MountHope
	to := Coordinate{Latitude: 43.2566, Longitude: -79.9242}

	slow := straightRoute("the scenic way", from, to, 20_000, 40*time.Minute)
	fast := straightRoute("the quick way", from, to, 11_000, 20*time.Minute)

	scored := ScoreRoutes([]Route{slow, fast}, nil, time.Now())
	SortRoutesBySafety(scored)

	if scored[0].Summary != "the quick way" {
		t.Errorf("with no hazards either way, first = %q, want the faster", scored[0].Summary)
	}
}

func TestHighSeverityAndPeakCountsAreReported(t *testing.T) {
	from := MountHope
	to := Coordinate{Latitude: 43.2566, Longitude: -79.9242}
	route := straightRoute("north", from, to, 11_000, 20*time.Minute)

	// 60 over 3 years = 20/yr, high. Peak 16:00-18:00.
	high := hotspotAt("Bad Junction", 43.2066, -79.9242, 60, 16)
	// 9 over 3 years = 3/yr, low. Peak 03:00-05:00, nowhere near arrival.
	low := hotspotAt("Quiet Corner", 43.1800, -79.9242, 9, 3)

	scored := ScoreRoutes([]Route{route}, []CollisionHotspot{high, low},
		time.Date(2026, 12, 13, 16, 0, 0, 0, time.UTC))

	if got := scored[0].HighSeverityCount(); got != 1 {
		t.Errorf("high severity count = %d, want 1", got)
	}
	if got := scored[0].PeakWindowCount(); got != 1 {
		t.Errorf("peak window count = %d, want 1", got)
	}
}

// Some junctions are genuinely worst across midnight.
func TestAPeakWindowThatWrapsMidnightIsHandled(t *testing.T) {
	hours := make([]int, 24)
	hours[23] = 9
	hours[0] = 8
	hotspot := CollisionHotspot{
		YearsOfData: 1, TotalCollisions: 17, CollisionsByHour: hours,
	}

	if window, ok := hotspot.PeakWindow(); !ok || window.StartHour != 23 {
		t.Fatalf("precondition: window = %+v", window)
	}

	for _, hour := range []int{23, 0} {
		at := time.Date(2026, 12, 13, hour, 30, 0, 0, time.UTC)
		if !arrivesInPeak(hotspot, at) {
			t.Errorf("%02d:30 should be inside a 23:00-01:00 window", hour)
		}
	}
	for _, hour := range []int{1, 12, 22} {
		at := time.Date(2026, 12, 13, hour, 30, 0, 0, time.UTC)
		if arrivesInPeak(hotspot, at) {
			t.Errorf("%02d:30 should be outside a 23:00-01:00 window", hour)
		}
	}
}

func TestARouteWithNoStepsIsScoredHarmlessly(t *testing.T) {
	scored := ScoreRoutes(
		[]Route{{Summary: "empty", Distance: 1000, Duration: time.Minute}},
		[]CollisionHotspot{hotspotAt("Anywhere", 43.2, -79.9, 48, 16)},
		time.Now(),
	)

	if len(scored) != 1 {
		t.Fatalf("got %d routes", len(scored))
	}
	if len(scored[0].Hazards) != 0 {
		t.Errorf("a route with no steps reported %d hazards", len(scored[0].Hazards))
	}
	if scored[0].RiskScore() != 0 {
		t.Errorf("risk = %d, want 0", scored[0].RiskScore())
	}
}

// A hotspot in the middle of a long instruction must be found.
//
// This is the bug live Google routing exposed. "Turn left onto Upper James
// St" stood for 7.5 km of road that bends; matching against the straight
// line between that step's two ends passed 291 m from a junction the car
// actually drives through, so the driver was told the route was clear.
//
// The fix is to match against the polyline — the road itself — so the two
// routes below differ by which road they are on, not by how Google chose to
// chunk the instructions.
func TestAHotspotMidwayThroughALongStepIsFound(t *testing.T) {
	// A road that bends: south-north, bowing east in the middle. The
	// junction sits on the bend, 300 m off the straight line between ends.
	bend := []Coordinate{
		{Latitude: 43.200, Longitude: -79.890},
		{Latitude: 43.215, Longitude: -79.8865},
		{Latitude: 43.230, Longitude: -79.890},
	}
	junction := CollisionHotspot{
		ID: "mohawk", Name: "Upper James St & Mohawk Rd",
		Coordinate:       Coordinate{Latitude: 43.215, Longitude: -79.8865},
		YearsOfData:      3,
		TotalCollisions:  40,
		CollisionsByHour: make([]int, 24),
	}

	// One instruction for the whole bend, which is what Google returns.
	route := Route{
		Distance: 3400,
		Duration: 5 * time.Minute,
		Polyline: encodeForTest(bend),
		Steps: []RouteStep{{
			Instruction: "Turn left onto Upper James St",
			Distance:    3400,
			Start:       bend[0],
			End:         bend[len(bend)-1],
		}},
	}

	scored := ScoreRoutes([]Route{route}, []CollisionHotspot{junction}, time.Now())
	if len(scored[0].Hazards) != 1 {
		t.Fatalf("hazards = %d, want 1 — the junction is on this road",
			len(scored[0].Hazards))
	}

	// And the fallback, for a provider with no geometry, still misses it —
	// stated rather than hidden, so the limit is visible.
	route.Polyline = ""
	scored = ScoreRoutes([]Route{route}, []CollisionHotspot{junction}, time.Now())
	if len(scored[0].Hazards) != 0 {
		t.Error("with no polyline this is expected to miss; if it now passes, " +
			"the straight-line fallback has changed and this test should be revisited")
	}
}

// The other half of the same bug: a route that does not pass a junction
// must not be warned about it.
func TestAParallelRoadIsNotWarnedAboutTheOtherRoadsJunction(t *testing.T) {
	// Two straight roads 400 m apart. The junction is on the eastern one.
	east := []Coordinate{{Latitude: 43.200, Longitude: -79.8865}, {Latitude: 43.230, Longitude: -79.8865}}
	west := []Coordinate{{Latitude: 43.200, Longitude: -79.8915}, {Latitude: 43.230, Longitude: -79.8915}}

	junction := CollisionHotspot{
		ID: "j", Name: "On the east road",
		Coordinate:       Coordinate{Latitude: 43.215, Longitude: -79.8865},
		YearsOfData:      3,
		CollisionsByHour: make([]int, 24),
	}

	for _, c := range []struct {
		name  string
		shape []Coordinate
		want  int
	}{
		{"the road it is on", east, 1},
		{"a road 400 m away", west, 0},
	} {
		route := Route{
			Distance: 3340, Duration: 5 * time.Minute,
			Polyline: encodeForTest(c.shape),
			Steps: []RouteStep{{
				Instruction: "Continue", Distance: 3340,
				Start: c.shape[0], End: c.shape[1],
			}},
		}
		scored := ScoreRoutes([]Route{route}, []CollisionHotspot{junction}, time.Now())
		if got := len(scored[0].Hazards); got != c.want {
			t.Errorf("%s: hazards = %d, want %d", c.name, got, c.want)
		}
	}
}

// encodeForTest writes the polyline format, so these tests exercise the
// real decoder rather than a hand-made coordinate slice.
func encodeForTest(points []Coordinate) string {
	var out []byte
	prevLat, prevLon := 0, 0
	for _, p := range points {
		lat := int(p.Latitude * 1e5)
		lon := int(p.Longitude * 1e5)
		out = appendSigned(out, lat-prevLat)
		out = appendSigned(out, lon-prevLon)
		prevLat, prevLon = lat, lon
	}
	return string(out)
}

func appendSigned(out []byte, value int) []byte {
	shifted := value << 1
	if value < 0 {
		shifted = ^shifted
	}
	for shifted >= 0x20 {
		out = append(out, byte(0x20|(shifted&0x1f))+63)
		shifted >>= 5
	}
	return append(out, byte(shifted)+63)
}
