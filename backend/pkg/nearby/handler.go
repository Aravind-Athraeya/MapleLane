package nearby

import (
	"net/http"

	"maplelane/pkg/domain"
	"maplelane/pkg/httpx"
)

// DefaultRadiusMetres is wide enough to pick up everyone on the road you are
// on. Narrowing it would silently hide cars: whether a driver is close enough
// to act on is decided by relative_distance_metres, which is traffic position,
// not distance from a point on a map.
const DefaultRadiusMetres = 1_500.0

// CoordinateResponse is a point on the map.
type CoordinateResponse struct {
	Latitude  float64 `json:"latitude" example:"43.1597"`
	Longitude float64 `json:"longitude" example:"-79.9229"`
} // @name NearbyCoordinateResponse

// NearbyDriverResponse is another Maple Lane driver on the road around you.
//
// This struct is the privacy model written as a wire format. It carries a band
// and a licence class and **no score**, so another driver's exact number does
// not merely go unrendered on a screen: it never leaves this process.
//
// On iOS and Android the same guarantee was enforced by the type system, which
// was only ever as strong as the client build — a modified app could have
// rendered any field the server sent. Here it is enforced at the boundary,
// which is strictly stronger: a client cannot display what was never
// serialised.
//
// If a future change adds a score field to this struct, that change is the
// bug. TestNearbyDriverResponseCarriesNoScore will fail, and it is right.
type NearbyDriverResponse struct {
	// ID is a per-drive pseudonym, not a durable identity. It is stable for
	// the length of one drive so a car can be addressed at a junction, and is
	// retired when that drive ends so the same car cannot be recognised
	// tomorrow. Storing it to recognise someone later will not work, which is
	// the point.
	ID             string             `json:"id"`
	Band           string             `json:"band" example:"learning" enums:"learning,building,established,seasoned"`
	BandDisplay    string             `json:"band_display_name" example:"Learning"`
	BandGuidance   string             `json:"band_guidance" example:"Give extra space. Expect hesitation at merges and lights."`
	LicenceClass   string             `json:"licence_class" example:"g1" enums:"g1,g2,g"`
	LicenceDisplay string             `json:"licence_display_name" example:"G1"`
	Coordinate     CoordinateResponse `json:"coordinate"`
	Lane           string             `json:"lane" example:"right" enums:"left,centre,right"`
	LaneDisplay    string             `json:"lane_display_name" example:"Right"`
	// Vehicle is the opt-in descriptor for this drive, absent when the driver
	// shared none.
	Vehicle *VehicleResponse `json:"vehicle,omitempty"`
	// Describes is how to refer to this driver out loud: "the silver sedan",
	// or "the driver on your left" when they shared no descriptor. Phrased
	// here so all three clients say the same thing.
	Describes string `json:"describes" example:"the silver sedan"`
	// RelativeDistanceMetres is metres ahead of you. Negative means behind.
	RelativeDistanceMetres float64 `json:"relative_distance_metres" example:"34"`
	// IsImmediate is true when this driver is close enough to matter for a
	// lane decision. Computed here so all three clients agree on the threshold.
	IsImmediate bool `json:"is_immediate" example:"true"`
	IsAhead     bool `json:"is_ahead" example:"true"`
} // @name NearbyDriverResponse

// VehicleResponse is the opt-in "silver sedan" descriptor.
type VehicleResponse struct {
	Colour string `json:"colour" example:"silver" enums:"silver,white,black,grey,blue,red"`
	Body   string `json:"body" example:"sedan" enums:"sedan,hatchback,suv,pickup,van"`
} // @name VehicleResponse

// NewNearbyDriverResponse projects the domain value onto the wire.
func NewNearbyDriverResponse(d domain.NearbyDriver) NearbyDriverResponse {
	var vehicle *VehicleResponse
	if d.Vehicle != nil {
		vehicle = &VehicleResponse{
			Colour: string(d.Vehicle.Colour),
			Body:   string(d.Vehicle.Body),
		}
	}

	return NearbyDriverResponse{
		ID:             d.SessionID,
		Vehicle:        vehicle,
		Describes:      d.Describe(),
		Band:           string(d.Band),
		BandDisplay:    d.Band.DisplayName(),
		BandGuidance:   d.Band.Guidance(),
		LicenceClass:   string(d.LicenceClass),
		LicenceDisplay: d.LicenceClass.DisplayName(),
		Coordinate: CoordinateResponse{
			Latitude:  d.Coordinate.Latitude,
			Longitude: d.Coordinate.Longitude,
		},
		Lane:                   string(d.Lane),
		LaneDisplay:            d.Lane.DisplayName(),
		RelativeDistanceMetres: d.RelativeDistanceMetres,
		IsImmediate:            d.IsImmediate(),
		IsAhead:                d.IsAhead(),
	}
}

// ListNearbyDrivers returns the drivers broadcasting around a point.
//
// @Summary      List nearby drivers
// @Description  Returns the other Maple Lane drivers currently broadcasting within radius_m, nearest first. Each carries an experience band and a licence class and **no score** — another driver's exact number is never serialised, so no client, modified or otherwise, can display it. The `id` is a per-drive pseudonym, not a durable identity: it is retired when that drive ends, so logging it does not let you recognise the same driver tomorrow. Stale broadcasts are excluded: a position that has expired is not a position.
// @Tags         Nearby Drivers
// @Produce      json
// @Param        lat        query     number  false  "Your latitude"   default(43.1566)
// @Param        lon        query     number  false  "Your longitude"  default(-79.9242)
// @Param        radius_m   query     number  false  "Search radius in metres"  default(1500)
// @Param        exclude_session_id query string false "Your own drive session ID, so you are not shown to yourself"  format(uuid)
// @Success      200        {array}   NearbyDriverResponse
// @Failure      400        {object}  ErrorResponse  "Bad coordinate or radius"
// @Failure      500        {object}  ErrorResponse
// @Router       /nearby-drivers [get]
func ListNearbyDrivers(w http.ResponseWriter, r *http.Request, store *Store) {
	coordinate, ok := httpx.Coordinates(w, r)
	if !ok {
		return
	}
	radius, ok := httpx.RadiusMetres(w, r, DefaultRadiusMetres)
	if !ok {
		return
	}

	drivers, err := store.Drivers(
		r.Context(), coordinate, radius, r.URL.Query().Get("exclude_session_id"),
	)
	if err != nil {
		httpx.DomainError(w, err)
		return
	}

	out := make([]NearbyDriverResponse, 0, len(drivers))
	for _, d := range drivers {
		out = append(out, NewNearbyDriverResponse(d))
	}
	httpx.JSON(w, http.StatusOK, out)
}
