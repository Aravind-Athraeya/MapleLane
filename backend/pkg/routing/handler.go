package routing

import (
	"context"
	"errors"
	"log"
	"net/http"
	"strconv"
	"time"

	"maplelane/pkg/domain"
	"maplelane/pkg/httpx"
)

// HotspotSource is the slice of the hotspots store this package needs.
type HotspotSource interface {
	Near(ctx context.Context, coordinate domain.Coordinate, radiusMetres float64) ([]domain.CollisionHotspot, error)
}

// CoordinateResponse is a point on the map.
type CoordinateResponse struct {
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
} // @name RouteCoordinateResponse

// StepResponse is one instruction.
type StepResponse struct {
	Instruction     string             `json:"instruction" example:"Turn right onto Rymal Rd W"`
	DistanceMetres  float64            `json:"distance_metres" example:"400"`
	DurationSeconds int                `json:"duration_seconds" example:"45"`
	Start           CoordinateResponse `json:"start"`
	End             CoordinateResponse `json:"end"`
} // @name StepResponse

// HazardResponse is a hotspot on the route, and when you reach it.
type HazardResponse struct {
	Name         string             `json:"name" example:"Upper James St & Rymal Rd W"`
	Coordinate   CoordinateResponse `json:"coordinate"`
	Severity     string             `json:"severity" example:"high" enums:"low,moderate,high"`
	SeverityName string             `json:"severity_display_name" example:"Hotspot"`
	// DistanceAlongRouteMetres is how far into the drive this is.
	DistanceAlongRouteMetres float64 `json:"distance_along_route_metres" example:"5400"`
	// ArrivalAt is when you would be there.
	ArrivalAt time.Time `json:"arrival_at"`
	// InPeakWindow is the point of the whole feature: whether you arrive
	// during the two hours this junction is at its worst.
	InPeakWindow    bool   `json:"in_peak_window" example:"true"`
	PeakWindowLabel string `json:"peak_window_label,omitempty" example:"16:00-18:00"`
	TotalCollisions int    `json:"total_collisions" example:"48"`
	IsPlaceholder   bool   `json:"is_placeholder" example:"true"`
} // @name HazardResponse

// RouteResponse is one way of getting there, with its collision history.
type RouteResponse struct {
	Summary         string           `json:"summary" example:"via Upper James St"`
	DistanceMetres  float64          `json:"distance_metres" example:"14200"`
	DurationSeconds int              `json:"duration_seconds" example:"1320"`
	Polyline        string           `json:"polyline,omitempty"`
	Steps           []StepResponse   `json:"steps"`
	Hazards         []HazardResponse `json:"hazards"`
	HighSeverity    int              `json:"high_severity_count" example:"1"`
	InPeakWindow    int              `json:"peak_window_count" example:"1"`
} // @name RouteResponse

// RoutesResponse is the set of options, least risky first.
type RoutesResponse struct {
	Routes []RouteResponse `json:"routes"`
	// IsApproximate is true when no Maps key is configured and the geometry
	// is a straight-line estimate. A client must not present an approximate
	// route as turn-by-turn directions.
	IsApproximate bool      `json:"is_approximate" example:"true"`
	Provider      string    `json:"provider" example:"straight-line estimates (no Maps key configured)"`
	DepartAt      time.Time `json:"depart_at"`
} // @name RoutesResponse

// PlanRoute returns routes scored against collision history.
//
// @Summary      Plan a route
// @Description  Returns driving routes from one point to another, each annotated with the collision hotspots it passes and **the time you would reach them**. A junction you pass at 06:00 is a different proposition from the same junction at 17:00, and no map app knows the difference because none holds the hourly distribution. Routes come back least risky first, with the fastest still offered. Without a Maps key the geometry is a labelled straight-line estimate so the rest of the feature still works.
// @Tags         Routing
// @Produce      json
// @Param        from_lat   query     number  true   "Start latitude"
// @Param        from_lon   query     number  true   "Start longitude"
// @Param        to_lat     query     number  true   "Destination latitude"
// @Param        to_lon     query     number  true   "Destination longitude"
// @Param        depart_at  query     string  false  "RFC3339 departure time. Defaults to now."
// @Success      200        {object}  RoutesResponse
// @Failure      400        {object}  ErrorResponse  "Missing or bad coordinates"
// @Failure      404        {object}  ErrorResponse  "No route between those points"
// @Failure      502        {object}  ErrorResponse  "The routing provider failed"
// @Router       /routes [get]
func PlanRoute(w http.ResponseWriter, r *http.Request, provider Provider, hotspots HotspotSource) {
	from, ok := point(w, r, "from_lat", "from_lon")
	if !ok {
		return
	}
	to, ok := point(w, r, "to_lat", "to_lon")
	if !ok {
		return
	}

	departAt := time.Now()
	if raw := r.URL.Query().Get("depart_at"); raw != "" {
		parsed, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			httpx.Error(w, http.StatusBadRequest, httpx.CodeBadRequest,
				"depart_at must be an RFC3339 timestamp")
			return
		}
		departAt = parsed
	}

	routes, err := provider.Routes(r.Context(), from, to)
	if errors.Is(err, ErrNoRoute) {
		httpx.Error(w, http.StatusNotFound, httpx.CodeNotFound,
			"No driving route between those points.")
		return
	}
	if err != nil {
		// The driver gets a sentence they can act on, which is "try again".
		// The operator gets the vendor's own diagnosis, which is the only
		// thing that distinguishes a disabled API from a key restriction
		// from an exhausted quota — three different fixes behind one 502.
		// The provider is responsible for keeping the key out of this.
		log.Printf("routing: %v", err)
		httpx.Error(w, http.StatusBadGateway, httpx.CodeInternal,
			"Could not plan a route just now.")
		return
	}

	// A radius around the midpoint wide enough to cover any of the routes.
	// Cheap because the hotspot table is small; revisit with a bounding box
	// when it holds all of Ontario.
	midpoint := domain.Coordinate{
		Latitude:  (from.Latitude + to.Latitude) / 2,
		Longitude: (from.Longitude + to.Longitude) / 2,
	}
	radius := from.DistanceTo(to) + 5_000

	nearby, err := hotspots.Near(r.Context(), midpoint, radius)
	if err != nil {
		httpx.DomainError(w, err)
		return
	}

	scored := domain.ScoreRoutes(routes, nearby, departAt)
	domain.SortRoutesBySafety(scored)

	out := make([]RouteResponse, 0, len(scored))
	for _, route := range scored {
		out = append(out, newRouteResponse(route))
	}

	httpx.JSON(w, http.StatusOK, RoutesResponse{
		Routes:        out,
		IsApproximate: isApproximate(provider),
		Provider:      provider.Describe(),
		DepartAt:      departAt,
	})
}

func isApproximate(provider Provider) bool {
	_, straight := provider.(*StraightLineProvider)
	return straight
}

func newRouteResponse(route domain.ScoredRoute) RouteResponse {
	steps := make([]StepResponse, 0, len(route.Steps))
	for _, step := range route.Steps {
		steps = append(steps, StepResponse{
			Instruction:     step.Instruction,
			DistanceMetres:  step.Distance,
			DurationSeconds: int(step.Duration.Seconds()),
			Start:           CoordinateResponse{step.Start.Latitude, step.Start.Longitude},
			End:             CoordinateResponse{step.End.Latitude, step.End.Longitude},
		})
	}

	hazards := make([]HazardResponse, 0, len(route.Hazards))
	for _, hazard := range route.Hazards {
		response := HazardResponse{
			Name: hazard.Hotspot.Name,
			Coordinate: CoordinateResponse{
				hazard.Hotspot.Coordinate.Latitude, hazard.Hotspot.Coordinate.Longitude,
			},
			Severity:                 string(hazard.Hotspot.Severity()),
			SeverityName:             hazard.Hotspot.Severity().DisplayName(),
			DistanceAlongRouteMetres: hazard.DistanceAlongRouteMetres,
			ArrivalAt:                hazard.ArrivalAt,
			InPeakWindow:             hazard.InPeakWindow,
			TotalCollisions:          hazard.Hotspot.TotalCollisions,
			IsPlaceholder:            true,
		}
		if window, ok := hazard.Hotspot.PeakWindow(); ok {
			response.PeakWindowLabel = label(window.StartHour) + "-" + label(window.EndHour)
		}
		hazards = append(hazards, response)
	}

	return RouteResponse{
		Summary:         route.Summary,
		DistanceMetres:  route.Distance,
		DurationSeconds: int(route.Duration.Seconds()),
		Polyline:        route.Polyline,
		Steps:           steps,
		Hazards:         hazards,
		HighSeverity:    route.HighSeverityCount(),
		InPeakWindow:    route.PeakWindowCount(),
	}
}

func label(hour int) string {
	if hour < 10 {
		return "0" + strconv.Itoa(hour) + ":00"
	}
	return strconv.Itoa(hour) + ":00"
}

func point(w http.ResponseWriter, r *http.Request, latKey, lonKey string) (domain.Coordinate, bool) {
	query := r.URL.Query()

	lat, err := strconv.ParseFloat(query.Get(latKey), 64)
	if err != nil || lat < -90 || lat > 90 {
		httpx.Error(w, http.StatusBadRequest, httpx.CodeBadRequest,
			latKey+" must be a number between -90 and 90")
		return domain.Coordinate{}, false
	}
	lon, err := strconv.ParseFloat(query.Get(lonKey), 64)
	if err != nil || lon < -180 || lon > 180 {
		httpx.Error(w, http.StatusBadRequest, httpx.CodeBadRequest,
			lonKey+" must be a number between -180 and 180")
		return domain.Coordinate{}, false
	}
	return domain.Coordinate{Latitude: lat, Longitude: lon}, true
}
