package sessions

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/go-chi/chi"

	"maplelane/pkg/domain"
	"maplelane/pkg/httpx"
)

// StartSessionRequest begins a drive.
type StartSessionRequest struct {
	// DriverID is your own profile id. It is used to look up the history the
	// band is derived from and is never echoed back or shown to anyone.
	DriverID string `json:"driver_id" example:"7c3f1a2e-5b6d-4e8f-9a0b-1c2d3e4f5a6b" format:"uuid"`
	// Vehicle is optional. Omit it to appear as "the driver on your left".
	Vehicle *VehicleRequest `json:"vehicle,omitempty"`
} // @name StartSessionRequest

type VehicleRequest struct {
	Colour string `json:"colour" example:"silver" enums:"silver,white,black,grey,blue,red"`
	Body   string `json:"body" example:"sedan" enums:"sedan,hatchback,suv,pickup,van"`
} // @name VehicleRequest

// SessionResponse is the pseudonym this drive will be known by.
//
// Note what is absent: driver_id. The caller already knows their own id, and
// echoing it here would put the permanent identity next to the pseudonym in
// one payload — exactly the pairing the pseudonym exists to prevent anyone
// from ever assembling.
type SessionResponse struct {
	ID        string    `json:"id" example:"3f2a7b10-1c4d-4e9a-8b2f-6d5e4c3b2a19"`
	StartedAt time.Time `json:"started_at"`
	ExpiresAt time.Time `json:"expires_at"`
	// Describes is how other drivers will refer to you this drive.
	Describes string `json:"describes" example:"the silver sedan"`
	// PositionTTLSeconds is how long a broadcast stays current, so a client
	// knows how often to send one without hardcoding an interval.
	PositionTTLSeconds int `json:"position_ttl_seconds" example:"120"`
} // @name SessionResponse

func newSessionResponse(s domain.DriveSession) SessionResponse {
	describes := "a driver near you"
	if s.Vehicle != nil {
		describes = s.Vehicle.Describe()
	}
	return SessionResponse{
		ID:                 s.ID,
		StartedAt:          s.StartedAt,
		ExpiresAt:          s.ExpiresAt,
		Describes:          describes,
		PositionTTLSeconds: int(domain.PositionTTL.Seconds()),
	}
}

// StartSession mints a pseudonym for one drive.
//
// @Summary      Start a drive
// @Description  Mints the pseudonym other drivers will see for this drive, optionally with a "silver sedan" descriptor. The id is stable for the drive so a car can be addressed at a junction, and is retired when the drive ends so the same car cannot be recognised tomorrow. Your permanent driver id is never part of any response.
// @Tags         Drive Sessions
// @Accept       json
// @Produce      json
// @Param        session  body      StartSessionRequest  true  "Drive session"
// @Success      201      {object}  SessionResponse
// @Failure      400      {object}  ErrorResponse  "Malformed JSON"
// @Failure      422      {object}  ErrorResponse  "Unknown colour or body type"
// @Failure      500      {object}  ErrorResponse
// @Router       /drive-sessions [post]
func StartSession(w http.ResponseWriter, r *http.Request, store *Store) {
	var payload StartSessionRequest
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		httpx.Error(w, http.StatusBadRequest, httpx.CodeBadRequest, "Invalid request payload")
		return
	}
	if payload.DriverID == "" {
		httpx.Error(w, http.StatusUnprocessableEntity,
			httpx.CodeValidationFailed, "driver_id is required")
		return
	}

	var vehicle *domain.Vehicle
	if payload.Vehicle != nil {
		described, err := domain.NewVehicle(
			domain.VehicleColour(payload.Vehicle.Colour),
			domain.VehicleBody(payload.Vehicle.Body),
		)
		if err != nil {
			httpx.DomainError(w, err)
			return
		}
		vehicle = &described
	}

	session, err := store.Start(r.Context(), payload.DriverID, vehicle)
	if err != nil {
		httpx.DomainError(w, err)
		return
	}

	httpx.JSON(w, http.StatusCreated, newSessionResponse(session))
}

// BroadcastRequest is where you are now.
type BroadcastRequest struct {
	Latitude  float64 `json:"latitude" example:"43.1566"`
	Longitude float64 `json:"longitude" example:"-79.9242"`
	// Lane relative to your own. Defaults to centre.
	Lane string `json:"lane,omitempty" example:"centre" enums:"left,centre,right"`
	// RelativeDistanceMetres is your position in traffic relative to the
	// observer. Negative means behind.
	RelativeDistanceMetres float64 `json:"relative_distance_metres" example:"0"`
} // @name BroadcastRequest

// BroadcastPosition records where a driver currently is.
//
// @Summary      Broadcast your position
// @Description  Records where this drive session currently is. There is one row per session and it is overwritten, so the service holds a present position and never a trail — "only while moving" as a storage shape rather than a promise. A position goes stale after position_ttl_seconds and stops being served.
// @Tags         Drive Sessions
// @Accept       json
// @Produce      json
// @Param        id        path      string            true  "Drive session ID"  format(uuid)
// @Param        position  body      BroadcastRequest  true  "Current position"
// @Success      204       "Recorded"
// @Failure      400       {object}  ErrorResponse  "Malformed JSON or bad coordinate"
// @Failure      404       {object}  ErrorResponse  "No such drive session"
// @Failure      410       {object}  ErrorResponse  "The drive session has ended"
// @Failure      500       {object}  ErrorResponse
// @Router       /drive-sessions/{id}/position [put]
func BroadcastPosition(w http.ResponseWriter, r *http.Request, store *Store) {
	id := chi.URLParam(r, "id")

	var payload BroadcastRequest
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		httpx.Error(w, http.StatusBadRequest, httpx.CodeBadRequest, "Invalid request payload")
		return
	}

	if payload.Latitude < -90 || payload.Latitude > 90 {
		httpx.Error(w, http.StatusBadRequest, httpx.CodeBadRequest,
			"latitude must be between -90 and 90")
		return
	}
	if payload.Longitude < -180 || payload.Longitude > 180 {
		httpx.Error(w, http.StatusBadRequest, httpx.CodeBadRequest,
			"longitude must be between -180 and 180")
		return
	}

	lane := domain.LanePosition(payload.Lane)
	if payload.Lane == "" {
		lane = domain.LaneCentre
	}
	if !lane.Valid() {
		httpx.Error(w, http.StatusBadRequest, httpx.CodeBadRequest,
			"lane must be left, centre or right")
		return
	}

	// Confirms the session exists and has not expired before writing. Without
	// it a stale client would keep broadcasting into a session nobody can see.
	if _, err := store.Find(r.Context(), id); err != nil {
		httpx.DomainError(w, err)
		return
	}

	err := store.Broadcast(r.Context(), domain.Position{
		SessionID:              id,
		Coordinate:             domain.Coordinate{Latitude: payload.Latitude, Longitude: payload.Longitude},
		Lane:                   lane,
		RelativeDistanceMetres: payload.RelativeDistanceMetres,
	})
	if err != nil {
		httpx.DomainError(w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// EndSession retires a pseudonym.
//
// @Summary      End a drive
// @Description  Retires the pseudonym and deletes the broadcast position in the same statement. Ending a drive that has already ended is not an error, so a client retrying a failed call is not told it did something wrong.
// @Tags         Drive Sessions
// @Param        id  path  string  true  "Drive session ID"  format(uuid)
// @Success      204  "Ended"
// @Failure      500  {object}  ErrorResponse
// @Router       /drive-sessions/{id} [delete]
func EndSession(w http.ResponseWriter, r *http.Request, store *Store) {
	if err := store.End(r.Context(), chi.URLParam(r, "id")); err != nil {
		httpx.DomainError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// GetSession returns a session a client already holds.
//
// @Summary      Get a drive session
// @Description  Returns a session the caller already holds the id for, so a client can confirm it is still live after a restart rather than silently broadcasting into an expired one.
// @Tags         Drive Sessions
// @Produce      json
// @Param        id  path  string  true  "Drive session ID"  format(uuid)
// @Success      200  {object}  SessionResponse
// @Failure      404  {object}  ErrorResponse  "No such drive session"
// @Failure      410  {object}  ErrorResponse  "The drive session has ended"
// @Router       /drive-sessions/{id} [get]
func GetSession(w http.ResponseWriter, r *http.Request, store *Store) {
	session, err := store.Find(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		httpx.DomainError(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, newSessionResponse(session))
}
