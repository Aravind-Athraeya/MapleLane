package routing

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"maplelane/pkg/domain"
)

// OSRMProvider routes over OpenStreetMap data.
//
// The third option between "a straight line" and "a bill". OSRM is open
// source, the map data is OpenStreetMap, and neither asks for an API key or
// a billing account. The road network it returns for Hamilton is the real
// one — Highway 6 onto the 403, Main Street West, York Boulevard — not an
// approximation.
//
// Two ways to run it, and the difference matters more than the code does:
//
//   - The public demo server at router.project-osrm.org. Free, no key, and
//     explicitly not for production: no uptime guarantee and a request rate
//     meant for trying things out. Fine for development, wrong for drivers.
//   - Your own instance. A container, an OpenStreetMap extract for Ontario,
//     and about 2 GB of RAM. No per-request cost at any volume, which is the
//     whole argument for this provider: the marginal cost of a route is zero
//     and stays zero.
//
// What OSRM does not give you is a licence to draw the result on somebody
// else's map. That is not an OSRM restriction — it is the reverse. OSM data
// is ODbL, so this is the one provider whose routes may be drawn on any
// tiles at all, including Apple's or Google's, subject to attribution.
type OSRMProvider struct {
	baseURL string
	client  *http.Client
}

// PublicOSRMURL is the demo server. Development only; see the type comment.
const PublicOSRMURL = "https://router.project-osrm.org"

func NewOSRMProvider(baseURL string) *OSRMProvider {
	if strings.TrimSpace(baseURL) == "" {
		baseURL = PublicOSRMURL
	}
	return &OSRMProvider{
		baseURL: strings.TrimRight(baseURL, "/"),
		// A driver is waiting on this, so it fails rather than hangs.
		client: &http.Client{Timeout: 12 * time.Second},
	}
}

func (p *OSRMProvider) Describe() string {
	if p.baseURL == PublicOSRMURL {
		return "OSRM over OpenStreetMap (public demo server — development only)"
	}
	return "OSRM over OpenStreetMap (" + p.baseURL + ")"
}

// osrmResponse is the subset of OSRM's reply this needs.
type osrmResponse struct {
	Code   string `json:"code"`
	Routes []struct {
		Distance float64 `json:"distance"`
		Duration float64 `json:"duration"`
		// geometries=polyline is requested below, so this is already
		// Google's encoded format — the same shape the Google provider
		// returns, so a client decodes one thing whichever answered.
		Geometry string `json:"geometry"`
		Legs []struct {
			Steps []osrmStep `json:"steps"`
		} `json:"legs"`
	} `json:"routes"`
}

type osrmStep struct {
	Distance float64 `json:"distance"`
	Duration float64 `json:"duration"`
	Name     string  `json:"name"`
	Maneuver struct {
		Type     string    `json:"type"`
		Modifier string    `json:"modifier"`
		Exit     int       `json:"exit"`
		Location []float64 `json:"location"`
	} `json:"maneuver"`
}

func (p *OSRMProvider) Routes(
	ctx context.Context, from, to domain.Coordinate,
) ([]domain.Route, error) {
	// OSRM takes lon,lat — the opposite order to every other coordinate in
	// this codebase, and the cause of most first-time OSRM bugs.
	path := fmt.Sprintf("%s/route/v1/driving/%s,%s;%s,%s",
		p.baseURL,
		formatCoord(from.Longitude), formatCoord(from.Latitude),
		formatCoord(to.Longitude), formatCoord(to.Latitude))

	// alternatives=true asks for more than one way there, which is what
	// makes the scoring worth doing: two routes to compare on collision
	// history rather than one to accept.
	request, err := http.NewRequestWithContext(ctx, http.MethodGet,
		path+"?overview=full&geometries=polyline&steps=true&alternatives=true", nil)
	if err != nil {
		return nil, fmt.Errorf("osrm request: %w", err)
	}
	// The demo server asks callers to identify themselves.
	request.Header.Set("User-Agent", "MapleLane/0.4 (road safety; +https://github.com/Aravind-Athraeya/MapleLane)")

	response, err := p.client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("osrm: %w", err)
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("osrm: HTTP %d", response.StatusCode)
	}

	var payload osrmResponse
	if err := json.NewDecoder(response.Body).Decode(&payload); err != nil {
		return nil, fmt.Errorf("osrm decode: %w", err)
	}
	if payload.Code != "Ok" {
		// OSRM says "NoRoute" for two points nothing connects.
		return nil, ErrNoRoute
	}
	if len(payload.Routes) == 0 {
		return nil, ErrNoRoute
	}

	routes := make([]domain.Route, 0, len(payload.Routes))
	for _, raw := range payload.Routes {
		steps := make([]domain.RouteStep, 0, 16)
		for _, leg := range raw.Legs {
			for _, step := range leg.Steps {
				steps = append(steps, domain.RouteStep{
					Instruction: instructionFor(step),
					Distance:    step.Distance,
					Duration:    time.Duration(step.Duration) * time.Second,
					Start:       coordinateFrom(step.Maneuver.Location),
				})
			}
		}

		// OSRM gives each step the point where its manoeuvre happens, and
		// no end point. A step therefore ends where the next one begins.
		//
		// This is not cosmetic. Hotspot matching measures a hotspot against
		// the segment from Start to End, so a zero End would run every
		// segment from Hamilton to the Atlantic and no junction would ever
		// be found on a route. The arriving driver would be told the road
		// was clear.
		for i := range steps {
			if i+1 < len(steps) {
				steps[i].End = steps[i+1].Start
			} else {
				steps[i].End = steps[i].Start
			}
		}

		routes = append(routes, domain.Route{
			Summary:  summarise(steps),
			Distance: raw.Distance,
			Duration: time.Duration(raw.Duration) * time.Second,
			Steps:    steps,
			Polyline: raw.Geometry,
		})
	}
	return routes, nil
}

// instructionFor turns OSRM's maneuver type and road name into a sentence.
//
// OSRM returns the pieces — "turn", "left", "Bay Street South" — and leaves
// the wording to the caller. Doing it here rather than in each app is the
// same rule the walkie-talkie follows: the service supplies the words, so
// all three clients say the same thing and a bad phrasing is fixed without
// an app release. It matters more here, because these are read aloud.
func instructionFor(step osrmStep) string {
	road := strings.TrimSpace(step.Name)
	onto := ""
	if road != "" {
		onto = " onto " + road
	}

	switch step.Maneuver.Type {
	case "depart":
		if road != "" {
			return "Head out on " + road
		}
		return "Start"
	case "arrive":
		return "Arrive at your destination"
	case "turn", "end of road", "new name", "continue":
		switch step.Maneuver.Modifier {
		case "left", "slight left", "sharp left", "right", "slight right", "sharp right":
			return "Turn " + step.Maneuver.Modifier + onto
		case "uturn":
			return "Make a U-turn" + onto
		default:
			if road != "" {
				return "Continue on " + road
			}
			return "Continue"
		}
	case "merge":
		if road != "" {
			return "Merge onto " + road
		}
		return "Merge"
	case "on ramp":
		if road != "" {
			return "Take the ramp onto " + road
		}
		return "Take the ramp"
	case "off ramp":
		if road != "" {
			return "Take the exit onto " + road
		}
		return "Take the exit"
	case "fork":
		if step.Maneuver.Modifier != "" {
			return "Keep " + strings.TrimPrefix(step.Maneuver.Modifier, "slight ") + onto
		}
		return "Keep going" + onto
	case "roundabout", "rotary":
		if step.Maneuver.Exit > 0 {
			return fmt.Sprintf("At the roundabout, take exit %d%s", step.Maneuver.Exit, onto)
		}
		return "Enter the roundabout"
	default:
		if road != "" {
			return "Continue on " + road
		}
		return "Continue"
	}
}

// summarise names a route by its longest road, which is how a driver refers
// to it: "via Highway 403", not "a 21.3 km route with 16 steps".
func summarise(steps []domain.RouteStep) string {
	longest, longestDistance := "", 0.0
	for _, step := range steps {
		road := roadFrom(step.Instruction)
		if road != "" && step.Distance > longestDistance {
			longest, longestDistance = road, step.Distance
		}
	}
	if longest == "" {
		return "Route"
	}
	return "via " + longest
}

func roadFrom(instruction string) string {
	for _, marker := range []string{" onto ", " on "} {
		if index := strings.LastIndex(instruction, marker); index >= 0 {
			return instruction[index+len(marker):]
		}
	}
	return ""
}

func coordinateFrom(lonLat []float64) domain.Coordinate {
	if len(lonLat) < 2 {
		return domain.Coordinate{}
	}
	return domain.Coordinate{Latitude: lonLat[1], Longitude: lonLat[0]}
}

func formatCoord(value float64) string {
	return strconv.FormatFloat(value, 'f', 7, 64)
}

