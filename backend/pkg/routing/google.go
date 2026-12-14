package routing

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"maplelane/pkg/domain"
)

// GoogleProvider calls the Directions API.
//
// Not exercised yet — there is no key, and the local provider is the default.
// Written in full rather than left as a TODO so the switch is a config change
// on the day a key exists, and so the Provider interface was designed against
// a real second implementation rather than an intention.
//
// The key stays here, on the server. Shipping it in an app binary puts it on
// somebody's bill the first time the binary is unpacked, and routing through
// the service is what lets the response carry collision history anyway.
type GoogleProvider struct {
	apiKey string
	region string
	client *http.Client
}

func NewGoogleProvider(apiKey, region string) *GoogleProvider {
	return &GoogleProvider{
		apiKey: apiKey,
		region: region,
		// A driver is waiting on this, so it fails rather than hangs.
		client: &http.Client{Timeout: 10 * time.Second},
	}
}

func (p *GoogleProvider) Describe() string {
	return "Google Directions API (region " + p.region + ")"
}

const directionsEndpoint = "https://maps.googleapis.com/maps/api/directions/json"

func (p *GoogleProvider) Routes(
	ctx context.Context, from, to domain.Coordinate,
) ([]domain.Route, error) {
	query := url.Values{}
	query.Set("origin", coordinate(from))
	query.Set("destination", coordinate(to))
	query.Set("mode", "driving")
	// Alternatives are the entire point: with one route there is nothing to
	// compare, and comparison is what this service adds.
	query.Set("alternatives", "true")
	query.Set("region", p.region)
	query.Set("key", p.apiKey)

	request, err := http.NewRequestWithContext(ctx, http.MethodGet,
		directionsEndpoint+"?"+query.Encode(), nil)
	if err != nil {
		return nil, fmt.Errorf("build directions request: %w", err)
	}

	response, err := p.client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("call directions api: %w", err)
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("directions api returned %d", response.StatusCode)
	}

	var payload directionsResponse
	if err := json.NewDecoder(response.Body).Decode(&payload); err != nil {
		return nil, fmt.Errorf("decode directions response: %w", err)
	}

	switch payload.Status {
	case "OK":
	case "ZERO_RESULTS":
		return nil, ErrNoRoute
	default:
		// The message is Google's and may name the key's problem, so it goes
		// to the caller's error rather than to a driver's screen.
		return nil, fmt.Errorf("directions api: %s: %s", payload.Status, payload.ErrorMessage)
	}

	routes := make([]domain.Route, 0, len(payload.Routes))
	for _, raw := range payload.Routes {
		routes = append(routes, raw.toDomain())
	}
	if len(routes) == 0 {
		return nil, ErrNoRoute
	}
	return routes, nil
}

func coordinate(c domain.Coordinate) string {
	return strconv.FormatFloat(c.Latitude, 'f', 6, 64) + "," +
		strconv.FormatFloat(c.Longitude, 'f', 6, 64)
}

// The slice of the Directions response this service uses.

type directionsResponse struct {
	Status       string            `json:"status"`
	ErrorMessage string            `json:"error_message"`
	Routes       []directionsRoute `json:"routes"`
}

type directionsRoute struct {
	Summary          string `json:"summary"`
	OverviewPolyline struct {
		Points string `json:"points"`
	} `json:"overview_polyline"`
	Legs []struct {
		Distance struct {
			Value float64 `json:"value"`
		} `json:"distance"`
		Duration struct {
			Value float64 `json:"value"`
		} `json:"duration"`
		Steps []struct {
			HTMLInstructions string `json:"html_instructions"`
			Distance         struct {
				Value float64 `json:"value"`
			} `json:"distance"`
			Duration struct {
				Value float64 `json:"value"`
			} `json:"duration"`
			StartLocation latLng `json:"start_location"`
			EndLocation   latLng `json:"end_location"`
		} `json:"steps"`
	} `json:"legs"`
}

type latLng struct {
	Lat float64 `json:"lat"`
	Lng float64 `json:"lng"`
}

func (c latLng) toDomain() domain.Coordinate {
	return domain.Coordinate{Latitude: c.Lat, Longitude: c.Lng}
}

func (r directionsRoute) toDomain() domain.Route {
	route := domain.Route{
		Summary:  r.Summary,
		Polyline: r.OverviewPolyline.Points,
	}

	for _, leg := range r.Legs {
		route.Distance += leg.Distance.Value
		route.Duration += time.Duration(leg.Duration.Value) * time.Second

		for _, step := range leg.Steps {
			route.Steps = append(route.Steps, domain.RouteStep{
				// Google sends HTML. Stripping it here keeps markup out of
				// three clients and out of anything that reads an
				// instruction aloud.
				Instruction: stripHTML(step.HTMLInstructions),
				Distance:    step.Distance.Value,
				Duration:    time.Duration(step.Duration.Value) * time.Second,
				Start:       step.StartLocation.toDomain(),
				End:         step.EndLocation.toDomain(),
			})
		}
	}
	return route
}

// stripHTML removes the tags Google puts in its instructions.
//
// A small hand-rolled scanner rather than a parser: the input is a short
// instruction with <b> and <div> in it, and the output is spoken aloud or
// shown as plain text, so anything left over is cosmetic rather than a
// vector. Entities are decoded for the handful Google actually emits.
func stripHTML(s string) string {
	var out []rune
	depth := 0
	for _, r := range s {
		switch {
		case r == '<':
			depth++
		case r == '>':
			if depth > 0 {
				depth--
			}
		case depth == 0:
			out = append(out, r)
		}
	}
	return decodeEntities(string(out))
}

func decodeEntities(s string) string {
	replacements := []struct{ from, to string }{
		{"&nbsp;", " "},
		{"&amp;", "&"},
		{"&lt;", "<"},
		{"&gt;", ">"},
		{"&quot;", `"`},
		{"&#39;", "'"},
	}
	for _, r := range replacements {
		s = replaceAll(s, r.from, r.to)
	}
	return s
}

func replaceAll(s, from, to string) string {
	for {
		index := indexOf(s, from)
		if index < 0 {
			return s
		}
		s = s[:index] + to + s[index+len(from):]
	}
}

func indexOf(s, substr string) int {
	for i := 0; i+len(substr) <= len(s); i++ {
		if s[i:i+len(substr)] == substr {
			return i
		}
	}
	return -1
}
