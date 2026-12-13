// Package httpx holds the small shared helpers every handler needs, so that
// each one is about its own resource and not about JSON plumbing.
package httpx

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"

	"maplelane/pkg/domain"
)

// ErrorResponse is the single error shape this service returns.
//
// Brahmi returns bare strings via http.Error. A typed envelope is used here
// because the clients need to tell a validation failure apart from a server
// fault without parsing prose: Profile shows the message to the driver when
// Code is "validation_failed", and shows its own copy otherwise.
type ErrorResponse struct {
	// Code is a stable, machine-readable reason.
	Code string `json:"code" example:"validation_failed"`
	// Message is a human sentence. Safe to show a driver.
	Message string `json:"message" example:"a G1 licence expires after 5 years"`
} // @name ErrorResponse

const (
	CodeValidationFailed = "validation_failed"
	CodeNotFound         = "not_found"
	CodeBadRequest       = "bad_request"
	CodeInternal         = "internal_error"
	CodeSessionExpired   = "session_expired"
)

// JSON writes a value as JSON with the given status.
func JSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if value == nil {
		return
	}
	if err := json.NewEncoder(w).Encode(value); err != nil {
		// The status line is already out; all that is left is a server-side note.
		log.Printf("httpx: encoding response failed: %v", err)
	}
}

// Error writes a typed error envelope.
func Error(w http.ResponseWriter, status int, code, message string) {
	JSON(w, status, ErrorResponse{Code: code, Message: message})
}

// DomainError maps a domain error onto a status code and envelope.
//
// Keeping this mapping in one place is what lets the domain stay free of
// net/http: it describes what is wrong, and this function decides the status.
func DomainError(w http.ResponseWriter, err error) {
	switch {
	// Checked before the validation cases below: a corrupt row wraps a
	// validation error, but it is our bug, not the caller's, and its detail
	// must not reach the client.
	case errors.Is(err, domain.ErrCorruptRow):
		log.Printf("httpx: corrupt row: %v", err)
		Error(w, http.StatusInternalServerError, CodeInternal,
			"Something went wrong on our end.")

	case errors.Is(err, domain.ErrDriverNotFound),
		errors.Is(err, domain.ErrHotspotNotFound),
		errors.Is(err, domain.ErrSessionNotFound):
		Error(w, http.StatusNotFound, CodeNotFound, err.Error())

	// 410, not 404: the id was real, the drive is over. A client that gets
	// this should start a new session rather than conclude it sent nonsense.
	case errors.Is(err, domain.ErrSessionExpired):
		Error(w, http.StatusGone, CodeSessionExpired, err.Error())

	case errors.Is(err, domain.ErrYearsOutOfRange),
		errors.Is(err, domain.ErrNegativeCount),
		errors.Is(err, domain.ErrHistoryContradictsLicence),
		errors.Is(err, domain.ErrInvalidLicenceClass),
		errors.Is(err, domain.ErrInvalidVehicle):
		// 422, not 400: the JSON parsed fine, it just does not describe a
		// real driver.
		Error(w, http.StatusUnprocessableEntity, CodeValidationFailed, err.Error())

	default:
		log.Printf("httpx: unhandled error: %v", err)
		Error(w, http.StatusInternalServerError, CodeInternal,
			"Something went wrong on our end.")
	}
}

// Coordinates reads lat/lon query parameters, defaulting to Mount Hope so that
// a bare request still answers something useful during development.
//
// Returns ok=false and writes the error itself when a parameter is present but
// unparseable — a silent fallback to Mount Hope would be worse than an error,
// because the caller would get confidently wrong data.
func Coordinates(w http.ResponseWriter, r *http.Request) (domain.Coordinate, bool) {
	coordinate := domain.MountHope
	query := r.URL.Query()

	if raw := query.Get("lat"); raw != "" {
		value, err := strconv.ParseFloat(raw, 64)
		if err != nil || value < -90 || value > 90 {
			Error(w, http.StatusBadRequest, CodeBadRequest,
				"lat must be a number between -90 and 90")
			return coordinate, false
		}
		coordinate.Latitude = value
	}

	if raw := query.Get("lon"); raw != "" {
		value, err := strconv.ParseFloat(raw, 64)
		if err != nil || value < -180 || value > 180 {
			Error(w, http.StatusBadRequest, CodeBadRequest,
				"lon must be a number between -180 and 180")
			return coordinate, false
		}
		coordinate.Longitude = value
	}

	return coordinate, true
}

// RadiusMetres reads radius_m, falling back to fallback when absent.
func RadiusMetres(w http.ResponseWriter, r *http.Request, fallback float64) (float64, bool) {
	raw := r.URL.Query().Get("radius_m")
	if raw == "" {
		return fallback, true
	}
	value, err := strconv.ParseFloat(raw, 64)
	if err != nil || value <= 0 || value > 50_000 {
		Error(w, http.StatusBadRequest, CodeBadRequest,
			"radius_m must be a number between 0 and 50000")
		return 0, false
	}
	return value, true
}
