// Package routing turns two points into routes, and is the only place that
// knows a map vendor exists.
//
// The Google Directions key lives here, server-side, and never ships in an
// app binary — a key in a mobile app is a key on somebody's bill. Routing
// through the service also buys the thing that makes this feature worth
// having: the backend already holds the collision history, so it can hand
// back routes with the hotspots and arrival times already attached.
package routing

import (
	"context"
	"errors"
	"time"

	"maplelane/pkg/domain"
)

var (
	ErrNoProvider = errors.New("no routing provider configured")
	ErrNoRoute    = errors.New("no route between those points")
)

// Provider is a source of routes. Two implementations: Google, and a local
// one that needs no key.
type Provider interface {
	Routes(ctx context.Context, from, to domain.Coordinate) ([]domain.Route, error)
	Describe() string
}

// Mode picks the provider.
type Mode string

const (
	// ModeLocal draws a straight line between the points.
	//
	// The default, so the whole feature — hotspot matching, arrival times,
	// route comparison — runs and is testable with no API key and no
	// billable account. It is honest about what it is: the client is told
	// the geometry is approximate so no screen can present a straight line
	// as turn-by-turn directions.
	ModeLocal Mode = "local"
	// ModeGoogle uses the Directions API.
	ModeGoogle Mode = "google"
	// ModeOSRM routes over OpenStreetMap, with no key and no bill.
	//
	// Real roads, unlike ModeLocal, and free at any volume, unlike
	// ModeGoogle. The trade is that somebody has to run it: the public demo
	// server is development-only, so production means a container and an
	// Ontario extract. See osrm.go.
	ModeOSRM Mode = "osrm"
)

type Config struct {
	Mode   Mode
	APIKey string
	// Region biases results, e.g. "ca".
	Region string
	// OSRMBaseURL points at an OSRM instance. Empty means the public demo
	// server, which is for development only.
	OSRMBaseURL string
	// GoogleTrafficAware opts into live traffic, and into Google's Pro
	// tier: the free allowance halves and the rate doubles. Off by default,
	// because Google's own sample request turns it on and copying that
	// sample is a silent 2x bill.
	GoogleTrafficAware bool
}

func Open(cfg Config) (Provider, error) {
	switch cfg.Mode {
	case ModeLocal:
		return NewStraightLineProvider(), nil
	case ModeGoogle:
		return NewGoogleProvider(cfg.APIKey, cfg.Region, cfg.GoogleTrafficAware), nil
	case ModeOSRM:
		return NewOSRMProvider(cfg.OSRMBaseURL), nil
	default:
		return nil, ErrNoProvider
	}
}

// StraightLineProvider routes as the crow flies.
//
// Not a stub that returns nothing — a real provider that returns a real,
// clearly-labelled approximation, so every layer above it (hotspot matching,
// arrival estimation, comparison, the API shape, the client) can be built and
// tested before anyone pays Google a cent.
//
// It returns two options rather than one so the comparison UI has something
// to compare: the direct line, and a dogleg that detours through a waypoint.
// Those are not real roads, and `IsApproximate` on the response says so.
type StraightLineProvider struct{}

func NewStraightLineProvider() *StraightLineProvider { return &StraightLineProvider{} }

func (p *StraightLineProvider) Describe() string {
	return "straight-line estimates (no Maps key configured)"
}

// AssumedSpeedKPH is the average speed the local provider assumes.
//
// Urban Ontario arterials with lights. Wrong for a highway and wrong for a
// car park, which is part of why the result is labelled approximate.
const AssumedSpeedKPH = 42.0

func (p *StraightLineProvider) Routes(
	ctx context.Context, from, to domain.Coordinate,
) ([]domain.Route, error) {
	if from == to {
		return nil, ErrNoRoute
	}

	direct := straightRoute("Direct line", from, to, nil)

	// A dogleg west, so the two options actually differ and route comparison
	// has something to rank.
	waypoint := domain.Coordinate{
		Latitude:  (from.Latitude + to.Latitude) / 2,
		Longitude: (from.Longitude+to.Longitude)/2 - 0.02,
	}
	alternate := straightRoute("Via a western detour", from, to, &waypoint)

	return []domain.Route{direct, alternate}, nil
}

// straightRoute builds a route of evenly spaced steps.
//
// Many short steps rather than one long one: the hotspot matcher measures to
// each step's segment, and short steps make the "distance along the route"
// estimate — and so the arrival time — correspondingly finer.
func straightRoute(summary string, from, to domain.Coordinate, via *domain.Coordinate) domain.Route {
	points := []domain.Coordinate{from}
	if via != nil {
		points = append(points, *via)
	}
	points = append(points, to)

	const stepsPerLeg = 8

	var (
		steps    []domain.RouteStep
		total    float64
		previous = points[0]
	)
	for _, next := range points[1:] {
		for i := 1; i <= stepsPerLeg; i++ {
			fraction := float64(i) / stepsPerLeg
			point := domain.Coordinate{
				Latitude:  previous.Latitude + (next.Latitude-previous.Latitude)*fraction,
				Longitude: previous.Longitude + (next.Longitude-previous.Longitude)*fraction,
			}
			last := previous
			if len(steps) > 0 {
				last = steps[len(steps)-1].End
			}
			distance := last.DistanceTo(point)
			steps = append(steps, domain.RouteStep{
				Instruction: "Continue",
				Distance:    distance,
				Duration:    travelTime(distance),
				Start:       last,
				End:         point,
			})
			total += distance
		}
		previous = next
	}

	if len(steps) > 0 {
		steps[0].Instruction = "Head towards your destination"
		steps[len(steps)-1].Instruction = "Arrive at your destination"
	}

	return domain.Route{
		Summary:  summary,
		Distance: total,
		Duration: travelTime(total),
		Steps:    steps,
	}
}

func travelTime(metres float64) time.Duration {
	hours := (metres / 1000) / AssumedSpeedKPH
	return time.Duration(hours * float64(time.Hour))
}
