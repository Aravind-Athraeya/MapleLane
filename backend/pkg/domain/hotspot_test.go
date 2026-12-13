package domain

import "testing"

// Mirrors CollisionHotspotTests.swift and CollisionHotspotTest.kt.

func hourlyWithPeakAt(hour, count int) []int {
	hours := make([]int, 24)
	hours[hour] = count
	return hours
}

func TestPeakWindowFindsTheWorstTwoHours(t *testing.T) {
	hours := []int{1, 0, 0, 0, 1, 1, 2, 3, 3, 2, 2, 2,
		3, 2, 3, 4, 6, 5, 3, 2, 1, 1, 1, 0}
	h := CollisionHotspot{YearsOfData: 3, CollisionsByHour: hours}

	window, ok := h.PeakWindow()
	if !ok {
		t.Fatal("expected a peak window")
	}
	// 16:00 (6) + 17:00 (5) = 11, the largest adjacent pair.
	if window.StartHour != 16 || window.EndHour != 18 || window.Count != 11 {
		t.Errorf("window = %+v, want start 16 end 18 count 11", window)
	}
}

func TestPeakWindowWrapsAroundMidnight(t *testing.T) {
	hours := make([]int, 24)
	hours[23] = 9
	hours[0] = 8
	h := CollisionHotspot{YearsOfData: 1, CollisionsByHour: hours}

	window, ok := h.PeakWindow()
	if !ok {
		t.Fatal("expected a peak window")
	}
	if window.StartHour != 23 || window.EndHour != 1 || window.Count != 17 {
		t.Errorf("window = %+v, want start 23 end 1 count 17", window)
	}
}

func TestPeakWindowIsAbsentWhenNothingHasHappened(t *testing.T) {
	h := CollisionHotspot{YearsOfData: 3, CollisionsByHour: make([]int, 24)}
	if _, ok := h.PeakWindow(); ok {
		t.Error("expected no peak window for an all-zero distribution")
	}
}

func TestPeakWindowIsAbsentWithoutTwentyFourBuckets(t *testing.T) {
	for _, n := range []int{0, 12, 23, 25} {
		h := CollisionHotspot{YearsOfData: 3, CollisionsByHour: make([]int, n)}
		if _, ok := h.PeakWindow(); ok {
			t.Errorf("%d buckets should not produce a peak window", n)
		}
	}
}

func TestSeverityRisesWithCollisionsPerYear(t *testing.T) {
	cases := []struct {
		total, years int
		want         Severity
	}{
		{total: 9, years: 3, want: SeverityLow},       // 3.0/yr
		{total: 14, years: 3, want: SeverityLow},      // 4.67/yr
		{total: 15, years: 3, want: SeverityModerate}, // 5.0/yr
		{total: 33, years: 3, want: SeverityModerate}, // 11.0/yr
		{total: 36, years: 3, want: SeverityHigh},     // 12.0/yr
		{total: 90, years: 3, want: SeverityHigh},     // 30.0/yr
	}
	for _, tc := range cases {
		h := CollisionHotspot{TotalCollisions: tc.total, YearsOfData: tc.years}
		if got := h.Severity(); got != tc.want {
			t.Errorf("%d over %d years (%.2f/yr): severity = %q, want %q",
				tc.total, tc.years, h.CollisionsPerYear(), got, tc.want)
		}
	}
}

func TestRearEndShareIsAFraction(t *testing.T) {
	h := CollisionHotspot{TotalCollisions: 50, RearEndCollisions: 20}
	if got := h.RearEndShare(); got != 0.4 {
		t.Errorf("share = %v, want 0.4", got)
	}
}

func TestDivisionByZeroIsHandled(t *testing.T) {
	empty := CollisionHotspot{}
	if got := empty.CollisionsPerYear(); got != 0 {
		t.Errorf("collisions per year with no data = %v, want 0", got)
	}
	if got := empty.RearEndShare(); got != 0 {
		t.Errorf("rear-end share with no collisions = %v, want 0", got)
	}
	if empty.Severity() != SeverityLow {
		t.Errorf("severity with no data = %q, want low", empty.Severity())
	}
}

func TestSortHotspotsPutsTheMostDangerousFirst(t *testing.T) {
	hotspots := []CollisionHotspot{
		{Name: "low", TotalCollisions: 9, YearsOfData: 3},
		{Name: "high-fewer", TotalCollisions: 40, YearsOfData: 3},
		{Name: "moderate", TotalCollisions: 20, YearsOfData: 3},
		{Name: "high-more", TotalCollisions: 60, YearsOfData: 3},
	}
	SortHotspotsByDanger(hotspots)

	want := []string{"high-more", "high-fewer", "moderate", "low"}
	for i, name := range want {
		if hotspots[i].Name != name {
			t.Errorf("position %d = %q, want %q", i, hotspots[i].Name, name)
		}
	}
}

func TestPeakWindowPrefersTheEarliestOfEqualWindows(t *testing.T) {
	// Two identical peaks; the earlier one wins because the scan keeps the
	// first strict maximum. Pinned so the apps and the service agree.
	hours := hourlyWithPeakAt(8, 5)
	hours[14] = 5
	h := CollisionHotspot{YearsOfData: 1, CollisionsByHour: hours}

	window, ok := h.PeakWindow()
	if !ok {
		t.Fatal("expected a peak window")
	}
	if window.StartHour != 7 {
		t.Errorf("start hour = %d, want 7 (the earlier of two equal peaks)",
			window.StartHour)
	}
}
