package footage

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/go-chi/chi"

	"maplelane/pkg/domain"
	"maplelane/pkg/storage"
)

// liveSession stands in for the sessions store.
type liveSession struct{ err error }

func (l liveSession) Find(ctx context.Context, id string) (domain.DriveSession, error) {
	if l.err != nil {
		return domain.DriveSession{}, l.err
	}
	return domain.DriveSession{ID: id, ExpiresAt: time.Now().Add(time.Hour)}, nil
}

var segmentColumns = []string{
	"id", "session_id", "sequence", "kind", "storage_key", "size_bytes",
	"recorded_at", "pinned", "pinned_at", "pin_reason",
}

func newRouter(t *testing.T, sessions SessionLookup) (chi.Router, sqlmock.Sqlmock, storage.Store) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock: %v", err)
	}
	t.Cleanup(func() { db.Close() })

	blobs, err := storage.NewLocalStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	router := chi.NewRouter()
	router.Route("/api/v1", func(r chi.Router) { RegisterRoutes(r, db, blobs, sessions) })
	return router, mock, blobs
}

func TestUploadStoresTheBlobAndIndexesIt(t *testing.T) {
	router, mock, blobs := newRouter(t, liveSession{})

	mock.ExpectQuery("INSERT INTO footage_segments").
		WillReturnRows(sqlmock.NewRows(segmentColumns).AddRow(
			"seg-1", "drive-1", 7, "road", "drive-1/road-000007.enc", 11,
			time.Now(), false, nil, "",
		))
	mock.ExpectExec("UPDATE drive_sessions").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery("FROM footage_segments").WillReturnRows(sqlmock.NewRows(segmentColumns))

	request := httptest.NewRequest(http.MethodPut,
		"/api/v1/drive-sessions/drive-1/footage/7?kind=road",
		strings.NewReader("ciphertext!"))
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201. body: %s", recorder.Code, recorder.Body)
	}

	// The bytes actually reached storage, unchanged.
	reader, size, err := blobs.Get(context.Background(), "drive-1/road-000007.enc")
	if err != nil {
		t.Fatalf("blob was not stored: %v", err)
	}
	defer reader.Close()
	if size != 11 {
		t.Errorf("stored %d bytes, want 11", size)
	}
}

// Uploading is the heartbeat the dead man's switch watches. If it stops
// being recorded, a crashed drive is never noticed.
func TestUploadRecordsTheHeartbeat(t *testing.T) {
	router, mock, _ := newRouter(t, liveSession{})

	mock.ExpectQuery("INSERT INTO footage_segments").
		WillReturnRows(sqlmock.NewRows(segmentColumns).AddRow(
			"seg-1", "drive-1", 1, "road", "drive-1/road-000001.enc", 1,
			time.Now(), false, nil, "",
		))
	mock.ExpectExec("UPDATE drive_sessions SET last_upload_at").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery("FROM footage_segments").WillReturnRows(sqlmock.NewRows(segmentColumns))

	request := httptest.NewRequest(http.MethodPut,
		"/api/v1/drive-sessions/drive-1/footage/1", strings.NewReader("x"))
	router.ServeHTTP(httptest.NewRecorder(), request)

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("the heartbeat was not recorded: %v", err)
	}
}

func TestUploadRejectsABadSequenceOrKind(t *testing.T) {
	router, _, _ := newRouter(t, liveSession{})

	for _, url := range []string{
		"/api/v1/drive-sessions/drive-1/footage/abc",
		"/api/v1/drive-sessions/drive-1/footage/-1",
		"/api/v1/drive-sessions/drive-1/footage/1?kind=dashboard",
		"/api/v1/drive-sessions/drive-1/footage/1?kind=ROAD",
	} {
		request := httptest.NewRequest(http.MethodPut, url, strings.NewReader("x"))
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, request)

		if recorder.Code != http.StatusBadRequest {
			t.Errorf("%s: status = %d, want 400", url, recorder.Code)
		}
	}
}

// A stale client must not be able to fill storage with footage attached to a
// drive nobody can reach.
func TestUploadToADeadSessionIsRefusedBeforeAnythingIsWritten(t *testing.T) {
	router, _, blobs := newRouter(t, liveSession{err: domain.ErrSessionExpired})

	request := httptest.NewRequest(http.MethodPut,
		"/api/v1/drive-sessions/drive-1/footage/1", strings.NewReader("x"))
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusGone {
		t.Errorf("status = %d, want 410", recorder.Code)
	}

	objects, err := blobs.List(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	if len(objects) != 0 {
		t.Errorf("a refused upload wrote %d blobs", len(objects))
	}
}

func TestListReportsTheWindowShape(t *testing.T) {
	router, mock, _ := newRouter(t, liveSession{})

	mock.ExpectQuery("FROM footage_segments").
		WillReturnRows(sqlmock.NewRows(segmentColumns).
			AddRow("s2", "drive-1", 2, "road", "k2", 100, time.Now(), false, nil, "").
			AddRow("s1", "drive-1", 1, "road", "k1", 200, time.Now(), true,
				time.Now(), "silence"))

	request := httptest.NewRequest(http.MethodGet, "/api/v1/drive-sessions/drive-1/footage", nil)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	var window WindowResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &window); err != nil {
		t.Fatalf("decode: %v. body: %s", err, recorder.Body)
	}

	if len(window.Segments) != 2 {
		t.Fatalf("got %d segments, want 2", len(window.Segments))
	}
	if window.TotalBytes != 300 {
		t.Errorf("total = %d, want 300", window.TotalBytes)
	}
	// A client should not have to hardcode the retention shape.
	if window.WindowSeconds != 900 || window.SegmentSeconds != 300 {
		t.Errorf("window = %ds / %ds, want 900 / 300",
			window.WindowSeconds, window.SegmentSeconds)
	}
	if window.Segments[1].PinReason != "silence" {
		t.Errorf("pin reason = %q, want silence", window.Segments[1].PinReason)
	}
}

// "silence" is the service's own signal. A client that could claim it could
// forge the crash marker.
func TestAClientCannotClaimTheSilencePinReason(t *testing.T) {
	router, mock, _ := newRouter(t, liveSession{})

	mock.ExpectExec("UPDATE footage_segments").
		WithArgs("drive-1", string(domain.PinnedByDriver)).
		WillReturnResult(sqlmock.NewResult(0, 3))

	request := httptest.NewRequest(http.MethodPost,
		"/api/v1/drive-sessions/drive-1/footage/pin",
		strings.NewReader(`{"reason":"silence"}`))
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d. body: %s", recorder.Code, recorder.Body)
	}
	// The expectation above asserts it fell back to "driver".
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("a client forged the silence reason: %v", err)
	}
}

func TestPinAcceptsImpact(t *testing.T) {
	router, mock, _ := newRouter(t, liveSession{})

	mock.ExpectExec("UPDATE footage_segments").
		WithArgs("drive-1", string(domain.PinnedByImpact)).
		WillReturnResult(sqlmock.NewResult(0, 6))

	request := httptest.NewRequest(http.MethodPost,
		"/api/v1/drive-sessions/drive-1/footage/pin",
		strings.NewReader(`{"reason":"impact"}`))
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	var response PinResponse
	json.Unmarshal(recorder.Body.Bytes(), &response)
	if response.Pinned != 6 {
		t.Errorf("pinned = %d, want 6", response.Pinned)
	}
	if response.KeptForHours != 72 {
		t.Errorf("kept for %d hours, want 72", response.KeptForHours)
	}
}

// The download must be plainly labelled as ciphertext so nobody wastes time
// trying to play it, and must never claim to be video.
func TestDownloadStreamsCiphertextAndSaysSo(t *testing.T) {
	router, mock, blobs := newRouter(t, liveSession{})

	if err := blobs.Put(context.Background(), "drive-1/road-000001.enc",
		strings.NewReader("sealed-bytes"), 12, ""); err != nil {
		t.Fatal(err)
	}

	mock.ExpectQuery("FROM footage_segments WHERE id").
		WillReturnRows(sqlmock.NewRows(segmentColumns).AddRow(
			"seg-1", "drive-1", 1, "road", "drive-1/road-000001.enc", 12,
			time.Now(), false, nil, ""))

	request := httptest.NewRequest(http.MethodGet, "/api/v1/footage/seg-1", nil)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d. body: %s", recorder.Code, recorder.Body)
	}
	if recorder.Body.String() != "sealed-bytes" {
		t.Errorf("body = %q", recorder.Body.String())
	}
	if got := recorder.Header().Get("X-Maple-Lane-Encrypted"); got != "true" {
		t.Error("the response did not declare itself encrypted")
	}
	if got := recorder.Header().Get("Content-Type"); got != "application/octet-stream" {
		t.Errorf("content type = %q; this is not playable video", got)
	}
}

func TestDownloadingMissingFootageIsNotFound(t *testing.T) {
	router, mock, _ := newRouter(t, liveSession{})

	mock.ExpectQuery("FROM footage_segments WHERE id").
		WillReturnRows(sqlmock.NewRows(segmentColumns))

	request := httptest.NewRequest(http.MethodGet, "/api/v1/footage/nope", nil)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404", recorder.Code)
	}
}
