package drive

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"database/sql/driver"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/go-chi/chi"
	"github.com/lib/pq"
)

// The advisory priority rule, exercised over real HTTP.
//
// `domain/situation_test.go` tests the rule itself. These test that the
// endpoint applies it to real rows and serialises the answer the apps render —
// including that the nearby drivers in a Drive response carry no scores either.

var (
	nearbyColumns = []string{
		"session_id", "vehicle_colour", "vehicle_body",
		"latitude", "longitude", "lane", "relative_distance_metres",
		"years_licensed", "licence_class", "at_fault_collisions", "insurance_claims",
	}
	hotspotColumns = []string{
		"id", "name", "municipality", "latitude", "longitude",
		"years_of_data", "total_collisions", "rear_end_collisions",
		"collisions_by_hour", "is_placeholder",
	}
	busyHours = pq.Array([]int64{
		1, 0, 0, 0, 1, 1, 2, 3, 3, 2, 2, 2,
		3, 2, 3, 4, 6, 5, 3, 2, 1, 1, 1, 0,
	})
)

// position builds a nearby-driver row with no vehicle descriptor shared.
func position(
	sessionID string,
	lat, lon float64, lane string, metres float64,
	years int, class string, collisions, claims int,
) []driver.Value {
	return []driver.Value{
		sessionID, nil, nil,
		lat, lon, lane, metres,
		years, class, collisions, claims,
	}
}

func newRouter(t *testing.T) (chi.Router, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	t.Cleanup(func() { db.Close() })

	router := chi.NewRouter()
	router.Route("/api/v1", func(r chi.Router) { RegisterRoutes(r, db) })
	return router, mock
}

func get(t *testing.T, router chi.Router, url string) DriveSituationResponse {
	t.Helper()
	request := httptest.NewRequest(http.MethodGet, url, nil)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200. body: %s", recorder.Code, recorder.Body)
	}

	var response DriveSituationResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode: %v. body: %s", err, recorder.Body)
	}
	return response
}

func TestALearnerNearbyRaisesCaution(t *testing.T) {
	router, mock := newRouter(t)

	mock.ExpectQuery("FROM driver_positions").
		WillReturnRows(sqlmock.NewRows(nearbyColumns).AddRow(
			position("learner", 43.1566, -79.9242, "right", 34.0, 0, "g1", 0, 0)...,
		))
	mock.ExpectQuery("FROM collision_hotspots").
		WillReturnRows(sqlmock.NewRows(hotspotColumns))

	response := get(t, router, "/api/v1/drive-situation?lat=43.1566&lon=-79.9242")

	if response.Advisory.Kind != "caution_nearby" {
		t.Errorf("advisory = %q, want caution_nearby", response.Advisory.Kind)
	}
	if response.Advisory.Headline != "Learner nearby" {
		t.Errorf("headline = %q, want \"Learner nearby\"", response.Advisory.Headline)
	}
	if response.Advisory.Message == "" {
		t.Error("the advisory must carry a sentence the app can show")
	}
	if response.Advisory.Driver == nil || response.Advisory.Driver.Band != "learning" {
		t.Error("the advisory should name the learner")
	}
}

func TestACloseHighSeverityHotspotOutranksALearner(t *testing.T) {
	router, mock := newRouter(t)

	mock.ExpectQuery("FROM driver_positions").
		WillReturnRows(sqlmock.NewRows(nearbyColumns).AddRow(
			position("learner", 43.1566, -79.9242, "right", 10.0, 0, "g1", 0, 0)...,
		))
	// About 400m from Mount Hope, and 48 collisions over 3 years is high.
	mock.ExpectQuery("FROM collision_hotspots").
		WillReturnRows(sqlmock.NewRows(hotspotColumns).AddRow(
			"h1", "Upper James St & Rymal Rd W", "Hamilton, ON",
			43.1602, -79.9242, 3, 48, 32, busyHours, true,
		))

	response := get(t, router, "/api/v1/drive-situation?lat=43.1566&lon=-79.9242")

	if response.Advisory.Kind != "hotspot_ahead" {
		t.Fatalf("advisory = %q, want hotspot_ahead", response.Advisory.Kind)
	}
	if response.Advisory.Hotspot == nil {
		t.Fatal("a hotspot advisory must carry the hotspot")
	}
	if response.Advisory.DistanceMetres == nil {
		t.Fatal("a hotspot advisory must carry the distance")
	}
}

func TestADistantHotspotDoesNotOutrankALearner(t *testing.T) {
	router, mock := newRouter(t)

	mock.ExpectQuery("FROM driver_positions").
		WillReturnRows(sqlmock.NewRows(nearbyColumns).AddRow(
			position("learner", 43.1566, -79.9242, "right", 10.0, 0, "g1", 0, 0)...,
		))
	// About 1km north of Mount Hope: high severity, inside the endpoint's fixed
	// 1500m search radius, but beyond the 600m warning radius. The drive
	// endpoint deliberately does not take a radius_m — the search distance is a
	// product decision, not a caller's.
	mock.ExpectQuery("FROM collision_hotspots").
		WillReturnRows(sqlmock.NewRows(hotspotColumns).AddRow(
			"h1", "Upper James St & Rymal Rd W", "Hamilton, ON",
			43.1656, -79.9242, 3, 48, 32, busyHours, true,
		))

	response := get(t, router, "/api/v1/drive-situation?lat=43.1566&lon=-79.9242")

	if response.Advisory.Kind != "caution_nearby" {
		t.Errorf("advisory = %q, want caution_nearby beyond the warning radius",
			response.Advisory.Kind)
	}
	// The hotspot is still reported, just quietly.
	if response.ApproachingHotspot == nil {
		t.Error("the nearest hotspot should still be reported for the map")
	}
}

func TestAClearRoadSaysSo(t *testing.T) {
	router, mock := newRouter(t)

	mock.ExpectQuery("FROM driver_positions").
		WillReturnRows(sqlmock.NewRows(nearbyColumns).AddRow(
			position("seasoned", 43.1566, -79.9242, "left", 20.0, 12, "g", 0, 0)...,
		))
	mock.ExpectQuery("FROM collision_hotspots").
		WillReturnRows(sqlmock.NewRows(hotspotColumns))

	response := get(t, router, "/api/v1/drive-situation")

	if response.Advisory.Kind != "clear" {
		t.Errorf("advisory = %q, want clear", response.Advisory.Kind)
	}
	if response.Advisory.Driver != nil {
		t.Error("a clear advisory should not name a driver")
	}
}

func TestLanesArriveGroupedAndSorted(t *testing.T) {
	router, mock := newRouter(t)

	mock.ExpectQuery("FROM driver_positions").
		WillReturnRows(sqlmock.NewRows(nearbyColumns).
			AddRow(position("near-right", 43.1566, -79.9242, "right", 34.0, 4, "g2", 0, 1)...).
			AddRow(position("far-right", 43.1566, -79.9242, "right", 118.0, 4, "g2", 0, 1)...).
			AddRow(position("left", 43.1566, -79.9242, "left", -22.0, 12, "g", 0, 0)...))
	mock.ExpectQuery("FROM collision_hotspots").
		WillReturnRows(sqlmock.NewRows(hotspotColumns))

	response := get(t, router, "/api/v1/drive-situation")

	if len(response.Lanes) != 3 {
		t.Fatalf("got %d lane groups, want 3 — the screen draws three columns",
			len(response.Lanes))
	}

	byLane := map[string][]string{}
	for _, group := range response.Lanes {
		for _, driver := range group.Drivers {
			byLane[group.Lane] = append(byLane[group.Lane], driver.ID)
		}
	}

	if got := byLane["right"]; len(got) != 2 || got[0] != "far-right" {
		t.Errorf("right lane = %v, want far-right first (furthest ahead)", got)
	}
	if got := len(byLane["centre"]); got != 0 {
		t.Errorf("centre lane has %d drivers, want 0", got)
	}
}

// The Drive response embeds nearby drivers in three places: the advisory, the
// lane groups and the flat list. None of them may carry a score.
func TestNoScoreAppearsAnywhereInADriveResponse(t *testing.T) {
	router, mock := newRouter(t)

	mock.ExpectQuery("FROM driver_positions").
		WillReturnRows(sqlmock.NewRows(nearbyColumns).
			AddRow(position("learner", 43.1566, -79.9242, "right", 34.0, 0, "g1", 0, 0)...).
			// A perfect 100.
			AddRow(position("perfect", 43.1566, -79.9242, "left", -22.0, 12, "g", 0, 0)...))
	mock.ExpectQuery("FROM collision_hotspots").
		WillReturnRows(sqlmock.NewRows(hotspotColumns))

	request := httptest.NewRequest(http.MethodGet, "/api/v1/drive-situation", nil)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	body := strings.ToLower(recorder.Body.String())
	for _, forbidden := range []string{
		"\"score\"", "history", "years_licensed", "at_fault", "insurance",
	} {
		if strings.Contains(body, forbidden) {
			t.Errorf("a Drive response contains %q:\n%s", forbidden, recorder.Body)
		}
	}
	if strings.Contains(body, "100") {
		t.Errorf("the score 100 reached the client:\n%s", recorder.Body)
	}
}

func TestABadCoordinateIsRejected(t *testing.T) {
	router, _ := newRouter(t)

	request := httptest.NewRequest(http.MethodGet,
		"/api/v1/drive-situation?lat=nonsense", nil)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", recorder.Code)
	}
}
