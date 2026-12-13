package drivers

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/go-chi/chi"

	"maplelane/pkg/auth"
	"maplelane/pkg/domain"
	"maplelane/pkg/httpx"
)

// HistoryRequest is the four questions a driver volunteers.
//
// Pointers, not plain ints, so that a missing field is distinguishable from a
// deliberate zero. "0 years licensed, G1" is a real and important answer — a
// brand new learner — and must not be confused with "this field was absent".
type HistoryRequest struct {
	YearsLicensed     *int    `json:"years_licensed" example:"4"`
	LicenceClass      *string `json:"licence_class" example:"g2" enums:"g1,g2,g"`
	AtFaultCollisions *int    `json:"at_fault_collisions" example:"0"`
	InsuranceClaims   *int    `json:"insurance_claims" example:"1"`
} // @name HistoryRequest

// toDomain validates the payload. Field-presence errors are reported as
// validation failures so the apps can show them in the same place.
func (r HistoryRequest) toDomain() (domain.DrivingHistory, error) {
	missing := func(field string) (domain.DrivingHistory, error) {
		return domain.DrivingHistory{}, &fieldError{field: field}
	}
	switch {
	case r.YearsLicensed == nil:
		return missing("years_licensed")
	case r.LicenceClass == nil:
		return missing("licence_class")
	case r.AtFaultCollisions == nil:
		return missing("at_fault_collisions")
	case r.InsuranceClaims == nil:
		return missing("insurance_claims")
	}

	class, err := domain.ParseLicenceClass(*r.LicenceClass)
	if err != nil {
		return domain.DrivingHistory{}, err
	}

	return domain.NewDrivingHistory(
		*r.YearsLicensed, class, *r.AtFaultCollisions, *r.InsuranceClaims,
	)
}

type fieldError struct{ field string }

func (e *fieldError) Error() string { return e.field + " is required" }

// HistoryResponse echoes back the stored history.
type HistoryResponse struct {
	YearsLicensed     int    `json:"years_licensed" example:"4"`
	LicenceClass      string `json:"licence_class" example:"g2"`
	LicenceDisplay    string `json:"licence_display_name" example:"G2"`
	AtFaultCollisions int    `json:"at_fault_collisions" example:"0"`
	InsuranceClaims   int    `json:"insurance_claims" example:"1"`
} // @name HistoryResponse

// ContributionResponse is one line of the score breakdown.
type ContributionResponse struct {
	Label     string `json:"label" example:"4 years licensed"`
	Points    int    `json:"points" example:"24"`
	Maximum   int    `json:"maximum" example:"60"`
	IsPenalty bool   `json:"is_penalty" example:"false"`
	// Fraction is how full the bar should be, 0 to 1.
	Fraction float64 `json:"fraction" example:"0.4"`
} // @name ContributionResponse

// ScoreResponse is the computed score. This is the thing that used to be
// calculated on the device.
type ScoreResponse struct {
	Value         int                    `json:"value" example:"62"`
	Band          string                 `json:"band" example:"building"`
	BandDisplay   string                 `json:"band_display_name" example:"Building"`
	BandGuidance  string                 `json:"band_guidance" example:"Confident in routine driving, less so in heavy merges."`
	Contributions []ContributionResponse `json:"contributions"`
} // @name ScoreResponse

// DriverResponse is your own profile: the one place a score and a history sit
// together. Compare NearbyDriverResponse, which carries neither.
type DriverResponse struct {
	ID       string          `json:"id" example:"7c3f1a2e-5b6d-4e8f-9a0b-1c2d3e4f5a6b"`
	History  HistoryResponse `json:"history"`
	Score    ScoreResponse   `json:"score"`
	JoinedAt time.Time       `json:"joined_at"`
} // @name DriverResponse

func newDriverResponse(d domain.Driver) DriverResponse {
	score := d.Score()

	contributions := make([]ContributionResponse, 0, 4)
	for _, c := range d.Contributions() {
		contributions = append(contributions, ContributionResponse{
			Label:     c.Label,
			Points:    c.Points,
			Maximum:   c.Maximum,
			IsPenalty: c.IsPenalty(),
			Fraction:  c.Fraction(),
		})
	}

	return DriverResponse{
		ID: d.ID,
		History: HistoryResponse{
			YearsLicensed:     d.History.YearsLicensed,
			LicenceClass:      string(d.History.LicenceClass),
			LicenceDisplay:    d.History.LicenceClass.DisplayName(),
			AtFaultCollisions: d.History.AtFaultCollisions,
			InsuranceClaims:   d.History.InsuranceClaims,
		},
		Score: ScoreResponse{
			Value:         score.Value,
			Band:          string(score.Band),
			BandDisplay:   score.Band.DisplayName(),
			BandGuidance:  score.Band.Guidance(),
			Contributions: contributions,
		},
		JoinedAt: d.JoinedAt,
	}
}

// CreateDriver registers a driving history and returns the computed score.
//
// @Summary      Create a driver profile
// @Description  Validates a driving history and returns the driver with their computed road score, band and itemised breakdown. The score is calculated here, not on the device: the apps render what this returns and hold no scoring logic of their own.
// @Tags         Drivers
// @Accept       json
// @Produce      json
// @Param        history  body      HistoryRequest  true  "Driving history"
// @Success      201      {object}  DriverResponse
// @Failure      400      {object}  ErrorResponse  "Malformed JSON"
// @Failure      422      {object}  ErrorResponse  "The answers do not describe a real driver"
// @Failure      500      {object}  ErrorResponse
// @Router       /drivers [post]
func CreateDriver(w http.ResponseWriter, r *http.Request, store *Store) {
	var payload HistoryRequest
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		httpx.Error(w, http.StatusBadRequest, httpx.CodeBadRequest, "Invalid request payload")
		return
	}

	history, err := payload.toDomain()
	if err != nil {
		validationError(w, err)
		return
	}

	driver, err := store.Create(r.Context(), history)
	if err != nil {
		httpx.DomainError(w, err)
		return
	}

	httpx.JSON(w, http.StatusCreated, newDriverResponse(driver))
}

// GetDriver returns one driver with a freshly computed score.
//
// @Summary      Get a driver by ID
// @Description  Returns the driver's history together with their road score, band and breakdown, recomputed from the stored history on every read.
// @Tags         Drivers
// @Produce      json
// @Param        id   path      string  true  "Driver ID"  format(uuid)
// @Success      200  {object}  DriverResponse
// @Failure      404  {object}  ErrorResponse  "Driver not found"
// @Failure      500  {object}  ErrorResponse
// @Router       /drivers/{id} [get]
func GetDriver(w http.ResponseWriter, r *http.Request, store *Store) {
	// Runs in both auth modes. In `off` the middleware supplies the
	// claimed driver, so this passes; in `required` it came from a
	// verified token, so it bites. The handler never asks which.
	if !auth.MayActAs(r.Context(), chi.URLParam(r, "id")) {
		auth.Forbid(w)
		return
	}

	driver, err := store.Find(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		httpx.DomainError(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, newDriverResponse(driver))
}

// UpdateDriver replaces a driver's history.
//
// @Summary      Update a driver's history
// @Description  Replaces the volunteered history and returns the recomputed score. The driver keeps the same ID and join date — you are the same driver after a birthday.
// @Tags         Drivers
// @Accept       json
// @Produce      json
// @Param        id       path      string          true  "Driver ID"  format(uuid)
// @Param        history  body      HistoryRequest  true  "Driving history"
// @Success      200      {object}  DriverResponse
// @Failure      400      {object}  ErrorResponse  "Malformed JSON"
// @Failure      404      {object}  ErrorResponse  "Driver not found"
// @Failure      422      {object}  ErrorResponse  "The answers do not describe a real driver"
// @Failure      500      {object}  ErrorResponse
// @Router       /drivers/{id} [put]
func UpdateDriver(w http.ResponseWriter, r *http.Request, store *Store) {
	// Runs in both auth modes. In `off` the middleware supplies the
	// claimed driver, so this passes; in `required` it came from a
	// verified token, so it bites. The handler never asks which.
	if !auth.MayActAs(r.Context(), chi.URLParam(r, "id")) {
		auth.Forbid(w)
		return
	}

	var payload HistoryRequest
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		httpx.Error(w, http.StatusBadRequest, httpx.CodeBadRequest, "Invalid request payload")
		return
	}

	history, err := payload.toDomain()
	if err != nil {
		validationError(w, err)
		return
	}

	driver, err := store.Update(r.Context(), chi.URLParam(r, "id"), history)
	if err != nil {
		httpx.DomainError(w, err)
		return
	}

	httpx.JSON(w, http.StatusOK, newDriverResponse(driver))
}

// DeleteDriver clears a profile completely.
//
// @Summary      Delete a driver profile
// @Description  Removes the driver and any broadcast position. Nothing is retained — clearing a profile leaves nothing behind.
// @Tags         Drivers
// @Param        id  path  string  true  "Driver ID"  format(uuid)
// @Success      204  "Deleted"
// @Failure      404  {object}  ErrorResponse  "Driver not found"
// @Failure      500  {object}  ErrorResponse
// @Router       /drivers/{id} [delete]
func DeleteDriver(w http.ResponseWriter, r *http.Request, store *Store) {
	// Runs in both auth modes. In `off` the middleware supplies the
	// claimed driver, so this passes; in `required` it came from a
	// verified token, so it bites. The handler never asks which.
	if !auth.MayActAs(r.Context(), chi.URLParam(r, "id")) {
		auth.Forbid(w)
		return
	}

	if err := store.Delete(r.Context(), chi.URLParam(r, "id")); err != nil {
		httpx.DomainError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ScoringModelResponse describes the weighting itself.
type ScoringModelResponse struct {
	Min                 int                    `json:"min" example:"0"`
	Max                 int                    `json:"max" example:"100"`
	YearsCap            int                    `json:"years_cap" example:"10"`
	PointsPerYear       int                    `json:"points_per_year" example:"6"`
	CollisionFreeBonus  int                    `json:"collision_free_bonus" example:"30"`
	PenaltyPerCollision int                    `json:"penalty_per_collision" example:"18"`
	PenaltyPerClaim     int                    `json:"penalty_per_claim" example:"4"`
	Provisional         bool                   `json:"provisional" example:"true"`
	Note                string                 `json:"note"`
	Bands               []BandResponse         `json:"bands"`
	LicenceClasses      []LicenceClassResponse `json:"licence_classes"`
} // @name ScoringModelResponse

type BandResponse struct {
	Band        string `json:"band" example:"building"`
	DisplayName string `json:"display_name" example:"Building"`
	Guidance    string `json:"guidance"`
	Lower       int    `json:"lower" example:"40"`
	Upper       int    `json:"upper" example:"64"`
} // @name BandResponse

type LicenceClassResponse struct {
	LicenceClass    string `json:"licence_class" example:"g2"`
	DisplayName     string `json:"display_name" example:"G2"`
	LongDescription string `json:"long_description"`
	Contribution    int    `json:"contribution" example:"12"`
} // @name LicenceClassResponse

// GetScoringModel exposes the weighting so clients can explain a score
// without hardcoding numbers this service is free to change.
//
// @Summary      Get the scoring model
// @Description  Returns the weighting, band ranges and licence class contributions currently in use. Clients render their "how your score is built" copy from this rather than hardcoding figures that would drift the moment the model is recalibrated.
// @Tags         Drivers
// @Produce      json
// @Success      200  {object}  ScoringModelResponse
// @Router       /scoring-model [get]
func GetScoringModel(w http.ResponseWriter, r *http.Request) {
	model := domain.CurrentScoringModel()

	bands := make([]BandResponse, 0, len(model.Bands))
	for _, b := range model.Bands {
		bands = append(bands, BandResponse{
			Band:        string(b.Band),
			DisplayName: b.DisplayName,
			Guidance:    b.Guidance,
			Lower:       b.Lower,
			Upper:       b.Upper,
		})
	}

	classes := make([]LicenceClassResponse, 0, len(model.LicenceClasses))
	for _, c := range model.LicenceClasses {
		classes = append(classes, LicenceClassResponse{
			LicenceClass:    string(c.LicenceClass),
			DisplayName:     c.DisplayName,
			LongDescription: c.LongDescription,
			Contribution:    c.Contribution,
		})
	}

	httpx.JSON(w, http.StatusOK, ScoringModelResponse{
		Min:                 model.Min,
		Max:                 model.Max,
		YearsCap:            model.YearsCap,
		PointsPerYear:       model.PointsPerYear,
		CollisionFreeBonus:  model.CollisionFreeBonus,
		PenaltyPerCollision: model.PenaltyPerCollision,
		PenaltyPerClaim:     model.PenaltyPerClaim,
		Provisional:         model.Provisional,
		Note:                model.Note,
		Bands:               bands,
		LicenceClasses:      classes,
	})
}

// validationError reports a missing field or a domain rule violation as 422.
func validationError(w http.ResponseWriter, err error) {
	if fe, ok := err.(*fieldError); ok {
		httpx.Error(w, http.StatusUnprocessableEntity,
			httpx.CodeValidationFailed, fe.Error())
		return
	}
	httpx.DomainError(w, err)
}

// PreviewScore computes a score without storing anything.
//
// Profile shows the number moving as the driver answers the four questions.
// That used to be local arithmetic; with the model server-side it would
// otherwise mean no number until you save, which is a worse screen. So the
// service offers the calculation without the side effect: same weighting, same
// code path, nothing written.
//
// @Summary      Preview a score without saving
// @Description  Computes the road score, band and breakdown for a driving history without creating or modifying a driver. Lets a client show a live score as the form is filled in while keeping the scoring model entirely server-side.
// @Tags         Drivers
// @Accept       json
// @Produce      json
// @Param        history  body      HistoryRequest  true  "Driving history"
// @Success      200      {object}  ScoreResponse
// @Failure      400      {object}  ErrorResponse  "Malformed JSON"
// @Failure      422      {object}  ErrorResponse  "The answers do not describe a real driver"
// @Router       /score-preview [post]
func PreviewScore(w http.ResponseWriter, r *http.Request) {
	var payload HistoryRequest
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		httpx.Error(w, http.StatusBadRequest, httpx.CodeBadRequest, "Invalid request payload")
		return
	}

	history, err := payload.toDomain()
	if err != nil {
		validationError(w, err)
		return
	}

	// Build a driver that is never persisted, purely to reuse the one
	// projection that turns a history into a score response.
	response := newDriverResponse(domain.Driver{History: history})
	httpx.JSON(w, http.StatusOK, response.Score)
}
