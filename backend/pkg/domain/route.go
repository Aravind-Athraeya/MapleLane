package domain

import (
	"math"
	"sort"
	"time"
)

// A route from somewhere to somewhere, and what it costs you in risk.
//
// Google will tell you the roads. The reason this service sits in front of it
// is the second half: which of those roads you will be on *at the hour
// collisions cluster there*. A hotspot you pass at 06:00 is a different
// proposition from the same junction at 17:00, and no map app knows the
// difference because none of them holds the hourly distribution.

// RouteStep is one instruction.
type RouteStep struct {
	Instruction string
	Distance    float64 // metres
	Duration    time.Duration
	Start       Coordinate
	End         Coordinate
}

// Route is one way of getting there.
type Route struct {
	// Summary is the road the route is known by: "via Upper James St".
	Summary  string
	Distance float64
	Duration time.Duration
	Steps    []RouteStep
	// Polyline is the encoded shape, passed through for the client to draw.
	Polyline string
}

// RouteHazard is a hotspot the route passes, and when you would reach it.
type RouteHazard struct {
	Hotspot CollisionHotspot
	// DistanceAlongRouteMetres is how far into the drive it is.
	DistanceAlongRouteMetres float64
	// ArrivalAt is when you would be there, given a departure time.
	ArrivalAt time.Time
	// InPeakWindow is the thing that matters: whether you arrive during the
	// two hours this junction is at its worst.
	InPeakWindow bool
}

// ScoredRoute is a route with its collision history attached.
type ScoredRoute struct {
	Route
	Hazards []RouteHazard
}

// HotspotProximityMetres is how close a route must pass for a hotspot to
// count as on it.
//
// Generous rather than tight: a junction 90 metres off your path is still a
// junction you drive through, and the coordinates are a single point standing
// for a whole intersection.
const HotspotProximityMetres = 120.0

// HighSeverityCount is how many of the hazards are the worst kind.
func (r ScoredRoute) HighSeverityCount() int {
	count := 0
	for _, hazard := range r.Hazards {
		if hazard.Hotspot.Severity() == SeverityHigh {
			count++
		}
	}
	return count
}

// PeakWindowCount is how many hotspots you reach during their worst hours.
func (r ScoredRoute) PeakWindowCount() int {
	count := 0
	for _, hazard := range r.Hazards {
		if hazard.InPeakWindow {
			count++
		}
	}
	return count
}

// RiskScore ranks routes against each other.
//
// Deliberately not presented to a driver as a number. It exists to order two
// or three options, and a number on screen would invite the belief that a
// 14 is meaningfully safer than a 12 — which this data cannot support, since
// every count in it is still an invented placeholder.
//
// Arriving during a junction's peak counts double, because that is the whole
// claim this feature makes.
func (r ScoredRoute) RiskScore() int {
	score := 0
	for _, hazard := range r.Hazards {
		weight := 1
		switch hazard.Hotspot.Severity() {
		case SeverityHigh:
			weight = 4
		case SeverityModerate:
			weight = 2
		}
		if hazard.InPeakWindow {
			weight *= 2
		}
		score += weight
	}
	return score
}

// ScoreRoutes attaches collision history to each route.
//
// departAt is when the driver sets off; each hazard's arrival is estimated
// from how far along the route it sits, which is enough to decide whether
// they land inside a junction's worst two hours.
func ScoreRoutes(
	routes []Route, hotspots []CollisionHotspot, departAt time.Time,
) []ScoredRoute {
	scored := make([]ScoredRoute, 0, len(routes))

	for _, route := range routes {
		// Decoded once per route rather than once per hotspot: the shape is
		// a few hundred points and the hotspot table is small, but the
		// product of the two is not worth paying six times over.
		shape := DecodePolyline(route.Polyline)

		scored = append(scored, ScoredRoute{
			Route:   route,
			Hazards: hazardsOn(route, shape, hotspots, departAt),
		})
	}
	return scored
}

// hazardsOn finds the hotspots a route passes, in the order you meet them.
func hazardsOn(
	route Route, shape []Coordinate, hotspots []CollisionHotspot, departAt time.Time,
) []RouteHazard {
	var hazards []RouteHazard

	for _, hotspot := range hotspots {
		distance, along, found := closestApproach(route, shape, hotspot.Coordinate)
		if !found || distance > HotspotProximityMetres {
			continue
		}

		arrival := departAt
		if route.Distance > 0 {
			fraction := along / route.Distance
			arrival = departAt.Add(time.Duration(fraction * float64(route.Duration)))
		}

		hazards = append(hazards, RouteHazard{
			Hotspot:                  hotspot,
			DistanceAlongRouteMetres: along,
			ArrivalAt:                arrival,
			InPeakWindow:             arrivesInPeak(hotspot, arrival),
		})
	}

	sort.SliceStable(hazards, func(i, j int) bool {
		return hazards[i].DistanceAlongRouteMetres < hazards[j].DistanceAlongRouteMetres
	})
	return hazards
}

// closestApproach returns how near a route passes a point, and how far
// along the drive that happens.
//
// Measured against the route's **polyline** — the road itself, a point
// every few metres — rather than against its steps.
//
// Two earlier versions got this wrong, in opposite directions. The first
// sampled step endpoints, which missed anything in the middle of a long
// step. The second measured to each step's straight line segment, which
// sounds like a fix and is not: a step is an *instruction*, and "turn left
// onto Upper James St" stands for 7.5 km of road that bends. Against live
// Google data that produced both failures at once — a driver actually
// travelling through Upper James & Mohawk was told the route was clear
// (the straight line missed the junction by 291 m), while a driver on West
// 5th Street, a different road a kilometre west, was warned about a
// junction they never reach (that step's straight line happened to pass
// within 100 m of it).
//
// The polyline has no such gap between the line and the road. Steps remain
// the fallback for a provider that returns no geometry — the straight-line
// development provider is the only one — and the error there is bounded by
// the fact that its "routes" are straight lines to begin with.
func closestApproach(
	route Route, shape []Coordinate, target Coordinate,
) (distance, along float64, found bool) {
	if len(shape) > 1 {
		return closestApproachAlongShape(shape, target)
	}
	return closestApproachAlongSteps(route, target)
}

// closestApproachAlongShape walks the decoded geometry.
//
// `along` accumulates the true distance travelled rather than scaling the
// route total, so arrival time at a hotspot is right even where the shape
// and the reported distance disagree slightly.
func closestApproachAlongShape(
	shape []Coordinate, target Coordinate,
) (distance, along float64, found bool) {
	best := -1.0
	bestAlong := 0.0
	travelled := 0.0

	for i := 0; i+1 < len(shape); i++ {
		from, to := shape[i], shape[i+1]
		segment := from.DistanceTo(to)

		d, t := distanceToSegment(target, from, to)
		if best < 0 || d < best {
			best = d
			bestAlong = travelled + t*segment
		}
		travelled += segment
	}
	return best, bestAlong, best >= 0
}

// closestApproachAlongSteps is the fallback for a provider with no geometry.
func closestApproachAlongSteps(
	route Route, target Coordinate,
) (distance, along float64, found bool) {
	if len(route.Steps) == 0 {
		return 0, 0, false
	}

	best := -1.0
	bestAlong := 0.0
	travelled := 0.0

	for _, step := range route.Steps {
		d, t := distanceToSegment(target, step.Start, step.End)
		if best < 0 || d < best {
			best = d
			bestAlong = travelled + t*step.Distance
		}
		travelled += step.Distance
	}
	return best, bestAlong, true
}

// distanceToSegment returns the distance in metres from a point to the
// segment AB, and how far along AB the closest approach sits as a fraction.
//
// Works in a local flat projection centred on A. Over a single routing step —
// metres to a few kilometres — the curvature error is far below the 120 m
// proximity threshold, and it avoids the trigonometry of a true cross-track
// distance for no benefit at this scale.
func distanceToSegment(point, a, b Coordinate) (metres, fraction float64) {
	const metresPerDegreeLat = 111_320.0
	metresPerDegreeLon := metresPerDegreeLat * math.Cos(a.Latitude*math.Pi/180)

	// Local metres relative to A.
	px := (point.Longitude - a.Longitude) * metresPerDegreeLon
	py := (point.Latitude - a.Latitude) * metresPerDegreeLat
	bx := (b.Longitude - a.Longitude) * metresPerDegreeLon
	by := (b.Latitude - a.Latitude) * metresPerDegreeLat

	lengthSquared := bx*bx + by*by
	if lengthSquared == 0 {
		// A zero-length step: the two ends are the same place.
		return math.Hypot(px, py), 0
	}

	// Projection of P onto AB, clamped to the segment so a point beyond
	// either end measures to that end rather than to an imaginary extension.
	t := (px*bx + py*by) / lengthSquared
	switch {
	case t < 0:
		t = 0
	case t > 1:
		t = 1
	}

	return math.Hypot(px-t*bx, py-t*by), t
}

// arrivesInPeak reports whether an arrival time falls in a hotspot's worst
// two-hour window.
//
// Handles a window that wraps midnight, because the busiest two hours at some
// junctions genuinely straddle it.
func arrivesInPeak(hotspot CollisionHotspot, arrival time.Time) bool {
	window, ok := hotspot.PeakWindow()
	if !ok {
		return false
	}

	hour := arrival.Hour()
	if window.StartHour <= window.EndHour {
		return hour >= window.StartHour && hour < window.EndHour
	}
	// Wraps midnight: 23:00–01:00 means 23 or 00.
	return hour >= window.StartHour || hour < window.EndHour
}

// SortRoutesBySafety orders routes least risky first, breaking ties on time.
//
// The fastest route is still offered — it is usually the one people want —
// but the ordering makes the quieter option visible rather than buried.
func SortRoutesBySafety(routes []ScoredRoute) {
	sort.SliceStable(routes, func(i, j int) bool {
		if routes[i].RiskScore() != routes[j].RiskScore() {
			return routes[i].RiskScore() < routes[j].RiskScore()
		}
		return routes[i].Duration < routes[j].Duration
	})
}
