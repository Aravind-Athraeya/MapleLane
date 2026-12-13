package domain

import "testing"

// Mirrors DriveSituationTests.swift and DriveSituationTest.kt. This is the
// priority rule that used to be duplicated in Swift and Kotlin; it is decided
// here now, so these are the tests that protect it.

func driverAt(band ExperienceBand, class LicenceClass, lane LanePosition, metres float64) NearbyDriver {
	return NearbyDriver{
		ID:                     string(band) + "-" + string(lane),
		Band:                   band,
		LicenceClass:           class,
		Coordinate:             MountHope,
		Lane:                   lane,
		RelativeDistanceMetres: metres,
	}
}

func TestClearWhenEveryoneNearbyIsExperienced(t *testing.T) {
	s := DriveSituation{NearbyDrivers: []NearbyDriver{
		driverAt(BandSeasoned, LicenceG, LaneLeft, 20),
		driverAt(BandEstablished, LicenceG, LaneRight, -30),
	}}

	if got := s.Advisory().Kind; got != AdvisoryClear {
		t.Errorf("advisory = %q, want clear", got)
	}
}

func TestLearnerNearbyRaisesCaution(t *testing.T) {
	learner := driverAt(BandLearning, LicenceG1, LaneRight, 34)
	s := DriveSituation{NearbyDrivers: []NearbyDriver{
		driverAt(BandSeasoned, LicenceG, LaneLeft, 20),
		learner,
	}}

	advisory := s.Advisory()
	if advisory.Kind != AdvisoryCautionNearby {
		t.Fatalf("advisory = %q, want caution_nearby", advisory.Kind)
	}
	if advisory.Driver == nil || advisory.Driver.Band != BandLearning {
		t.Errorf("advisory driver = %+v, want the learner", advisory.Driver)
	}
	if advisory.Headline() != "Learner nearby" {
		t.Errorf("headline = %q, want \"Learner nearby\"", advisory.Headline())
	}
}

func TestLeastExperiencedDriverWins(t *testing.T) {
	// Band matters more than which car is closest.
	s := DriveSituation{NearbyDrivers: []NearbyDriver{
		driverAt(BandBuilding, LicenceG2, LaneCentre, 5),
		driverAt(BandLearning, LicenceG1, LaneRight, 50),
	}}

	advisory := s.Advisory()
	if advisory.Driver == nil || advisory.Driver.Band != BandLearning {
		t.Errorf("expected the learner to win despite being further away, got %+v",
			advisory.Driver)
	}
}

func TestDistantLearnerIsIgnored(t *testing.T) {
	s := DriveSituation{NearbyDrivers: []NearbyDriver{
		driverAt(BandLearning, LicenceG1, LaneRight, ImmediateThresholdMetres+1),
	}}

	if got := s.Advisory().Kind; got != AdvisoryClear {
		t.Errorf("advisory = %q, want clear for a learner beyond %.0fm",
			got, ImmediateThresholdMetres)
	}
}

func TestCloseHighSeverityHotspotOutranksALearner(t *testing.T) {
	distance := 400.0
	hotspot := CollisionHotspot{
		Name:             "Upper James St & Rymal Rd W",
		TotalCollisions:  60, // 20/yr, high
		YearsOfData:      3,
		CollisionsByHour: make([]int, 24),
	}
	s := DriveSituation{
		NearbyDrivers:           []NearbyDriver{driverAt(BandLearning, LicenceG1, LaneRight, 10)},
		ApproachingHotspot:      &hotspot,
		DistanceToHotspotMetres: &distance,
	}

	advisory := s.Advisory()
	if advisory.Kind != AdvisoryHotspotAhead {
		t.Fatalf("advisory = %q, want hotspot_ahead", advisory.Kind)
	}
	if advisory.DistanceMetres != 400 {
		t.Errorf("distance = %d, want 400", advisory.DistanceMetres)
	}
}

func TestDistantHotspotDoesNotOutrankALearner(t *testing.T) {
	distance := HotspotWarningRadiusMetres + 1
	hotspot := CollisionHotspot{TotalCollisions: 60, YearsOfData: 3}
	s := DriveSituation{
		NearbyDrivers:           []NearbyDriver{driverAt(BandLearning, LicenceG1, LaneRight, 10)},
		ApproachingHotspot:      &hotspot,
		DistanceToHotspotMetres: &distance,
	}

	if got := s.Advisory().Kind; got != AdvisoryCautionNearby {
		t.Errorf("advisory = %q, want caution_nearby beyond the warning radius", got)
	}
}

func TestLowSeverityHotspotNeverWarns(t *testing.T) {
	distance := 100.0
	hotspot := CollisionHotspot{TotalCollisions: 9, YearsOfData: 3} // 3/yr, low
	s := DriveSituation{
		ApproachingHotspot:      &hotspot,
		DistanceToHotspotMetres: &distance,
	}

	if got := s.Advisory().Kind; got != AdvisoryClear {
		t.Errorf("advisory = %q, want clear for a low-severity hotspot", got)
	}
}

func TestDriversAreGroupedByLaneFurthestAheadFirst(t *testing.T) {
	s := DriveSituation{NearbyDrivers: []NearbyDriver{
		driverAt(BandSeasoned, LicenceG, LaneRight, 34),
		driverAt(BandBuilding, LicenceG2, LaneRight, 118),
		driverAt(BandEstablished, LicenceG, LaneLeft, -22),
	}}

	right := s.DriversInLane(LaneRight)
	if len(right) != 2 {
		t.Fatalf("right lane has %d drivers, want 2", len(right))
	}
	if right[0].RelativeDistanceMetres != 118 {
		t.Errorf("first right-lane driver is at %.0fm, want the furthest ahead (118m)",
			right[0].RelativeDistanceMetres)
	}

	if got := len(s.DriversInLane(LaneCentre)); got != 0 {
		t.Errorf("centre lane has %d drivers, want 0", got)
	}
}

func TestEveryAdvisoryKindHasCopy(t *testing.T) {
	hotspot := CollisionHotspot{Name: "Somewhere", TotalCollisions: 60, YearsOfData: 3}
	driver := driverAt(BandLearning, LicenceG1, LaneRight, 10)

	for _, a := range []Advisory{
		{Kind: AdvisoryClear},
		{Kind: AdvisoryCautionNearby, Driver: &driver},
		{Kind: AdvisoryHotspotAhead, Hotspot: &hotspot, DistanceMetres: 300},
		// Degenerate shapes must still produce a sentence, never an empty one.
		{Kind: AdvisoryCautionNearby},
		{Kind: AdvisoryHotspotAhead},
	} {
		if a.Message() == "" {
			t.Errorf("advisory %+v produced an empty message", a)
		}
		if a.Headline() == "" {
			t.Errorf("advisory %+v produced an empty headline", a)
		}
	}
}

func TestSortNearbyByProximityUsesAbsoluteDistance(t *testing.T) {
	drivers := []NearbyDriver{
		driverAt(BandSeasoned, LicenceG, LaneLeft, 205),
		driverAt(BandBuilding, LicenceG2, LaneCentre, -22),
		driverAt(BandLearning, LicenceG1, LaneRight, 34),
	}
	SortNearbyByProximity(drivers)

	if drivers[0].RelativeDistanceMetres != -22 {
		t.Errorf("nearest = %.0fm, want -22 (behind, but closest)",
			drivers[0].RelativeDistanceMetres)
	}
}
