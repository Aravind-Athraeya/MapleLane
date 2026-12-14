package routing

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"maplelane/pkg/domain"
)

// Shaped like a real Routes API reply for Hamilton Airport to West Harbour
// GO, trimmed to the fields the field mask asks for.
const routesFixture = `{
  "routes": [{
    "distanceMeters": 21277,
    "duration": "1337s",
    "description": "ON-6 N and ON-403 E",
    "polyline": {"encodedPolyline": "_p~iF~ps|U_ulLnnqC"},
    "legs": [{"steps": [
      {"distanceMeters": 94, "staticDuration": "20s",
       "startLocation": {"latLng": {"latitude": 43.1708, "longitude": -79.9275}},
       "endLocation":   {"latLng": {"latitude": 43.1714, "longitude": -79.9280}},
       "navigationInstruction": {"maneuver": "DEPART", "instructions": "Head north on Hangar Rd"}},
      {"distanceMeters": 6790, "staticDuration": "300s",
       "startLocation": {"latLng": {"latitude": 43.1714, "longitude": -79.9280}},
       "endLocation":   {"latLng": {"latitude": 43.1830, "longitude": -79.9188}},
       "navigationInstruction": {"maneuver": "MERGE", "instructions": "Merge onto ON-6 N"}},
      {"distanceMeters": 0, "staticDuration": "0s",
       "startLocation": {"latLng": {"latitude": 43.2660, "longitude": -79.8656}},
       "endLocation":   {"latLng": {"latitude": 43.2660, "longitude": -79.8656}},
       "navigationInstruction": {"maneuver": "DESTINATION", "instructions": ""}}
    ]}]
  }]
}`

// googleStub returns a provider pointed at a recording server, plus the
// request it received, so the test can assert on what was *asked for*.
// With this API what you ask for is what you are billed, so the request
// matters as much as the response.
func googleStub(
	t *testing.T, body string, status int, trafficAware bool,
) (*GoogleProvider, *recordedRequest) {
	t.Helper()
	recorded := &recordedRequest{}
	server := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			raw, _ := io.ReadAll(r.Body)
			recorded.body = string(raw)
			recorded.apiKey = r.Header.Get("X-Goog-Api-Key")
			recorded.fieldMask = r.Header.Get("X-Goog-FieldMask")
			recorded.method = r.Method
			w.WriteHeader(status)
			_, _ = w.Write([]byte(body))
		}))
	t.Cleanup(server.Close)

	provider := NewGoogleProvider("test-key", "ca", trafficAware)
	provider.endpoint = server.URL
	return provider, recorded
}

type recordedRequest struct {
	body, apiKey, fieldMask, method string
}

func callGoogle(t *testing.T, p *GoogleProvider) ([]domain.Route, error) {
	t.Helper()
	return p.Routes(context.Background(),
		domain.Coordinate{Latitude: 43.1708488, Longitude: -79.9275372},
		domain.Coordinate{Latitude: 43.2660636, Longitude: -79.8656289})
}

// The money test.
//
// Google bills Compute Routes by what the request asks for. TRAFFIC_AWARE
// moves the same call from Essentials to Pro: the free allowance halves
// from 10,000 to 5,000 a month and the rate doubles from $5 to $10 per
// 1,000. Google's own sample request sets it, so the default here is the
// one line standing between this service and a silent 2x bill.
func TestTrafficIsOffUnlessAskedFor(t *testing.T) {
	provider, recorded := googleStub(t, routesFixture, http.StatusOK, false)
	if _, err := callGoogle(t, provider); err != nil {
		t.Fatal(err)
	}

	var sent map[string]any
	if err := json.Unmarshal([]byte(recorded.body), &sent); err != nil {
		t.Fatal(err)
	}
	if got := sent["routingPreference"]; got != "TRAFFIC_UNAWARE" {
		t.Errorf("routingPreference = %v, want TRAFFIC_UNAWARE — "+
			"TRAFFIC_AWARE is the Pro tier: half the free calls, double the rate", got)
	}
}

func TestTrafficCanBeTurnedOnDeliberately(t *testing.T) {
	provider, recorded := googleStub(t, routesFixture, http.StatusOK, true)
	if _, err := callGoogle(t, provider); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(recorded.body, "TRAFFIC_AWARE") {
		t.Error("traffic-aware was configured and not requested")
	}
	// And the operator is told what it costs, where they will see it.
	if !strings.Contains(provider.Describe(), "PRO tier") {
		t.Errorf("Describe() = %q; the Pro tier must be visible in the startup log",
			provider.Describe())
	}
}

func TestTheCheapTierIsNamedInTheLog(t *testing.T) {
	provider := NewGoogleProvider("k", "ca", false)
	if !strings.Contains(provider.Describe(), "Essentials") {
		t.Errorf("Describe() = %q, want the tier named", provider.Describe())
	}
}

// The field mask is mandatory on this API and is also a bill: fields named
// here can pull the request into SKUs this service never reads.
func TestTheFieldMaskAsksForNothingSpare(t *testing.T) {
	provider, recorded := googleStub(t, routesFixture, http.StatusOK, false)
	if _, err := callGoogle(t, provider); err != nil {
		t.Fatal(err)
	}

	if recorded.fieldMask == "" {
		t.Fatal("no X-Goog-FieldMask — the Routes API rejects the request without one")
	}
	if recorded.apiKey != "test-key" {
		t.Errorf("api key header = %q", recorded.apiKey)
	}
	if recorded.method != http.MethodPost {
		t.Errorf("method = %s, want POST", recorded.method)
	}
	for _, unwanted := range []string{"travelAdvisory", "tolls", "fuel", "routes.viewport", "*"} {
		if strings.Contains(recorded.fieldMask, unwanted) {
			t.Errorf("field mask asks for %q, which nothing reads", unwanted)
		}
	}
	// And it does ask for what the hotspot matching needs.
	for _, needed := range []string{"startLocation", "endLocation", "navigationInstruction"} {
		if !strings.Contains(recorded.fieldMask, needed) {
			t.Errorf("field mask is missing %q", needed)
		}
	}
}

func TestAlternativesAreRequested(t *testing.T) {
	provider, recorded := googleStub(t, routesFixture, http.StatusOK, false)
	if _, err := callGoogle(t, provider); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(recorded.body, `"computeAlternativeRoutes":true`) {
		t.Error("one route is nothing to compare, and comparison is the product")
	}
}

// The same bug the OSRM provider shipped: a step with a zero End makes
// every segment run from Hamilton to the Atlantic, so hotspot matching
// finds nothing and an arriving driver is told the road is clear.
func TestEveryGoogleStepHasBothEnds(t *testing.T) {
	provider, _ := googleStub(t, routesFixture, http.StatusOK, false)
	routes, err := callGoogle(t, provider)
	if err != nil {
		t.Fatal(err)
	}

	for i, step := range routes[0].Steps {
		if step.Start == (domain.Coordinate{}) {
			t.Errorf("step %d has no start", i)
		}
		if step.End == (domain.Coordinate{}) {
			t.Errorf("step %d has no end — hotspot matching would miss every junction", i)
		}
	}
}

func TestRouteIsDecoded(t *testing.T) {
	provider, _ := googleStub(t, routesFixture, http.StatusOK, false)
	routes, err := callGoogle(t, provider)
	if err != nil {
		t.Fatal(err)
	}

	route := routes[0]
	if route.Distance != 21277 {
		t.Errorf("distance = %v, want 21277", route.Distance)
	}
	if route.Duration != 1337*time.Second {
		t.Errorf("duration = %v, want 1337s", route.Duration)
	}
	if route.Summary != "via ON-6 N and ON-403 E" {
		t.Errorf("summary = %q", route.Summary)
	}
	if route.Polyline == "" {
		t.Error("no polyline — the apps would have nothing to draw")
	}
	if len(route.Steps) != 3 {
		t.Fatalf("steps = %d, want 3", len(route.Steps))
	}
	if route.Steps[1].Instruction != "Merge onto ON-6 N" {
		t.Errorf("instruction = %q", route.Steps[1].Instruction)
	}
}

// A step can carry a manoeuvre and no sentence. A blank row in a list a
// driver is reading is worse than a terse one.
func TestAStepWithNoSentenceStillSaysSomething(t *testing.T) {
	provider, _ := googleStub(t, routesFixture, http.StatusOK, false)
	routes, err := callGoogle(t, provider)
	if err != nil {
		t.Fatal(err)
	}
	if got := routes[0].Steps[2].Instruction; got != "Arrive at your destination" {
		t.Errorf("empty instruction fell back to %q", got)
	}
}

// Google appends road conditions on their own line. Kept, because a
// restricted road is worth telling a driver, but flattened: a newline in a
// list row renders as a mangled block and reads as a run-on when spoken.
func TestMultiLineInstructionsBecomeOneRow(t *testing.T) {
	for raw, want := range map[string]string{
		"Head east toward E Service Rd\nRestricted usage road": "Head east toward E Service Rd — Restricted usage road",
		"Turn right\nDestination will be on the left":          "Turn right — Destination will be on the left",
		"Turn left onto Bay St N":                              "Turn left onto Bay St N",
		"  Merge onto ON-403 E  ":                              "Merge onto ON-403 E",
		"\n\n":                                                 "",
	} {
		if got := oneLine(raw); got != want {
			t.Errorf("oneLine(%q) = %q, want %q", raw, got, want)
		}
	}
}

func TestManeuverFallbackWording(t *testing.T) {
	for maneuver, want := range map[string]string{
		"DEPART":           "Start",
		"DESTINATION":      "Arrive at your destination",
		"TURN_SLIGHT_LEFT": "Turn slight left",
		"RAMP_RIGHT":       "Ramp right",
		"ROUNDABOUT_LEFT":  "Roundabout left",
		"MERGE":            "Merge",
		"NAME_CHANGE":      "Continue",
		"":                 "Continue",
	} {
		if got := maneuverWords(maneuver); got != want {
			t.Errorf("%q -> %q, want %q", maneuver, got, want)
		}
	}
}

func TestDurationFormats(t *testing.T) {
	for value, want := range map[string]time.Duration{
		"1337s": 1337 * time.Second,
		"0s":    0,
		"1.5s":  1500 * time.Millisecond,
		"":      0,
		"junk":  0,
	} {
		if got := parseDuration(value); got != want {
			t.Errorf("%q -> %v, want %v", value, got, want)
		}
	}
}

func TestNoRoutesIsNotAnError(t *testing.T) {
	provider, _ := googleStub(t, `{"routes":[]}`, http.StatusOK, false)
	if _, err := callGoogle(t, provider); err != ErrNoRoute {
		t.Errorf("err = %v, want ErrNoRoute", err)
	}
}

// The three things that actually go wrong with a brand-new key. Each has a
// different fix, and none is guessable from "returned 403".
func TestAFreshKeysFailuresAreActionable(t *testing.T) {
	disabled := `{"error":{"code":403,"status":"PERMISSION_DENIED","message":
	  "Routes API has not been used in project 12345 before or it is disabled."}}`
	provider, _ := googleStub(t, disabled, http.StatusForbidden, false)
	_, err := callGoogle(t, provider)
	if err == nil || !strings.Contains(err.Error(), "console.cloud.google.com") {
		t.Errorf("a disabled API should say where to enable it, got %v", err)
	}

	restricted := `{"error":{"code":403,"status":"PERMISSION_DENIED","message":
	  "Requests from this IP address are blocked."}}`
	provider, _ = googleStub(t, restricted, http.StatusForbidden, false)
	_, err = callGoogle(t, provider)
	if err == nil || !strings.Contains(err.Error(), "restriction") {
		t.Errorf("a blocked key should mention key restrictions, got %v", err)
	}

	provider, _ = googleStub(t, `{"error":{"message":"quota"}}`, http.StatusTooManyRequests, false)
	_, err = callGoogle(t, provider)
	if err == nil || !strings.Contains(err.Error(), "quota") {
		t.Errorf("429 should mention quota, got %v", err)
	}
}

// The key is the thing that must never reach a driver's screen or a log.
func TestTheKeyIsNotInAnErrorOrTheDescription(t *testing.T) {
	const secret = "AIzaSyTESTKEYDONOTLOG"
	provider, _ := googleStub(t, `{"error":{"message":"nope"}}`, http.StatusForbidden, false)
	provider.apiKey = secret

	_, err := callGoogle(t, provider)
	if err != nil && strings.Contains(err.Error(), secret) {
		t.Errorf("the API key leaked into an error: %v", err)
	}
	if strings.Contains(provider.Describe(), secret) {
		t.Error("the API key leaked into the startup log")
	}
}
