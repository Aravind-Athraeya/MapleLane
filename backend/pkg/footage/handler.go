package footage

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi"

	"maplelane/pkg/domain"
	"maplelane/pkg/httpx"
)

// MaxSegmentBytes caps one upload.
//
// Five minutes of 720p at 1.5 Mbps is about 56 MB; 128 MB leaves room for a
// higher bitrate without letting a buggy or hostile client post a gigabyte
// into the rolling window.
const MaxSegmentBytes = 128 << 20

// SegmentResponse describes one stored blob.
//
// There is no URL in here, and no key material. Playback goes through
// GET /footage/{id}, which checks the caller owns the drive — a signed URL
// would be a link that works for anybody holding it.
type SegmentResponse struct {
	ID         string    `json:"id"`
	Sequence   int       `json:"sequence" example:"7"`
	Kind       string    `json:"kind" example:"road" enums:"road,cabin"`
	SizeBytes  int64     `json:"size_bytes" example:"58720256"`
	RecordedAt time.Time `json:"recorded_at"`
	Pinned     bool      `json:"pinned" example:"false"`
	PinReason  string    `json:"pin_reason,omitempty" example:"silence" enums:"driver,silence,impact"`
} // @name SegmentResponse

func newSegmentResponse(s domain.FootageSegment) SegmentResponse {
	return SegmentResponse{
		ID:         s.ID,
		Sequence:   s.Sequence,
		Kind:       string(s.Kind),
		SizeBytes:  s.SizeBytes,
		RecordedAt: s.RecordedAt,
		Pinned:     s.Pinned,
		PinReason:  string(s.PinReason),
	}
}

// WindowResponse is a drive's rolling window.
type WindowResponse struct {
	Segments []SegmentResponse `json:"segments"`
	// WindowSeconds is how much driving is retained per camera, so a client
	// knows the shape of the window without hardcoding it.
	WindowSeconds int `json:"window_seconds" example:"900"`
	// SegmentSeconds is how much one blob should cover.
	SegmentSeconds int   `json:"segment_seconds" example:"300"`
	TotalBytes     int64 `json:"total_bytes"`
} // @name WindowResponse

// UploadSegment stores one encrypted blob of footage.
//
// @Summary      Upload a footage segment
// @Description  Stores one encrypted segment of the rolling window. The body is raw ciphertext — the phone seals it before upload and keeps the key in its secure element, so the service stores footage it is permanently unable to watch. Uploading also acts as the drive's heartbeat: a drive that stops uploading without ending is treated as a collision and has its window frozen.
// @Tags         Footage
// @Accept       application/octet-stream
// @Produce      json
// @Param        id        path      string  true  "Drive session ID"  format(uuid)
// @Param        sequence  path      int     true  "Monotonic segment number"
// @Param        kind      query     string  false "Which camera"  Enums(road, cabin)  default(road)
// @Success      201       {object}  SegmentResponse
// @Failure      400       {object}  ErrorResponse  "Bad sequence, kind or empty body"
// @Failure      404       {object}  ErrorResponse  "No such drive session"
// @Failure      410       {object}  ErrorResponse  "The drive session has ended"
// @Failure      413       {object}  ErrorResponse  "Segment too large"
// @Router       /drive-sessions/{id}/footage/{sequence} [put]
func UploadSegment(w http.ResponseWriter, r *http.Request, store *Store, sessions SessionLookup) {
	sessionID := chi.URLParam(r, "id")

	sequence, err := strconv.Atoi(chi.URLParam(r, "sequence"))
	if err != nil || sequence < 0 {
		httpx.Error(w, http.StatusBadRequest, httpx.CodeBadRequest,
			"sequence must be a non-negative integer")
		return
	}

	kind := domain.FootageKind(r.URL.Query().Get("kind"))
	if kind == "" {
		kind = domain.FootageRoad
	}
	if !kind.Valid() {
		httpx.Error(w, http.StatusBadRequest, httpx.CodeBadRequest,
			"kind must be road or cabin")
		return
	}

	// Confirms the drive exists and is live before writing a blob, so a
	// stale client cannot fill storage with footage nobody can reach.
	if _, err := sessions.Find(r.Context(), sessionID); err != nil {
		httpx.DomainError(w, err)
		return
	}

	body := http.MaxBytesReader(w, r.Body, MaxSegmentBytes)
	defer body.Close()

	segment, err := store.Record(r.Context(), sessionID, sequence, kind, body, r.ContentLength)
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			httpx.Error(w, http.StatusRequestEntityTooLarge, httpx.CodeBadRequest,
				"That segment is larger than this tier allows.")
			return
		}
		httpx.DomainError(w, err)
		return
	}

	httpx.JSON(w, http.StatusCreated, newSegmentResponse(segment))
}

// ListWindow returns what is currently retained for a drive.
//
// @Summary      List a drive's footage
// @Description  Returns the segments currently retained for a drive, newest first, with the window shape so a client need not hardcode it. Sizes only — the bytes come from GET /footage/{id}.
// @Tags         Footage
// @Produce      json
// @Param        id  path  string  true  "Drive session ID"  format(uuid)
// @Success      200  {object}  WindowResponse
// @Failure      404  {object}  ErrorResponse  "No such drive session"
// @Router       /drive-sessions/{id}/footage [get]
func ListWindow(w http.ResponseWriter, r *http.Request, store *Store, sessions SessionLookup) {
	sessionID := chi.URLParam(r, "id")

	if _, err := sessions.Find(r.Context(), sessionID); err != nil {
		httpx.DomainError(w, err)
		return
	}

	segments, err := store.List(r.Context(), sessionID)
	if err != nil {
		httpx.DomainError(w, err)
		return
	}

	out := make([]SegmentResponse, 0, len(segments))
	var total int64
	for _, segment := range segments {
		out = append(out, newSegmentResponse(segment))
		total += segment.SizeBytes
	}

	httpx.JSON(w, http.StatusOK, WindowResponse{
		Segments:       out,
		WindowSeconds:  int((time.Duration(domain.RollingWindowSegments) * domain.SegmentLength).Seconds()),
		SegmentSeconds: int(domain.SegmentLength.Seconds()),
		TotalBytes:     total,
	})
}

// PinRequest freezes a window.
type PinRequest struct {
	// Reason is why. "driver" is somebody tapping Keep; "impact" is a
	// hard-braking trigger the phone detected.
	Reason string `json:"reason" example:"impact" enums:"driver,impact"`
} // @name PinRequest

// PinResponse reports what was frozen.
type PinResponse struct {
	Pinned int64 `json:"pinned" example:"6"`
	// KeptForHours is how long frozen footage survives.
	KeptForHours int `json:"kept_for_hours" example:"72"`
} // @name PinResponse

// PinWindow freezes a drive's footage so the rolling delete stops touching it.
//
// @Summary      Keep this drive's footage
// @Description  Freezes everything currently retained for a drive so the rolling delete leaves it alone, for 72 hours. This is the driver tapping Keep, or the phone reporting a hard-braking trigger. The service also freezes a window on its own when a drive stops uploading without ending — a destroyed phone cannot ask.
// @Tags         Footage
// @Accept       json
// @Produce      json
// @Param        id    path      string      true  "Drive session ID"  format(uuid)
// @Param        body  body      PinRequest  false "Why"
// @Success      200   {object}  PinResponse
// @Failure      404   {object}  ErrorResponse  "No such drive session"
// @Router       /drive-sessions/{id}/footage/pin [post]
func PinWindow(w http.ResponseWriter, r *http.Request, store *Store, sessions SessionLookup) {
	sessionID := chi.URLParam(r, "id")

	if _, err := sessions.Find(r.Context(), sessionID); err != nil {
		httpx.DomainError(w, err)
		return
	}

	reason := domain.PinnedByDriver
	var payload PinRequest
	if err := json.NewDecoder(r.Body).Decode(&payload); err == nil && payload.Reason != "" {
		candidate := domain.PinReason(payload.Reason)
		// "silence" is the service's to assign, never a client's: letting a
		// caller claim it would let them forge the crash signal.
		if candidate == domain.PinnedByDriver || candidate == domain.PinnedByImpact {
			reason = candidate
		}
	}

	pinned, err := store.Pin(r.Context(), sessionID, reason)
	if err != nil {
		httpx.DomainError(w, err)
		return
	}

	httpx.JSON(w, http.StatusOK, PinResponse{
		Pinned:       pinned,
		KeptForHours: int(domain.PinnedRetention.Hours()),
	})
}

// DownloadSegment streams one encrypted blob back.
//
// @Summary      Download a footage segment
// @Description  Streams the raw ciphertext of one segment. It is useless without the key, which never left the phone that recorded it — decryption and export to a playable file happen on the device.
// @Tags         Footage
// @Produce      application/octet-stream
// @Param        id  path  string  true  "Segment ID"  format(uuid)
// @Success      200  {file}    binary
// @Failure      404  {object}  ErrorResponse  "No such segment"
// @Router       /footage/{id} [get]
func DownloadSegment(w http.ResponseWriter, r *http.Request, store *Store) {
	segment, reader, err := store.Open(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		if errors.Is(err, ErrSegmentNotFound) {
			httpx.Error(w, http.StatusNotFound, httpx.CodeNotFound, "No such footage.")
			return
		}
		httpx.DomainError(w, err)
		return
	}
	defer reader.Close()

	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Length", strconv.FormatInt(segment.SizeBytes, 10))
	// Says plainly what this is, so nobody wastes time trying to play it.
	w.Header().Set("X-Maple-Lane-Encrypted", "true")
	w.WriteHeader(http.StatusOK)

	if _, err := io.Copy(w, reader); err != nil {
		// Headers are already out; all that is left is a server-side note.
		return
	}
}
