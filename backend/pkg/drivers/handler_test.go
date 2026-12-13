package drivers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/go-chi/chi"

	"maplelane/pkg/auth"
)

// Handler tests over real HTTP, with the database faked at the driver level.
//
// sqlmock implements database/sql, so these exercise the genuine router,
// handler, store and JSON encoder — everything except Postgres itself. What
// they verify is the part a domain test cannot: status codes, the shape of the
// response, and that a validation failure reaches the client as something it
// can act on.

func newRouter(t *testing.T) (chi.Router, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	t.Cleanup(func() { db.Close() })

	router := chi.NewRouter()
	router.Route("/api/v1", func(r chi.Router) {
		// The same middleware main.go installs. Without it there is no
		// subject in the context and every authorized handler refuses — which
		// is the correct behaviour, and worth having the tests exercise
		// rather than bypass.
		r.Use(auth.Middleware(auth.ModeOff, nil))
		RegisterPublicRoutes(r, db)
		RegisterRoutes(r, db)
	})
	return router, mock
}

// requiredRouter is the same service with authentication switched on.
func requiredRouter(t *testing.T, signer *auth.Signer) (chi.Router, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	t.Cleanup(func() { db.Close() })

	router := chi.NewRouter()
	router.Route("/api/v1", func(r chi.Router) {
		r.Use(auth.Middleware(auth.ModeRequired, signer))
		RegisterPublicRoutes(r, db)
		RegisterRoutes(r, db)
	})
	return router, mock
}

var driverColumnNames = []string{
	"id", "years_licensed", "licence_class",
	"at_fault_collisions", "insurance_claims", "joined_at",
}

func TestCreateDriverReturnsTheComputedScore(t *testing.T) {
	router, mock := newRouter(t)

	mock.ExpectQuery("INSERT INTO drivers").
		WithArgs(4, "g2", 0, 1).
		WillReturnRows(sqlmock.NewRows(driverColumnNames).AddRow(
			"7c3f1a2e-5b6d-4e8f-9a0b-1c2d3e4f5a6b", 4, "g2", 0, 1,
			time.Date(2026, 12, 13, 16, 0, 0, 0, time.UTC),
		))

	body := `{"years_licensed":4,"licence_class":"g2","at_fault_collisions":0,"insurance_claims":1}`
	request := httptest.NewRequest(http.MethodPost, "/api/v1/drivers", strings.NewReader(body))
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201. body: %s", recorder.Code, recorder.Body)
	}

	var response DriverResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode: %v", err)
	}

	// The worked example: 4 years (24) + G2 (12) + no collisions (30) - 1
	// claim (4) = 62, Building.
	if response.Score.Value != 62 {
		t.Errorf("score = %d, want 62", response.Score.Value)
	}
	if response.Score.Band != "building" {
		t.Errorf("band = %q, want building", response.Score.Band)
	}
	if len(response.Score.Contributions) != 4 {
		t.Errorf("contributions = %d, want 4", len(response.Score.Contributions))
	}
	if response.History.LicenceDisplay != "G2" {
		t.Errorf("licence display = %q, want G2", response.History.LicenceDisplay)
	}
}

func TestCreateDriverRejectsALearnerLicensedForADecade(t *testing.T) {
	router, _ := newRouter(t)

	// No ExpectQuery: validation must fail before the store is reached. If the
	// handler ever hits the database first, sqlmock's unmet-expectation check
	// is not what catches it — the absence of an expectation is.
	body := `{"years_licensed":10,"licence_class":"g1","at_fault_collisions":0,"insurance_claims":0}`
	request := httptest.NewRequest(http.MethodPost, "/api/v1/drivers", strings.NewReader(body))
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422. body: %s", recorder.Code, recorder.Body)
	}

	var envelope struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &envelope); err != nil {
		t.Fatalf("decode: %v", err)
	}

	if envelope.Code != "validation_failed" {
		t.Errorf("code = %q, want validation_failed", envelope.Code)
	}
	// The apps show this sentence to the driver, so it has to explain itself.
	if !strings.Contains(envelope.Message, "G1") {
		t.Errorf("message = %q, want it to mention the G1 rule", envelope.Message)
	}
}

func TestCreateDriverDistinguishesAMissingFieldFromAZero(t *testing.T) {
	// "0 years licensed, G1" is a real and important answer — a brand new
	// learner — and must not be confused with "this field was absent".
	router, mock := newRouter(t)

	mock.ExpectQuery("INSERT INTO drivers").
		WithArgs(0, "g1", 0, 0).
		WillReturnRows(sqlmock.NewRows(driverColumnNames).AddRow(
			"new-learner", 0, "g1", 0, 0, time.Now(),
		))

	body := `{"years_licensed":0,"licence_class":"g1","at_fault_collisions":0,"insurance_claims":0}`
	request := httptest.NewRequest(http.MethodPost, "/api/v1/drivers", strings.NewReader(body))
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusCreated {
		t.Fatalf("a brand new learner must be accepted; status = %d, body: %s",
			recorder.Code, recorder.Body)
	}

	var response DriverResponse
	json.Unmarshal(recorder.Body.Bytes(), &response)
	if response.Score.Value != 30 {
		t.Errorf("score = %d, want 30", response.Score.Value)
	}
}

func TestAnOmittedFieldIsRejectedRatherThanTreatedAsZero(t *testing.T) {
	router, _ := newRouter(t)

	body := `{"licence_class":"g2","at_fault_collisions":0,"insurance_claims":0}`
	request := httptest.NewRequest(http.MethodPost, "/api/v1/drivers", strings.NewReader(body))
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want 422 for a missing field", recorder.Code)
	}
	if !strings.Contains(recorder.Body.String(), "years_licensed") {
		t.Errorf("the error should name the missing field, got %s", recorder.Body)
	}
}

func TestMalformedJSONIsABadRequestNotAValidationFailure(t *testing.T) {
	router, _ := newRouter(t)

	request := httptest.NewRequest(http.MethodPost, "/api/v1/drivers",
		strings.NewReader(`{"years_licensed":`))
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	// 400 and 422 mean different things to the apps: one is a bug, the other
	// is something to show the driver.
	if recorder.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", recorder.Code)
	}
}

func TestGetMissingDriverIsNotFound(t *testing.T) {
	router, mock := newRouter(t)

	mock.ExpectQuery("SELECT").
		WithArgs("nobody").
		WillReturnError(sqlmock.ErrCancelled)

	request := httptest.NewRequest(http.MethodGet, "/api/v1/drivers/nobody", nil)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	// A query error that is not ErrNoRows is a 500; this test pins that a
	// cancelled query does not masquerade as a missing driver.
	if recorder.Code == http.StatusNotFound {
		t.Error("a failed query must not be reported as a missing driver")
	}
}

func TestDeleteDriverReturnsNoContent(t *testing.T) {
	router, mock := newRouter(t)

	mock.ExpectExec("DELETE FROM drivers").
		WithArgs("abc").
		WillReturnResult(sqlmock.NewResult(0, 1))

	request := httptest.NewRequest(http.MethodDelete, "/api/v1/drivers/abc", nil)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusNoContent {
		t.Errorf("status = %d, want 204", recorder.Code)
	}
	if recorder.Body.Len() != 0 {
		t.Errorf("204 must carry no body, got %s", recorder.Body)
	}
}

func TestDeletingSomebodyElsesProfileIsNotFound(t *testing.T) {
	router, mock := newRouter(t)

	mock.ExpectExec("DELETE FROM drivers").
		WithArgs("ghost").
		WillReturnResult(sqlmock.NewResult(0, 0))

	request := httptest.NewRequest(http.MethodDelete, "/api/v1/drivers/ghost", nil)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404", recorder.Code)
	}
}

func TestScorePreviewComputesWithoutTouchingTheDatabase(t *testing.T) {
	// No expectations at all: a preview that wrote a row would be a bug, and
	// sqlmock fails on any unexpected call.
	router, mock := newRouter(t)

	body := `{"years_licensed":25,"licence_class":"g","at_fault_collisions":0,"insurance_claims":0}`
	request := httptest.NewRequest(http.MethodPost, "/api/v1/score-preview",
		strings.NewReader(body))
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200. body: %s", recorder.Code, recorder.Body)
	}

	var score ScoreResponse
	json.Unmarshal(recorder.Body.Bytes(), &score)
	if score.Value != 100 {
		t.Errorf("score = %d, want 100", score.Value)
	}
	if score.Band != "seasoned" {
		t.Errorf("band = %q, want seasoned", score.Band)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("score-preview touched the database: %v", err)
	}
}

func TestScoringModelIsServedWithoutTheDatabase(t *testing.T) {
	router, mock := newRouter(t)

	request := httptest.NewRequest(http.MethodGet, "/api/v1/scoring-model", nil)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", recorder.Code)
	}

	var model ScoringModelResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &model); err != nil {
		t.Fatalf("decode: %v", err)
	}

	if len(model.Bands) != 4 {
		t.Errorf("bands = %d, want 4", len(model.Bands))
	}
	if !model.Provisional {
		t.Error("the weighting is provisional and the response should say so")
	}
	// The scale must be covered exactly, or a client's band bar will not fill.
	total := 0
	for _, band := range model.Bands {
		total += band.Upper - band.Lower + 1
	}
	if total != 101 {
		t.Errorf("band ranges cover %d values, want 101", total)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("scoring-model touched the database: %v", err)
	}
}

func TestDriverResponseCarriesTheScoreForYourself(t *testing.T) {
	// The counterpart to the nearby-driver privacy tests: your own profile
	// absolutely must include the number. Privacy is about other people.
	router, mock := newRouter(t)

	mock.ExpectQuery("SELECT").
		WithArgs("me").
		WillReturnRows(sqlmock.NewRows(driverColumnNames).AddRow(
			"me", 12, "g", 0, 0, time.Now(),
		))

	request := httptest.NewRequest(http.MethodGet, "/api/v1/drivers/me", nil)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200. body: %s", recorder.Code, recorder.Body)
	}
	if !strings.Contains(recorder.Body.String(), `"value":100`) {
		t.Errorf("your own profile must carry your score, got %s", recorder.Body)
	}
}

// MARK: authorization, in both modes

// With auth off, a request is attributed to whatever driver it names, so the
// check passes and behaviour is unchanged. This is what lets the service ship
// with the checks already in place.
func TestWithAuthOffAnyoneMayReadAProfile(t *testing.T) {
	router, mock := newRouter(t)

	mock.ExpectQuery("SELECT").
		WithArgs("someone").
		WillReturnRows(sqlmock.NewRows(driverColumnNames).AddRow(
			"someone", 4, "g2", 0, 1, time.Now(),
		))

	request := httptest.NewRequest(http.MethodGet, "/api/v1/drivers/someone", nil)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Errorf("status = %d, want 200 while auth is off", recorder.Code)
	}
}

// The hole this closes: today anyone who guesses a driver UUID can read,
// overwrite or delete that profile. With auth on, a token for one driver
// cannot touch another.
func TestWithAuthOnAProfileIsNotReadableByAnotherDriver(t *testing.T) {
	signer := auth.NewSignerWithKey([]byte("a-test-signing-key-at-least-32-bytes-long"))
	router, _ := requiredRouter(t, signer)

	token, _, err := signer.Issue("driver-a", time.Now())
	if err != nil {
		t.Fatal(err)
	}

	// No ExpectQuery: the refusal must happen before the database is touched.
	request := httptest.NewRequest(http.MethodGet, "/api/v1/drivers/driver-b", nil)
	request.Header.Set("Authorization", "Bearer "+token)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", recorder.Code)
	}
	// The refusal must not confirm that driver-b exists.
	if strings.Contains(recorder.Body.String(), "driver-b") {
		t.Error("the refusal echoed the id it refused, confirming it exists")
	}
}

func TestWithAuthOnYourOwnProfileIsReadable(t *testing.T) {
	signer := auth.NewSignerWithKey([]byte("a-test-signing-key-at-least-32-bytes-long"))
	router, mock := requiredRouter(t, signer)

	token, _, err := signer.Issue("driver-a", time.Now())
	if err != nil {
		t.Fatal(err)
	}

	mock.ExpectQuery("SELECT").
		WithArgs("driver-a").
		WillReturnRows(sqlmock.NewRows(driverColumnNames).AddRow(
			"driver-a", 4, "g2", 0, 1, time.Now(),
		))

	request := httptest.NewRequest(http.MethodGet, "/api/v1/drivers/driver-a", nil)
	request.Header.Set("Authorization", "Bearer "+token)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200. body: %s", recorder.Code, recorder.Body)
	}
}

func TestWithAuthOnDeletingAnotherProfileIsRefused(t *testing.T) {
	signer := auth.NewSignerWithKey([]byte("a-test-signing-key-at-least-32-bytes-long"))
	router, _ := requiredRouter(t, signer)

	token, _, err := signer.Issue("driver-a", time.Now())
	if err != nil {
		t.Fatal(err)
	}

	request := httptest.NewRequest(http.MethodDelete, "/api/v1/drivers/driver-b", nil)
	request.Header.Set("Authorization", "Bearer "+token)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusForbidden {
		t.Errorf("status = %d, want 403 — a token must not delete another profile", recorder.Code)
	}
}
