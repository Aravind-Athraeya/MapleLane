package hotspots

import (
	"net/http"

	"maplelane/pkg/httpx"
)

// DefaultRadiusMetres matches the radius the apps used to pass.
const DefaultRadiusMetres = 1_500.0

// CoordinateResponse is a point on the map.
type CoordinateResponse struct {
	Latitude  float64 `json:"latitude" example:"43.2086"`
	Longitude float64 `json:"longitude" example:"-79.8850"`
} // @name CoordinateResponse

// PeakWindowResponse is the worst two-hour window. Absent when nothing has
// happened or the hourly buckets are malformed.
type PeakWindowResponse struct {
	StartHour int `json:"start_hour" example:"16"`
	EndHour   int `json:"end_hour" example:"18"`
	Count     int `json:"count" example:"11"`
} // @name PeakWindowResponse

// HotspotResponse is a place where collisions keep happening.
//
// Severity, collisions per year, rear-end share and the peak window are all
// computed here. The apps used to each derive them; now they render them.
type HotspotResponse struct {
	ID                string             `json:"id"`
	Name              string             `json:"name" example:"Upper James St & Rymal Rd W"`
	Municipality      string             `json:"municipality" example:"Hamilton, ON"`
	Coordinate        CoordinateResponse `json:"coordinate"`
	YearsOfData       int                `json:"years_of_data" example:"3"`
	TotalCollisions   int                `json:"total_collisions" example:"48"`
	RearEndCollisions int                `json:"rear_end_collisions" example:"32"`
	// CollisionsByHour holds 24 buckets, index 0 is midnight.
	CollisionsByHour  []int               `json:"collisions_by_hour"`
	CollisionsPerYear float64             `json:"collisions_per_year" example:"16"`
	RearEndShare      float64             `json:"rear_end_share" example:"0.6666666666666666"`
	Severity          string              `json:"severity" example:"high" enums:"low,moderate,high"`
	SeverityDisplay   string              `json:"severity_display_name" example:"Hotspot"`
	PeakWindow        *PeakWindowResponse `json:"peak_window,omitempty"`
	// IsPlaceholder is true while the figures are invented. Every screen
	// showing a number from this service must say so while this is true.
	IsPlaceholder bool `json:"is_placeholder" example:"true"`
	// DistanceMetres is set only on the /hotspots/near response.
	DistanceMetres *float64 `json:"distance_metres,omitempty" example:"420.5"`
} // @name HotspotResponse

func NewHotspotResponse(h Hotspot) HotspotResponse {
	response := HotspotResponse{
		ID:           h.ID,
		Name:         h.Name,
		Municipality: h.Municipality,
		Coordinate: CoordinateResponse{
			Latitude:  h.Coordinate.Latitude,
			Longitude: h.Coordinate.Longitude,
		},
		YearsOfData:       h.YearsOfData,
		TotalCollisions:   h.TotalCollisions,
		RearEndCollisions: h.RearEndCollisions,
		CollisionsByHour:  h.CollisionsByHour,
		CollisionsPerYear: h.CollisionsPerYear(),
		RearEndShare:      h.RearEndShare(),
		Severity:          string(h.Severity()),
		SeverityDisplay:   h.Severity().DisplayName(),
		IsPlaceholder:     h.IsPlaceholder,
	}

	if window, ok := h.PeakWindow(); ok {
		response.PeakWindow = &PeakWindowResponse{
			StartHour: window.StartHour,
			EndHour:   window.EndHour,
			Count:     window.Count,
		}
	}

	return response
}

// ListHotspots returns every known hotspot, most dangerous first.
//
// @Summary      List collision hotspots
// @Description  Returns every hotspot ordered most dangerous first — severity leads, then raw collision count. A list sorted by distance buries the thing you most need to know, so the ordering is decided here rather than left to each client. Severity, collisions per year, rear-end share and the worst two-hour window are all computed server-side.
// @Tags         Hotspots
// @Produce      json
// @Success      200  {array}   HotspotResponse
// @Failure      500  {object}  ErrorResponse
// @Router       /hotspots [get]
func ListHotspots(w http.ResponseWriter, r *http.Request, store *Store) {
	hotspots, err := store.All(r.Context())
	if err != nil {
		httpx.DomainError(w, err)
		return
	}

	out := make([]HotspotResponse, 0, len(hotspots))
	for _, h := range hotspots {
		out = append(out, NewHotspotResponse(h))
	}
	httpx.JSON(w, http.StatusOK, out)
}

// ListNearbyHotspots returns hotspots within a radius, most dangerous first.
//
// @Summary      List hotspots near a point
// @Description  Returns hotspots within radius_m of a coordinate, most dangerous first, each carrying its distance from the point. Defaults to Mount Hope and 1500m, matching what the apps used to request.
// @Tags         Hotspots
// @Produce      json
// @Param        lat       query     number  false  "Latitude"   default(43.1566)
// @Param        lon       query     number  false  "Longitude"  default(-79.9242)
// @Param        radius_m  query     number  false  "Search radius in metres"  default(1500)
// @Success      200       {array}   HotspotResponse
// @Failure      400       {object}  ErrorResponse  "Bad coordinate or radius"
// @Failure      500       {object}  ErrorResponse
// @Router       /hotspots/near [get]
func ListNearbyHotspots(w http.ResponseWriter, r *http.Request, store *Store) {
	coordinate, ok := httpx.Coordinates(w, r)
	if !ok {
		return
	}
	radius, ok := httpx.RadiusMetres(w, r, DefaultRadiusMetres)
	if !ok {
		return
	}

	hotspots, err := store.Near(r.Context(), coordinate, radius)
	if err != nil {
		httpx.DomainError(w, err)
		return
	}

	out := make([]HotspotResponse, 0, len(hotspots))
	for _, h := range hotspots {
		response := NewHotspotResponse(h)
		distance := coordinate.DistanceTo(h.Coordinate)
		response.DistanceMetres = &distance
		out = append(out, response)
	}
	httpx.JSON(w, http.StatusOK, out)
}
