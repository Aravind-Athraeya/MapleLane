// Package drive serves the one question the Drive screen asks: what is around
// me, and what is the single most important thing to say about it.
//
// This package owns the priority rule that used to live in Swift and Kotlin
// simultaneously. Drive mode is glanced at, not read, so the decision of which
// advisory wins is made here and the apps render the answer.
package drive

import (
	"net/http"

	"maplelane/pkg/domain"
	"maplelane/pkg/hotspots"
	"maplelane/pkg/httpx"
	"maplelane/pkg/nearby"
)

// SearchRadiusMetres is wide enough to pick up everyone on the road you are
// on, matching what LoadDriveSituationUseCase used to request.
const SearchRadiusMetres = 1_500.0

// AdvisoryResponse is the one thing worth saying.
type AdvisoryResponse struct {
	// Kind is which of the three situations applies.
	Kind string `json:"kind" example:"caution_nearby" enums:"clear,caution_nearby,hotspot_ahead"`
	// Headline is the two or three words above the message.
	Headline string `json:"headline" example:"Learner nearby"`
	// Message is the sentence to show. Phrasing lives on the server so all
	// three clients say the same thing, and so copy can be corrected without
	// an app release.
	Message string `json:"message" example:"Give extra space. Expect hesitation at merges and lights."`
	// Driver is set when kind is caution_nearby.
	Driver *nearby.NearbyDriverResponse `json:"driver,omitempty"`
	// Hotspot is set when kind is hotspot_ahead.
	Hotspot *hotspots.HotspotResponse `json:"hotspot,omitempty"`
	// DistanceMetres is set when kind is hotspot_ahead.
	DistanceMetres *int `json:"distance_metres,omitempty" example:"420"`
} // @name AdvisoryResponse

// LaneGroupResponse is one lane's worth of traffic, furthest ahead first.
type LaneGroupResponse struct {
	Lane        string                        `json:"lane" example:"right" enums:"left,centre,right"`
	LaneDisplay string                        `json:"lane_display_name" example:"Right"`
	Drivers     []nearby.NearbyDriverResponse `json:"drivers"`
} // @name LaneGroupResponse

// DriveSituationResponse is everything Drive mode needs, in one call.
//
// The view model asks one question and gets one answer, including which
// advisory to show and how the traffic groups into lanes — so the glanceable
// screen never has to work anything out.
type DriveSituationResponse struct {
	Advisory AdvisoryResponse              `json:"advisory"`
	Lanes    []LaneGroupResponse           `json:"lanes"`
	Drivers  []nearby.NearbyDriverResponse `json:"drivers"`
	// ApproachingHotspot is the nearest hotspot, present whether or not it
	// won the advisory, so the screen can show it quietly.
	ApproachingHotspot      *hotspots.HotspotResponse `json:"approaching_hotspot,omitempty"`
	DistanceToHotspotMetres *float64                  `json:"distance_to_hotspot_metres,omitempty" example:"420.5"`
} // @name DriveSituationResponse

// GetDriveSituation assembles the Drive screen.
//
// @Summary      Get the current drive situation
// @Description  Returns the drivers around you grouped into lanes, the nearest collision hotspot, and the single advisory that wins. The priority rule is applied here: a high-severity hotspot within 600m outranks a nearby learner, and band matters more than which car is closest. Nearby drivers carry bands only — no scores cross the wire.
// @Tags         Drive
// @Produce      json
// @Param        lat         query     number  false  "Your latitude"   default(43.1566)
// @Param        lon         query     number  false  "Your longitude"  default(-79.9242)
// @Param        exclude_id  query     string  false  "Your own driver ID, so you are not shown to yourself"  format(uuid)
// @Success      200         {object}  DriveSituationResponse
// @Failure      400         {object}  ErrorResponse  "Bad coordinate"
// @Failure      500         {object}  ErrorResponse
// @Router       /drive-situation [get]
func GetDriveSituation(
	w http.ResponseWriter,
	r *http.Request,
	nearbyStore *nearby.Store,
	hotspotStore *hotspots.Store,
) {
	coordinate, ok := httpx.Coordinates(w, r)
	if !ok {
		return
	}

	drivers, err := nearbyStore.Drivers(
		r.Context(), coordinate, SearchRadiusMetres, r.URL.Query().Get("exclude_id"),
	)
	if err != nil {
		httpx.DomainError(w, err)
		return
	}

	near, err := hotspotStore.Near(r.Context(), coordinate, SearchRadiusMetres)
	if err != nil {
		httpx.DomainError(w, err)
		return
	}

	// The nearest hotspot, which is not necessarily the most dangerous one.
	var (
		nearest         *hotspots.Hotspot
		nearestDistance float64
	)
	for i := range near {
		distance := coordinate.DistanceTo(near[i].Coordinate)
		if nearest == nil || distance < nearestDistance {
			nearest, nearestDistance = &near[i], distance
		}
	}

	situation := domain.DriveSituation{NearbyDrivers: drivers}
	if nearest != nil {
		hotspot := nearest.CollisionHotspot
		situation.ApproachingHotspot = &hotspot
		situation.DistanceToHotspotMetres = &nearestDistance
	}

	response := DriveSituationResponse{
		Advisory: newAdvisoryResponse(situation.Advisory(), nearest),
		Lanes:    newLaneGroups(situation),
		Drivers:  newDriverList(drivers),
	}

	if nearest != nil {
		hotspotResponse := hotspots.NewHotspotResponse(*nearest)
		distance := nearestDistance
		hotspotResponse.DistanceMetres = &distance
		response.ApproachingHotspot = &hotspotResponse
		response.DistanceToHotspotMetres = &distance
	}

	httpx.JSON(w, http.StatusOK, response)
}

func newAdvisoryResponse(
	advisory domain.Advisory, nearest *hotspots.Hotspot,
) AdvisoryResponse {
	response := AdvisoryResponse{
		Kind:     string(advisory.Kind),
		Headline: advisory.Headline(),
		Message:  advisory.Message(),
	}

	if advisory.Driver != nil {
		driver := nearby.NewNearbyDriverResponse(*advisory.Driver)
		response.Driver = &driver
	}

	if advisory.Kind == domain.AdvisoryHotspotAhead && nearest != nil {
		hotspot := hotspots.NewHotspotResponse(*nearest)
		response.Hotspot = &hotspot
		distance := advisory.DistanceMetres
		response.DistanceMetres = &distance
	}

	return response
}

// newLaneGroups groups the traffic the way the Drive screen draws it, so the
// client renders three columns without doing the grouping itself.
func newLaneGroups(situation domain.DriveSituation) []LaneGroupResponse {
	groups := make([]LaneGroupResponse, 0, len(domain.AllLanes))
	for _, lane := range domain.AllLanes {
		groups = append(groups, LaneGroupResponse{
			Lane:        string(lane),
			LaneDisplay: lane.DisplayName(),
			Drivers:     newDriverList(situation.DriversInLane(lane)),
		})
	}
	return groups
}

func newDriverList(drivers []domain.NearbyDriver) []nearby.NearbyDriverResponse {
	out := make([]nearby.NearbyDriverResponse, 0, len(drivers))
	for _, d := range drivers {
		out = append(out, nearby.NewNearbyDriverResponse(d))
	}
	return out
}
