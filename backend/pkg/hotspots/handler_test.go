package hotspots

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/go-chi/chi"
	"github.com/lib/pq"
)

var hotspotColumnNames = []string{
	"id", "name", "municipality", "latitude", "longitude",
	"years_of_data", "total_collisions", "rear_end_collisions",
	"collisions_by_hour", "is_placeholder",
}

// The real seed distribution for Upper James & Rymal: 48 collisions over three
// years, peaking 16:00-18:00.
var rymalHours = pq.Array([]int64{
	1, 0, 0, 0, 1, 1, 2, 3, 3, 2, 2, 2,
	3, 2, 3, 4, 6, 5, 3, 2, 1, 1, 1, 0,
})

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

func TestHotspotsAreServedWithTheirDerivedFigures(t *testing.T) {
	router, mock := newRouter(t)

	mock.ExpectQuery("FROM collision_hotspots").
		WillReturnRows(sqlmock.NewRows(hotspotColumnNames).AddRow(
			"a1", "Upper James St & Rymal Rd W", "Hamilton, ON",
			43.2026, -79.8933, 3, 48, 32, rymalHours, true,
		))

	request := httptest.NewRequest(http.MethodGet, "/api/v1/hotspots", nil)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200. body: %s", recorder.Code, recorder.Body)
	}

	var hotspots []HotspotResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &hotspots); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(hotspots) != 1 {
		t.Fatalf("got %d hotspots, want 1", len(hotspots))
	}

	h := hotspots[0]
	// 48 over 3 years = 16/yr, which is high.
	if h.CollisionsPerYear != 16 {
		t.Errorf("collisions per year = %v, want 16", h.CollisionsPerYear)
	}
	if h.Severity != "high" {
		t.Errorf("severity = %q, want high", h.Severity)
	}
	if h.SeverityDisplay != "Hotspot" {
		t.Errorf("severity display = %q, want Hotspot", h.SeverityDisplay)
	}
	if h.PeakWindow == nil {
		t.Fatal("expected a peak window")
	}
	if h.PeakWindow.StartHour != 16 || h.PeakWindow.EndHour != 18 || h.PeakWindow.Count != 11 {
		t.Errorf("peak window = %+v, want 16-18 with 11", *h.PeakWindow)
	}
	if len(h.CollisionsByHour) != 24 {
		t.Errorf("hourly buckets = %d, want 24", len(h.CollisionsByHour))
	}
}

// Every figure this service returns is currently invented. The flag is how the
// apps know to keep saying so.
func TestPlaceholderFiguresStaySignposted(t *testing.T) {
	router, mock := newRouter(t)

	mock.ExpectQuery("FROM collision_hotspots").
		WillReturnRows(sqlmock.NewRows(hotspotColumnNames).AddRow(
			"a1", "Somewhere", "Hamilton, ON",
			43.2, -79.9, 3, 48, 32, rymalHours, true,
		))

	request := httptest.NewRequest(http.MethodGet, "/api/v1/hotspots", nil)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	if !strings.Contains(recorder.Body.String(), `"is_placeholder":true`) {
		t.Errorf("placeholder figures must be flagged as such:\n%s", recorder.Body)
	}
}

func TestHotspotsAreOrderedMostDangerousFirst(t *testing.T) {
	router, mock := newRouter(t)

	quiet := pq.Array([]int64{
		0, 0, 0, 0, 0, 1, 1, 2, 1, 1, 1, 1,
		1, 1, 1, 2, 3, 2, 1, 1, 0, 0, 0, 0,
	})

	mock.ExpectQuery("FROM collision_hotspots").
		WillReturnRows(sqlmock.NewRows(hotspotColumnNames).
			// Deliberately inserted least-dangerous first.
			AddRow("low", "Quiet", "Hamilton, ON", 43.1, -79.9, 3, 12, 4, quiet, true).
			AddRow("moderate", "Middling", "Hamilton, ON", 43.2, -79.9, 3, 30, 16, quiet, true).
			AddRow("high", "Worst", "Hamilton, ON", 43.3, -79.9, 3, 48, 32, rymalHours, true))

	request := httptest.NewRequest(http.MethodGet, "/api/v1/hotspots", nil)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	var hotspots []HotspotResponse
	json.Unmarshal(recorder.Body.Bytes(), &hotspots)

	if len(hotspots) != 3 {
		t.Fatalf("got %d hotspots, want 3", len(hotspots))
	}
	want := []string{"high", "moderate", "low"}
	for i, id := range want {
		if hotspots[i].ID != id {
			t.Errorf("position %d = %q, want %q. A list sorted by anything but "+
				"danger buries the thing you most need to know.",
				i, hotspots[i].ID, id)
		}
	}
}

func TestNearbyHotspotsCarryTheirDistance(t *testing.T) {
	router, mock := newRouter(t)

	mock.ExpectQuery("FROM collision_hotspots").
		WillReturnRows(sqlmock.NewRows(hotspotColumnNames).AddRow(
			"a1", "Upper James St & Rymal Rd W", "Hamilton, ON",
			43.2026, -79.8933, 3, 48, 32, rymalHours, true,
		))

	request := httptest.NewRequest(http.MethodGet,
		"/api/v1/hotspots/near?lat=43.1566&lon=-79.9242&radius_m=10000", nil)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	var hotspots []HotspotResponse
	json.Unmarshal(recorder.Body.Bytes(), &hotspots)

	if len(hotspots) != 1 {
		t.Fatalf("got %d hotspots, want 1 within 10km", len(hotspots))
	}
	if hotspots[0].DistanceMetres == nil {
		t.Fatal("the near endpoint must carry a distance")
	}
	// The value the Swift and Kotlin suites also pin.
	if d := *hotspots[0].DistanceMetres; d < 5_690 || d > 5_702 {
		t.Errorf("distance = %v, want roughly 5696", d)
	}
}

func TestHotspotsBeyondTheRadiusAreExcluded(t *testing.T) {
	router, mock := newRouter(t)

	mock.ExpectQuery("FROM collision_hotspots").
		WillReturnRows(sqlmock.NewRows(hotspotColumnNames).AddRow(
			"far", "Upper James St & Rymal Rd W", "Hamilton, ON",
			43.2026, -79.8933, 3, 48, 32, rymalHours, true,
		))

	request := httptest.NewRequest(http.MethodGet,
		"/api/v1/hotspots/near?lat=43.1566&lon=-79.9242&radius_m=1500", nil)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	if got := strings.TrimSpace(recorder.Body.String()); got != "[]" {
		t.Errorf("body = %s, want [] for a hotspot 6.6km outside a 1.5km radius", got)
	}
}
