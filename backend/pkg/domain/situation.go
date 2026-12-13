package domain

import "sort"

// HotspotWarningRadiusMetres is how close a high-severity hotspot has to be
// before it outranks everything else on the Drive screen.
const HotspotWarningRadiusMetres = 600.0

// AdvisoryKind is which of the three things Drive mode is saying.
type AdvisoryKind string

const (
	AdvisoryClear         AdvisoryKind = "clear"
	AdvisoryCautionNearby AdvisoryKind = "caution_nearby"
	AdvisoryHotspotAhead  AdvisoryKind = "hotspot_ahead"
)

// Advisory is the one thing worth saying about what is around you.
//
// Drive mode is glanced at, not read, so the server picks the single most
// important advisory rather than handing a list to the UI and hoping it
// chooses well. This priority rule used to be duplicated in Swift and Kotlin;
// it is now decided once, here, and the apps render the answer.
type Advisory struct {
	Kind AdvisoryKind
	// Driver is set when Kind is caution_nearby.
	Driver *NearbyDriver
	// Hotspot and DistanceMetres are set when Kind is hotspot_ahead.
	Hotspot        *CollisionHotspot
	DistanceMetres int
}

// DriveSituation is a read model for Drive mode: what is around you, and the
// one thing worth saying about it.
type DriveSituation struct {
	NearbyDrivers           []NearbyDriver
	ApproachingHotspot      *CollisionHotspot
	DistanceToHotspotMetres *float64
}

// DriversInLane returns the drivers in one lane, furthest ahead first.
func (s DriveSituation) DriversInLane(lane LanePosition) []NearbyDriver {
	var out []NearbyDriver
	for _, d := range s.NearbyDrivers {
		if d.Lane == lane {
			out = append(out, d)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].RelativeDistanceMetres > out[j].RelativeDistanceMetres
	})
	return out
}

// MostCautionWorthy is the least experienced driver close enough to act on.
func (s DriveSituation) MostCautionWorthy() *NearbyDriver {
	var best *NearbyDriver
	for i := range s.NearbyDrivers {
		d := s.NearbyDrivers[i]
		if !d.IsImmediate() {
			continue
		}
		if best == nil || d.Band.Rank() < best.Band.Rank() {
			candidate := d
			best = &candidate
		}
	}
	return best
}

// Advisory applies the priority rule: a close high-severity hotspot outranks a
// nearby learner, and band matters more than which car is closest.
func (s DriveSituation) Advisory() Advisory {
	if s.ApproachingHotspot != nil &&
		s.DistanceToHotspotMetres != nil &&
		*s.DistanceToHotspotMetres < HotspotWarningRadiusMetres &&
		s.ApproachingHotspot.Severity() == SeverityHigh {
		return Advisory{
			Kind:           AdvisoryHotspotAhead,
			Hotspot:        s.ApproachingHotspot,
			DistanceMetres: int(*s.DistanceToHotspotMetres),
		}
	}

	if driver := s.MostCautionWorthy(); driver != nil &&
		driver.Band.Rank() <= BandBuilding.Rank() {
		return Advisory{Kind: AdvisoryCautionNearby, Driver: driver}
	}

	return Advisory{Kind: AdvisoryClear}
}

// Message is the sentence the apps show. Phrasing lives here so that all three
// clients say the same thing, and so copy can be corrected without a release.
func (a Advisory) Message() string {
	switch a.Kind {
	case AdvisoryHotspotAhead:
		if a.Hotspot == nil {
			return "Collision hotspot ahead."
		}
		return a.Hotspot.Name + " ahead. Collisions cluster here."
	case AdvisoryCautionNearby:
		if a.Driver == nil {
			return "Give extra space."
		}
		return a.Driver.Band.Guidance()
	default:
		return "Nothing needs your attention."
	}
}

// Headline is the two or three words above the message.
func (a Advisory) Headline() string {
	switch a.Kind {
	case AdvisoryHotspotAhead:
		return "Hotspot ahead"
	case AdvisoryCautionNearby:
		if a.Driver != nil && a.Driver.Band == BandLearning {
			return "Learner nearby"
		}
		return "Caution nearby"
	default:
		return "Road clear"
	}
}
