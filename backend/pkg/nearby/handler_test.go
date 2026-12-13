package nearby

import (
	"database/sql/driver"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/go-chi/chi"
)

// The privacy boundary, exercised over real HTTP.
//
// `privacy_test.go` checks the struct and its serialisation. These go one
// further: they drive the actual endpoint, with a database that hands back a
// driver whose score is 100, and assert that the number does not appear in the
// bytes written to the client.

var nearbyColumns = []string{
	"session_id", "vehicle_colour", "vehicle_body",
	"latitude", "longitude", "lane", "relative_distance_metres",
	"years_licensed", "licence_class", "at_fault_collisions", "insurance_claims",
}

// position builds a row with no vehicle descriptor shared.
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

// positionWithVehicle is the same row for a driver who opted in.
func positionWithVehicle(
	sessionID, colour, body string,
	lat, lon float64, lane string, metres float64,
	years int, class string, collisions, claims int,
) []driver.Value {
	return []driver.Value{
		sessionID, colour, body,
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

func TestNearbyDriversEndpointNeverWritesAScore(t *testing.T) {
	router, mock := newRouter(t)

	// A driver with a perfect record: 12 years on a full G, nothing against
	// them. The service scores that 100.
	mock.ExpectQuery("FROM driver_positions").
		WillReturnRows(sqlmock.NewRows(nearbyColumns).AddRow(
			position("11111111-1111-1111-1111-111111111111",
				43.1566, -79.9242, "left", -22.0, 12, "g", 0, 0)...,
		))

	request := httptest.NewRequest(http.MethodGet,
		"/api/v1/nearby-drivers?lat=43.1566&lon=-79.9242", nil)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200. body: %s", recorder.Code, recorder.Body)
	}

	body := recorder.Body.String()

	// The band survives. The number does not.
	if !strings.Contains(body, `"band":"seasoned"`) {
		t.Errorf("the band should be served, got %s", body)
	}
	if strings.Contains(body, "100") {
		t.Errorf("the score 100 reached the client:\n%s", body)
	}
	for _, forbidden := range []string{
		"score", "history", "years_licensed", "at_fault", "insurance",
	} {
		if strings.Contains(strings.ToLower(body), forbidden) {
			t.Errorf("the response contains %q:\n%s", forbidden, body)
		}
	}
}

// The endpoint must never select the permanent driver id, let alone serve it.
//
// sqlmock fails on a column the query did not ask for, so a query that started
// selecting d.id would break here before it could reach a response.
func TestTheQueryNeverSelectsThePermanentDriverID(t *testing.T) {
	router, mock := newRouter(t)

	mock.ExpectQuery("FROM driver_positions").
		WillReturnRows(sqlmock.NewRows(nearbyColumns).AddRow(
			position("a-session", 43.1566, -79.9242, "left", -22.0, 12, "g", 0, 0)...,
		))

	request := httptest.NewRequest(http.MethodGet, "/api/v1/nearby-drivers", nil)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	var drivers []NearbyDriverResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &drivers); err != nil {
		t.Fatalf("decode: %v. body: %s", err, recorder.Body)
	}
	if len(drivers) != 1 {
		t.Fatalf("got %d drivers, want 1", len(drivers))
	}
	if drivers[0].ID != "a-session" {
		t.Errorf("id = %q, want the session pseudonym", drivers[0].ID)
	}
}

func TestNearbyDriversBandIsDerivedNotStored(t *testing.T) {
	// There is no band column. The band served has to come from scoring the
	// stored history, so a position cannot claim experience it has not earned.
	router, mock := newRouter(t)

	mock.ExpectQuery("FROM driver_positions").
		WillReturnRows(sqlmock.NewRows(nearbyColumns).AddRow(
			// a brand new learner: 30, Learning
			position("learner", 43.1566, -79.9242, "right", 34.0, 0, "g1", 0, 0)...,
		))

	request := httptest.NewRequest(http.MethodGet, "/api/v1/nearby-drivers", nil)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	var drivers []NearbyDriverResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &drivers); err != nil {
		t.Fatalf("decode: %v. body: %s", err, recorder.Body)
	}
	if len(drivers) != 1 {
		t.Fatalf("got %d drivers, want 1", len(drivers))
	}
	if drivers[0].Band != "learning" {
		t.Errorf("band = %q, want learning (derived from a 0-year G1)", drivers[0].Band)
	}
	if drivers[0].BandGuidance == "" {
		t.Error("the guidance is what a nearby driver should act on; it must be served")
	}
}

func TestAnOptedInVehicleIsServedAndPhrased(t *testing.T) {
	router, mock := newRouter(t)

	mock.ExpectQuery("FROM driver_positions").
		WillReturnRows(sqlmock.NewRows(nearbyColumns).AddRow(
			positionWithVehicle("s1", "silver", "sedan",
				43.1566, -79.9242, "right", 12.0, 4, "g2", 0, 1)...,
		))

	request := httptest.NewRequest(http.MethodGet, "/api/v1/nearby-drivers", nil)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	var drivers []NearbyDriverResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &drivers); err != nil {
		t.Fatalf("decode: %v. body: %s", err, recorder.Body)
	}
	if len(drivers) != 1 {
		t.Fatalf("got %d drivers, want 1", len(drivers))
	}
	if drivers[0].Vehicle == nil {
		t.Fatal("the opted-in descriptor was not served")
	}
	if drivers[0].Vehicle.Colour != "silver" || drivers[0].Vehicle.Body != "sedan" {
		t.Errorf("vehicle = %+v, want silver sedan", *drivers[0].Vehicle)
	}
	if drivers[0].Describes != "the silver sedan" {
		t.Errorf("describes = %q, want \"the silver sedan\"", drivers[0].Describes)
	}
}

func TestADriverWhoSharedNothingIsStillReferable(t *testing.T) {
	router, mock := newRouter(t)

	mock.ExpectQuery("FROM driver_positions").
		WillReturnRows(sqlmock.NewRows(nearbyColumns).AddRow(
			position("s2", 43.1566, -79.9242, "left", -8.0, 4, "g2", 0, 1)...,
		))

	request := httptest.NewRequest(http.MethodGet, "/api/v1/nearby-drivers", nil)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	var drivers []NearbyDriverResponse
	json.Unmarshal(recorder.Body.Bytes(), &drivers)

	if len(drivers) != 1 {
		t.Fatalf("got %d drivers, want 1", len(drivers))
	}
	if drivers[0].Vehicle != nil {
		t.Error("a driver who shared no descriptor got one anyway")
	}
	if drivers[0].Describes != "the driver on your left" {
		t.Errorf("describes = %q, want a positional fallback", drivers[0].Describes)
	}
}

func TestDriversBeyondTheRadiusAreExcluded(t *testing.T) {
	router, mock := newRouter(t)

	mock.ExpectQuery("FROM driver_positions").
		WillReturnRows(sqlmock.NewRows(nearbyColumns).
			AddRow(position("close", 43.1566, -79.9242, "right", 34.0, 4, "g2", 0, 1)...).
			// Toronto, about 60 km away.
			AddRow(position("far", 43.6532, -79.3832, "left", 10.0, 4, "g2", 0, 1)...))

	request := httptest.NewRequest(http.MethodGet,
		"/api/v1/nearby-drivers?lat=43.1566&lon=-79.9242&radius_m=1500", nil)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	var drivers []NearbyDriverResponse
	json.Unmarshal(recorder.Body.Bytes(), &drivers)

	if len(drivers) != 1 {
		t.Fatalf("got %d drivers, want 1 within 1500m", len(drivers))
	}
	if drivers[0].ID != "close" {
		t.Errorf("kept %q, want the nearby one", drivers[0].ID)
	}
}

func TestDriversAreSortedNearestFirst(t *testing.T) {
	router, mock := newRouter(t)

	mock.ExpectQuery("FROM driver_positions").
		WillReturnRows(sqlmock.NewRows(nearbyColumns).
			AddRow(position("far-ahead", 43.1566, -79.9242, "left", 205.0, 4, "g2", 0, 1)...).
			AddRow(position("just-behind", 43.1566, -79.9242, "centre", -22.0, 4, "g2", 0, 1)...).
			AddRow(position("ahead", 43.1566, -79.9242, "right", 34.0, 4, "g2", 0, 1)...))

	request := httptest.NewRequest(http.MethodGet, "/api/v1/nearby-drivers", nil)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	var drivers []NearbyDriverResponse
	json.Unmarshal(recorder.Body.Bytes(), &drivers)

	if len(drivers) != 3 {
		t.Fatalf("got %d drivers, want 3", len(drivers))
	}
	// Nearest by absolute distance: behind still counts as near.
	if drivers[0].ID != "just-behind" {
		t.Errorf("first = %q, want just-behind (-22m is the closest)", drivers[0].ID)
	}
	if drivers[2].ID != "far-ahead" {
		t.Errorf("last = %q, want far-ahead", drivers[2].ID)
	}
}

func TestAnEmptyResultIsAnEmptyArrayNotNull(t *testing.T) {
	// `null` would make every client handle a second empty case. An empty JSON
	// array is one shape to decode.
	router, mock := newRouter(t)

	mock.ExpectQuery("FROM driver_positions").
		WillReturnRows(sqlmock.NewRows(nearbyColumns))

	request := httptest.NewRequest(http.MethodGet, "/api/v1/nearby-drivers", nil)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	if got := strings.TrimSpace(recorder.Body.String()); got != "[]" {
		t.Errorf("body = %s, want []", got)
	}
}

func TestABadCoordinateIsRejected(t *testing.T) {
	router, _ := newRouter(t)

	for _, query := range []string{
		"?lat=not-a-number",
		"?lat=200",
		"?lon=-999",
		"?radius_m=0",
		"?radius_m=abc",
	} {
		request := httptest.NewRequest(http.MethodGet, "/api/v1/nearby-drivers"+query, nil)
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, request)

		if recorder.Code != http.StatusBadRequest {
			t.Errorf("%s: status = %d, want 400", query, recorder.Code)
		}
	}
}

func TestAnAbsentCoordinateDefaultsToMountHope(t *testing.T) {
	router, mock := newRouter(t)

	mock.ExpectQuery("FROM driver_positions").
		WillReturnRows(sqlmock.NewRows(nearbyColumns).AddRow(
			position("seeded", 43.1597, -79.9229, "right", 34.0, 0, "g1", 0, 0)...,
		))

	request := httptest.NewRequest(http.MethodGet, "/api/v1/nearby-drivers", nil)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", recorder.Code)
	}

	var drivers []NearbyDriverResponse
	json.Unmarshal(recorder.Body.Bytes(), &drivers)
	if len(drivers) != 1 {
		t.Errorf("a bare request should still answer from Mount Hope, got %d drivers",
			len(drivers))
	}
}

func TestACorruptRowFailsLoudlyRatherThanServingNonsense(t *testing.T) {
	// The CHECK constraints make this unlikely, but unlikely is not impossible,
	// and a driver with an unparseable licence class must not become a
	// confident-looking band.
	router, mock := newRouter(t)

	mock.ExpectQuery("FROM driver_positions").
		WillReturnRows(sqlmock.NewRows(nearbyColumns).AddRow(
			position("corrupt", 43.1566, -79.9242, "right", 34.0, 4, "class5", 0, 0)...,
		))

	request := httptest.NewRequest(http.MethodGet, "/api/v1/nearby-drivers", nil)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want 500 for an unparseable row", recorder.Code)
	}
	if strings.Contains(recorder.Body.String(), "class5") {
		t.Error("an internal error must not echo raw row content to the client")
	}
}
