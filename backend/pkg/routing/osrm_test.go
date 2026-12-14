package routing

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"maplelane/pkg/domain"
)

// A trimmed real reply for Hamilton Airport to West Harbour GO: the airport
// service roads, Highway 6, then the 403.
const osrmFixture = `{
  "code": "Ok",
  "routes": [{
    "distance": 21276.6, "duration": 1337.4, "geometry": "_ohlGn~woN",
    "legs": [{"steps": [
      {"distance": 94.1, "duration": 20.1, "name": "",
       "maneuver": {"type": "depart", "modifier": "", "location": [-79.9275, 43.1708]}},
      {"distance": 253.0, "duration": 40.0, "name": "Hangar Road",
       "maneuver": {"type": "turn", "modifier": "left", "location": [-79.9280, 43.1714]}},
      {"distance": 6790.0, "duration": 300.0, "name": "Highway 6",
       "maneuver": {"type": "merge", "modifier": "slight left", "location": [-79.9188, 43.1830]}},
      {"distance": 0.0, "duration": 0.0, "name": "",
       "maneuver": {"type": "arrive", "modifier": "left", "location": [-79.8656, 43.2660]}}
    ]}]
  }]
}`

func osrmServer(t *testing.T, body string, status int) *OSRMProvider {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(status)
			_, _ = w.Write([]byte(body))
		}))
	t.Cleanup(server.Close)
	return NewOSRMProvider(server.URL)
}

// The bug this test exists for: OSRM gives a step the point where its
// manoeuvre happens and no end point. A step whose End was left zero ran
// from Hamilton to the Atlantic, so hotspot matching found nothing on any
// route and told an arriving driver the road was clear.
func TestEveryStepHasBothEnds(t *testing.T) {
	routes, err := osrmServer(t, osrmFixture, http.StatusOK).
		Routes(context.Background(), domain.Coordinate{Latitude: 43.17, Longitude: -79.93},
			domain.Coordinate{Latitude: 43.27, Longitude: -79.87})
	if err != nil {
		t.Fatal(err)
	}

	steps := routes[0].Steps
	for i, step := range steps {
		if step.Start == (domain.Coordinate{}) {
			t.Errorf("step %d has no start", i)
		}
		if step.End == (domain.Coordinate{}) {
			t.Errorf("step %d has no end — hotspot matching would miss every junction", i)
		}
	}

	// A step ends where the next begins, so the segments form one chain.
	for i := 0; i+1 < len(steps); i++ {
		if steps[i].End != steps[i+1].Start {
			t.Errorf("step %d ends at %v but step %d starts at %v — the route has a gap",
				i, steps[i].End, i+1, steps[i+1].Start)
		}
	}

	// The last step ends on itself rather than at zero.
	last := steps[len(steps)-1]
	if last.End != last.Start {
		t.Errorf("last step: end %v, want its own start %v", last.End, last.Start)
	}
}

func TestInstructionsNameTheRoad(t *testing.T) {
	routes, err := osrmServer(t, osrmFixture, http.StatusOK).
		Routes(context.Background(), domain.Coordinate{}, domain.Coordinate{})
	if err != nil {
		t.Fatal(err)
	}

	want := []string{
		"Start",
		"Turn left onto Hangar Road",
		"Merge onto Highway 6",
		"Arrive at your destination",
	}
	for i, expected := range want {
		if got := routes[0].Steps[i].Instruction; got != expected {
			t.Errorf("step %d = %q, want %q", i, got, expected)
		}
	}
}

// The service supplies the words so all three clients say the same thing,
// and so a phrasing read aloud to a driver can be fixed without a release.
func TestManeuverWording(t *testing.T) {
	for _, c := range []struct {
		kind, modifier, road string
		exit                 int
		want                 string
	}{
		{"turn", "right", "York Boulevard", 0, "Turn right onto York Boulevard"},
		{"turn", "uturn", "Main Street West", 0, "Make a U-turn onto Main Street West"},
		{"off ramp", "slight right", "Main Street West", 0, "Take the exit onto Main Street West"},
		{"on ramp", "slight right", "Highway 403", 0, "Take the ramp onto Highway 403"},
		{"fork", "slight right", "Highway 403", 0, "Keep right onto Highway 403"},
		{"roundabout", "", "Centre Road", 2, "At the roundabout, take exit 2 onto Centre Road"},
		{"depart", "", "Hangar Road", 0, "Head out on Hangar Road"},
		{"arrive", "left", "", 0, "Arrive at your destination"},
		{"new name", "", "Bay Street South", 0, "Continue on Bay Street South"},
	} {
		step := osrmStep{Name: c.road}
		step.Maneuver.Type = c.kind
		step.Maneuver.Modifier = c.modifier
		step.Maneuver.Exit = c.exit

		if got := instructionFor(step); got != c.want {
			t.Errorf("%s/%s: got %q, want %q", c.kind, c.modifier, got, c.want)
		}
	}
}

// A driver calls a route by its longest road, not its step count.
func TestARouteIsNamedByItsLongestRoad(t *testing.T) {
	routes, err := osrmServer(t, osrmFixture, http.StatusOK).
		Routes(context.Background(), domain.Coordinate{}, domain.Coordinate{})
	if err != nil {
		t.Fatal(err)
	}
	if got := routes[0].Summary; got != "via Highway 6" {
		t.Errorf("summary = %q, want via Highway 6 (the 6.8 km step)", got)
	}
}

func TestNoRouteIsNotAnError(t *testing.T) {
	_, err := osrmServer(t, `{"code":"NoRoute","routes":[]}`, http.StatusOK).
		Routes(context.Background(), domain.Coordinate{}, domain.Coordinate{})
	if err != ErrNoRoute {
		t.Errorf("err = %v, want ErrNoRoute", err)
	}
}

func TestAnUpstreamFailureIsReported(t *testing.T) {
	_, err := osrmServer(t, "", http.StatusBadGateway).
		Routes(context.Background(), domain.Coordinate{}, domain.Coordinate{})
	if err == nil {
		t.Error("a 502 from OSRM must not look like a successful route")
	}
}

// The public demo server is explicitly not for production, so Describe has
// to say so where an operator reading a startup log will see it.
func TestTheDemoServerSaysItIsForDevelopment(t *testing.T) {
	if got := NewOSRMProvider("").Describe(); !strings.Contains(got, "development only") {
		t.Errorf("Describe() = %q; the demo server must be labelled", got)
	}
	if got := NewOSRMProvider("https://osrm.internal").Describe(); strings.Contains(got, "development only") {
		t.Errorf("Describe() = %q; a self-hosted instance is not the demo server", got)
	}
}
