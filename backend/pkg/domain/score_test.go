package domain

import "testing"

// These mirror RoadScoreTests.swift and RoadScoreTest.kt case for case. When
// the weighting changes, this file and those two should be updated together
// until the clients stop scoring entirely — at which point this is the only
// copy left.

func mustHistory(t *testing.T, years int, class LicenceClass, collisions, claims int) DrivingHistory {
	t.Helper()
	h, err := NewDrivingHistory(years, class, collisions, claims)
	if err != nil {
		t.Fatalf("expected a valid history, got %v", err)
	}
	return h
}

func TestTheWorkedExampleFromTheDesign(t *testing.T) {
	// 4 years (24) + G2 (12) + no collisions (30) - 1 claim (4) = 62, Building.
	h := mustHistory(t, 4, LicenceG2, 0, 1)
	score := NewRoadScore(h)

	if score.Value != 62 {
		t.Errorf("value = %d, want 62", score.Value)
	}
	if score.Band != BandBuilding {
		t.Errorf("band = %q, want building", score.Band)
	}
}

func TestBrandNewLearnerLandsInLearning(t *testing.T) {
	h := mustHistory(t, 0, LicenceG1, 0, 0)
	score := NewRoadScore(h)

	if score.Value != 30 {
		t.Errorf("value = %d, want 30", score.Value)
	}
	if score.Band != BandLearning {
		t.Errorf("band = %q, want learning", score.Band)
	}
}

func TestLongCleanRecordIsSeasoned(t *testing.T) {
	h := mustHistory(t, 25, LicenceG, 0, 0)
	score := NewRoadScore(h)

	// 60 (capped) + 24 + 30 = 114, clamped to 100.
	if score.Value != 100 {
		t.Errorf("value = %d, want 100", score.Value)
	}
	if score.Band != BandSeasoned {
		t.Errorf("band = %q, want seasoned", score.Band)
	}
}

func TestExperienceStopsAccruingAfterTenYears(t *testing.T) {
	ten := NewRoadScore(mustHistory(t, 10, LicenceG2, 2, 0))
	thirty := NewRoadScore(mustHistory(t, 30, LicenceG2, 2, 0))

	if ten.Value != thirty.Value {
		t.Errorf("ten years = %d, thirty years = %d; want them equal",
			ten.Value, thirty.Value)
	}
}

func TestScoreNeverFallsBelowZero(t *testing.T) {
	h := mustHistory(t, 0, LicenceG1, 10, 10)
	score := NewRoadScore(h)

	if score.Value != ScoreMin {
		t.Errorf("value = %d, want %d", score.Value, ScoreMin)
	}
}

func TestScoreNeverExceedsOneHundred(t *testing.T) {
	h := mustHistory(t, MaxYearsLicensed, LicenceG, 0, 0)
	score := NewRoadScore(h)

	if score.Value != ScoreMax {
		t.Errorf("value = %d, want %d", score.Value, ScoreMax)
	}
}

func TestEveryBandIsReachable(t *testing.T) {
	cases := []struct {
		name       string
		years      int
		class      LicenceClass
		collisions int
		claims     int
		want       ExperienceBand
	}{
		{"new learner", 0, LicenceG1, 0, 0, BandLearning},
		{"four years g2", 4, LicenceG2, 0, 1, BandBuilding},
		{"seven years full", 7, LicenceG, 1, 0, BandEstablished},
		{"long clean record", 25, LicenceG, 0, 0, BandSeasoned},
	}

	seen := map[ExperienceBand]bool{}
	for _, tc := range cases {
		got := NewRoadScore(mustHistory(t, tc.years, tc.class, tc.collisions, tc.claims)).Band
		if got != tc.want {
			t.Errorf("%s: band = %q, want %q", tc.name, got, tc.want)
		}
		seen[got] = true
	}

	for _, b := range AllBands {
		if !seen[b] {
			t.Errorf("band %q was never reached by any case", b)
		}
	}
}

func TestBandRangesCoverZeroToOneHundredWithoutGaps(t *testing.T) {
	for value := ScoreMin; value <= ScoreMax; value++ {
		band := BandForScore(value)
		lower, upper := band.ScoreRange()
		if value < lower || value > upper {
			t.Fatalf("score %d mapped to band %q with range %d-%d",
				value, band, lower, upper)
		}
	}

	// And the ranges must not overlap.
	for i, a := range AllBands {
		aLower, aUpper := a.ScoreRange()
		for _, b := range AllBands[i+1:] {
			bLower, bUpper := b.ScoreRange()
			if aLower <= bUpper && bLower <= aUpper {
				t.Errorf("bands %q (%d-%d) and %q (%d-%d) overlap",
					a, aLower, aUpper, b, bLower, bUpper)
			}
		}
	}
}

func TestBreakdownSumsToTheScore(t *testing.T) {
	histories := []DrivingHistory{
		mustHistory(t, 4, LicenceG2, 0, 1),
		mustHistory(t, 0, LicenceG1, 0, 0),
		mustHistory(t, 7, LicenceG, 1, 0),
		mustHistory(t, 12, LicenceG, 0, 3),
	}

	for _, h := range histories {
		total := 0
		for _, c := range Contributions(h) {
			total += c.Points
		}
		want := NewRoadScore(h).Value
		// The breakdown sums to the raw score, which the score itself clamps.
		if clamp(total, ScoreMin, ScoreMax) != want {
			t.Errorf("history %+v: breakdown summed to %d, score is %d",
				h, total, want)
		}
	}
}

func TestClaimIsShownAsAPenalty(t *testing.T) {
	h := mustHistory(t, 4, LicenceG2, 0, 2)

	items := Contributions(h)
	var claim *Contribution
	for i := range items {
		if items[i].Label == "2 insurance claims" {
			claim = &items[i]
		}
	}
	if claim == nil {
		t.Fatal("expected a contribution labelled \"2 insurance claims\"")
	}
	if !claim.IsPenalty() {
		t.Errorf("points = %d, want a negative value", claim.Points)
	}
	if claim.Points != -8 {
		t.Errorf("points = %d, want -8", claim.Points)
	}
}

func TestNoClaimLineWhenThereAreNoClaims(t *testing.T) {
	h := mustHistory(t, 4, LicenceG2, 0, 0)
	for _, c := range Contributions(h) {
		if c.IsPenalty() {
			t.Errorf("unexpected penalty line %q with no claims", c.Label)
		}
	}
}

func TestContributionFractionIsBounded(t *testing.T) {
	for _, h := range []DrivingHistory{
		mustHistory(t, 0, LicenceG1, 0, 0),
		mustHistory(t, 25, LicenceG, 0, 0),
		mustHistory(t, 3, LicenceG2, 4, 9),
	} {
		for _, c := range Contributions(h) {
			if f := c.Fraction(); f < 0 || f > 1 {
				t.Errorf("fraction for %q = %v, want 0 to 1", c.Label, f)
			}
		}
	}
}

func TestFractionHandlesZeroMaximum(t *testing.T) {
	c := Contribution{Label: "degenerate", Points: 5, Maximum: 0}
	if got := c.Fraction(); got != 0 {
		t.Errorf("fraction = %v, want 0", got)
	}
}

func TestLicenceClassesAreOrdered(t *testing.T) {
	if !(LicenceG1.Rank() < LicenceG2.Rank() && LicenceG2.Rank() < LicenceG.Rank()) {
		t.Error("expected g1 < g2 < g")
	}
	if !(LicenceG1.ScoreContribution() < LicenceG2.ScoreContribution() &&
		LicenceG2.ScoreContribution() < LicenceG.ScoreContribution()) {
		t.Error("expected score contribution to rise with licence class")
	}
}

func TestScoringModelReportsTheConstantsInUse(t *testing.T) {
	m := CurrentScoringModel()

	if m.YearsCap != YearsCap || m.PointsPerYear != PointsPerYear {
		t.Error("scoring model does not report the constants the scorer uses")
	}
	if len(m.Bands) != len(AllBands) {
		t.Errorf("bands = %d, want %d", len(m.Bands), len(AllBands))
	}
	if !m.Provisional {
		t.Error("the weighting is provisional and the model should say so")
	}
}
