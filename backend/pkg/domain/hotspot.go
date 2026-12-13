package domain

import "sort"

// Severity is how alarming a place is, used to size the marker on the map.
type Severity string

const (
	SeverityLow      Severity = "low"
	SeverityModerate Severity = "moderate"
	SeverityHigh     Severity = "high"
)

var AllSeverities = []Severity{SeverityLow, SeverityModerate, SeverityHigh}

func (s Severity) DisplayName() string {
	switch s {
	case SeverityLow:
		return "Low"
	case SeverityModerate:
		return "Elevated"
	case SeverityHigh:
		return "Hotspot"
	}
	return string(s)
}

func (s Severity) Rank() int {
	for i, candidate := range AllSeverities {
		if candidate == s {
			return i
		}
	}
	return -1
}

// CollisionHotspot is a place where collisions keep happening.
//
// This is the half of the product that works with zero other users, which is
// why it is modelled as carefully as the social half — and why moving it here
// matters most: real Ontario collision data now lands in one service instead
// of being compiled into two apps.
type CollisionHotspot struct {
	ID                string
	Name              string
	Municipality      string
	Coordinate        Coordinate
	YearsOfData       int
	TotalCollisions   int
	RearEndCollisions int
	// CollisionsByHour holds 24 buckets, index 0 is midnight.
	CollisionsByHour []int
}

func (h CollisionHotspot) CollisionsPerYear() float64 {
	if h.YearsOfData <= 0 {
		return 0
	}
	return float64(h.TotalCollisions) / float64(h.YearsOfData)
}

func (h CollisionHotspot) RearEndShare() float64 {
	if h.TotalCollisions <= 0 {
		return 0
	}
	return float64(h.RearEndCollisions) / float64(h.TotalCollisions)
}

func (h CollisionHotspot) Severity() Severity {
	switch perYear := h.CollisionsPerYear(); {
	case perYear < 5:
		return SeverityLow
	case perYear < 12:
		return SeverityModerate
	default:
		return SeverityHigh
	}
}

// PeakWindow is the two-hour window with the most collisions.
//
// The single most actionable fact about a hotspot, so the domain computes it
// rather than leaving each screen to work it out. Returns ok=false when there
// is nothing to report or the buckets are malformed.
type PeakWindow struct {
	StartHour int
	EndHour   int
	Count     int
}

func (h CollisionHotspot) PeakWindow() (PeakWindow, bool) {
	if len(h.CollisionsByHour) != 24 {
		return PeakWindow{}, false
	}
	bestStart, bestTotal := 0, -1
	for hour := 0; hour < 24; hour++ {
		total := h.CollisionsByHour[hour] + h.CollisionsByHour[(hour+1)%24]
		if total > bestTotal {
			bestStart, bestTotal = hour, total
		}
	}
	if bestTotal <= 0 {
		return PeakWindow{}, false
	}
	return PeakWindow{
		StartHour: bestStart,
		EndHour:   (bestStart + 2) % 24,
		Count:     bestTotal,
	}, true
}

// SortHotspotsByDanger puts the most dangerous first: severity leads, then raw
// collision count. A list sorted by distance buries the thing you most need to
// know.
//
// Ported from FetchCollisionHotspotsUseCase so that every client receives the
// same order without having to sort anything.
func SortHotspotsByDanger(hotspots []CollisionHotspot) {
	sort.SliceStable(hotspots, func(i, j int) bool {
		li, lj := hotspots[i], hotspots[j]
		if li.Severity() != lj.Severity() {
			return li.Severity().Rank() > lj.Severity().Rank()
		}
		return li.TotalCollisions > lj.TotalCollisions
	})
}
