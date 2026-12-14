package routing

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"maplelane/pkg/domain"
)

// GoogleProvider calls the Routes API.
//
// Routes API rather than the Directions API: Google classes Directions as
// legacy, and a key provisioned today is provisioned for this one. The
// shapes differ enough that supporting both would mean two parsers for one
// vendor, so there is one, and the error below names the API to enable if
// the key has not been.
//
// The key stays here, on the server. Shipping it in an app binary puts it on
// somebody's bill the first time the binary is unpacked, and routing through
// the service is what lets the response carry collision history anyway.
//
// # Why this asks for the cheap tier on purpose
//
// Google bills Compute Routes by what the request asks for, not by what it
// returns. Basic requests are Essentials — 10,000 free per month, then $5
// per 1,000. Asking for TRAFFIC_AWARE or TRAFFIC_AWARE_OPTIMAL moves the
// same request to Pro: the free allowance halves to 5,000 and the rate
// doubles to $10 per 1,000.
//
// Google's own sample request sets TRAFFIC_AWARE. Copying that sample is
// therefore a 2x bill and a halved free tier, decided by a line nobody
// reads again. This provider defaults to TRAFFIC_UNAWARE and makes traffic
// an explicit configuration choice that says what it costs in the log.
type GoogleProvider struct {
	apiKey string
	region string
	// trafficAware opts into the Pro tier. Off by default.
	trafficAware bool
	client       *http.Client
	// endpoint is overridden by tests. The Routes API is a single fixed
	// URL in production, so this is not configuration.
	endpoint string
}

func NewGoogleProvider(apiKey, region string, trafficAware bool) *GoogleProvider {
	return &GoogleProvider{
		apiKey:       apiKey,
		region:       strings.ToUpper(strings.TrimSpace(region)),
		trafficAware: trafficAware,
		// A driver is waiting on this, so it fails rather than hangs.
		client:   &http.Client{Timeout: 10 * time.Second},
		endpoint: routesEndpoint,
	}
}

func (p *GoogleProvider) Describe() string {
	tier := "Essentials tier: 10k/month free, then $5 per 1,000"
	if p.trafficAware {
		tier = "PRO tier — traffic-aware: 5k/month free, then $10 per 1,000"
	}
	return "Google Routes API (region " + p.region + "; " + tier + ")"
}

const routesEndpoint = "https://routes.googleapis.com/directions/v2:computeRoutes"

// fieldMask is mandatory on this API, and is also a bill.
//
// Routes API refuses a request without one, and returns everything named in
// it. Naming only what this service uses keeps responses small and keeps
// Maple Lane out of the SKUs attached to fields it would not read —
// toll info and fuel estimates among them.
var fieldMask = strings.Join([]string{
	"routes.distanceMeters",
	"routes.duration",
	"routes.description",
	"routes.polyline.encodedPolyline",
	"routes.legs.steps.distanceMeters",
	"routes.legs.steps.staticDuration",
	"routes.legs.steps.startLocation",
	"routes.legs.steps.endLocation",
	"routes.legs.steps.navigationInstruction",
}, ",")

func (p *GoogleProvider) Routes(
	ctx context.Context, from, to domain.Coordinate,
) ([]domain.Route, error) {
	preference := "TRAFFIC_UNAWARE"
	if p.trafficAware {
		preference = "TRAFFIC_AWARE"
	}

	body, err := json.Marshal(routesRequest{
		Origin:      waypointAt(from),
		Destination: waypointAt(to),
		TravelMode:  "DRIVE",
		// The entire point: with one route there is nothing to compare, and
		// comparison against collision history is what this service adds.
		ComputeAlternativeRoutes: true,
		RoutingPreference:        preference,
		RegionCode:               p.region,
		Units:                    "METRIC",
	})
	if err != nil {
		return nil, fmt.Errorf("build routes request: %w", err)
	}

	request, err := http.NewRequestWithContext(
		ctx, http.MethodPost, p.endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("build routes request: %w", err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Goog-Api-Key", p.apiKey)
	request.Header.Set("X-Goog-FieldMask", fieldMask)

	response, err := p.client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("call routes api: %w", err)
	}
	defer response.Body.Close()

	var payload routesResponse
	if err := json.NewDecoder(response.Body).Decode(&payload); err != nil {
		return nil, fmt.Errorf("decode routes response: %w", err)
	}

	if response.StatusCode != http.StatusOK {
		return nil, googleError(response.StatusCode, payload)
	}

	routes := make([]domain.Route, 0, len(payload.Routes))
	for _, raw := range payload.Routes {
		routes = append(routes, raw.toDomain())
	}
	if len(routes) == 0 {
		// An empty list with a 200 is how this API says "nowhere to drive",
		// which is an answer rather than a failure.
		return nil, ErrNoRoute
	}
	return routes, nil
}

// ErrAPINotEnabled is the first thing that goes wrong with a new key.
var ErrAPINotEnabled = errors.New(
	"the Routes API is not enabled for this key — enable it at " +
		"console.cloud.google.com/apis/library/routes.googleapis.com")

// googleError turns a failure into something an operator can act on.
//
// The three that actually happen with a fresh key are a disabled API, a
// referer/IP restriction that does not include the server, and billing not
// being set up. Each has a different fix and none is guessable from
// "routes api returned 403".
func googleError(status int, payload routesResponse) error {
	message := payload.Error.Message
	switch {
	case strings.Contains(message, "has not been used in project"),
		strings.Contains(message, "is disabled"):
		return fmt.Errorf("%w (%s)", ErrAPINotEnabled, message)
	case status == http.StatusForbidden:
		return fmt.Errorf(
			"routes api refused the key (HTTP 403): %s — check the key's API "+
				"restrictions include Routes API, and that its application "+
				"restriction allows this server's IP", message)
	case status == http.StatusTooManyRequests:
		return fmt.Errorf("routes api quota exhausted (HTTP 429): %s", message)
	default:
		return fmt.Errorf("routes api returned %d: %s", status, message)
	}
}

// MARK: wire types

type routesRequest struct {
	Origin                   waypoint `json:"origin"`
	Destination              waypoint `json:"destination"`
	TravelMode               string   `json:"travelMode"`
	ComputeAlternativeRoutes bool     `json:"computeAlternativeRoutes"`
	RoutingPreference        string   `json:"routingPreference"`
	RegionCode               string   `json:"regionCode,omitempty"`
	Units                    string   `json:"units"`
}

type waypoint struct {
	Location struct {
		LatLng latLng `json:"latLng"`
	} `json:"location"`
}

func waypointAt(c domain.Coordinate) waypoint {
	var w waypoint
	w.Location.LatLng = latLng{Latitude: c.Latitude, Longitude: c.Longitude}
	return w
}

type latLng struct {
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
}

func (c latLng) toDomain() domain.Coordinate {
	return domain.Coordinate{Latitude: c.Latitude, Longitude: c.Longitude}
}

type routesResponse struct {
	Routes []googleRoute `json:"routes"`
	Error  struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
		Status  string `json:"status"`
	} `json:"error"`
}

type googleRoute struct {
	DistanceMeters int    `json:"distanceMeters"`
	Duration       string `json:"duration"`
	// Description is Google's own name for the route — "via ON-403 W" —
	// which is what a driver calls it.
	Description string `json:"description"`
	Polyline    struct {
		EncodedPolyline string `json:"encodedPolyline"`
	} `json:"polyline"`
	Legs []struct {
		Steps []googleStep `json:"steps"`
	} `json:"legs"`
}

type googleStep struct {
	DistanceMeters int    `json:"distanceMeters"`
	StaticDuration string `json:"staticDuration"`
	StartLocation  struct {
		LatLng latLng `json:"latLng"`
	} `json:"startLocation"`
	EndLocation struct {
		LatLng latLng `json:"latLng"`
	} `json:"endLocation"`
	NavigationInstruction struct {
		Maneuver     string `json:"maneuver"`
		Instructions string `json:"instructions"`
	} `json:"navigationInstruction"`
}

func (r googleRoute) toDomain() domain.Route {
	route := domain.Route{
		Summary:  summaryFor(r.Description),
		Distance: float64(r.DistanceMeters),
		Duration: parseDuration(r.Duration),
		Polyline: r.Polyline.EncodedPolyline,
	}

	for _, leg := range r.Legs {
		for _, step := range leg.Steps {
			route.Steps = append(route.Steps, domain.RouteStep{
				Instruction: instructionForGoogle(step),
				Distance:    float64(step.DistanceMeters),
				Duration:    parseDuration(step.StaticDuration),
				// Both ends, always. A step with a zero End makes every
				// segment run from Hamilton to the Atlantic, so hotspot
				// matching finds nothing and an arriving driver is told the
				// road is clear. The OSRM provider shipped that bug once.
				Start: step.StartLocation.LatLng.toDomain(),
				End:   step.EndLocation.LatLng.toDomain(),
			})
		}
	}
	return route
}

// instructionForGoogle prefers Google's sentence and falls back to the
// manoeuvre.
//
// Unlike OSRM, this API writes the instruction itself — "Turn right onto
// York Blvd" — already localised and already plain text, so there is
// nothing to phrase and no HTML to strip. The fallback exists because a
// step may carry a manoeuvre with no sentence, and a blank row in a list a
// driver is reading is worse than a terse one.
func instructionForGoogle(step googleStep) string {
	if sentence := oneLine(step.NavigationInstruction.Instructions); sentence != "" {
		return sentence
	}
	return maneuverWords(step.NavigationInstruction.Maneuver)
}

// oneLine flattens Google's multi-line instructions.
//
// The API appends road conditions on their own line — "Head east toward E
// Service Rd\nRestricted usage road" — which renders as a mangled block in
// a list and reads as one run-on sentence when spoken. Joining with a
// separator keeps the warning (it is worth keeping: a restricted road is
// exactly the kind of thing a driver wants told) while making it one row.
func oneLine(instruction string) string {
	parts := strings.FieldsFunc(instruction, func(r rune) bool {
		return r == '\n' || r == '\r'
	})
	cleaned := make([]string, 0, len(parts))
	for _, part := range parts {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			cleaned = append(cleaned, trimmed)
		}
	}
	return strings.Join(cleaned, " — ")
}

func maneuverWords(maneuver string) string {
	switch maneuver {
	case "DEPART":
		return "Start"
	case "DESTINATION":
		return "Arrive at your destination"
	case "MERGE":
		return "Merge"
	case "STRAIGHT", "NAME_CHANGE":
		return "Continue"
	case "":
		return "Continue"
	}

	// TURN_SLIGHT_LEFT -> "Turn slight left"; RAMP_RIGHT -> "Ramp right".
	words := strings.Split(strings.ToLower(maneuver), "_")
	words[0] = strings.ToUpper(words[0][:1]) + words[0][1:]
	return strings.Join(words, " ")
}

// summaryFor normalises Google's route description into the app's wording.
//
// Google returns "ON-403 W" or sometimes "via ON-403 W" depending on the
// route; the apps render whatever arrives, so the "via" is applied here
// once rather than conditionally in three clients.
func summaryFor(description string) string {
	description = strings.TrimSpace(description)
	if description == "" {
		return "Route"
	}
	if strings.HasPrefix(strings.ToLower(description), "via ") {
		return description
	}
	return "via " + description
}

// parseDuration reads the protobuf duration format: seconds with a suffix.
//
// "165s". Go's time.ParseDuration handles that, but not the fractional
// form this API can emit for short steps ("1.5s" parses, "0s" parses), so
// the fallback keeps a malformed value from becoming an error for a field
// that is only ever an estimate.
func parseDuration(value string) time.Duration {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0
	}
	if parsed, err := time.ParseDuration(value); err == nil {
		return parsed
	}
	if seconds, err := strconv.ParseFloat(strings.TrimSuffix(value, "s"), 64); err == nil {
		return time.Duration(seconds * float64(time.Second))
	}
	return 0
}
