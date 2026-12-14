package signals

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/go-chi/chi"

	"maplelane/pkg/domain"
	"maplelane/pkg/httpx"
)

// MaxSignalsPerMinute caps how often one drive may signal.
//
// Twelve is more than any real junction needs and well short of being able
// to flood somebody's screen. The limit exists because the receiving screen
// is in a moving car: the failure mode of a spammed signal is not annoyance,
// it is a driver looking down.
const MaxSignalsPerMinute = 12

// NearbySource is the slice of the nearby store this package needs.
type NearbySource interface {
	Drivers(ctx context.Context, coordinate domain.Coordinate, radiusMetres float64,
		excludeSessionID string) ([]domain.NearbyDriver, error)
}

// SessionLookup resolves a drive and its position.
type SessionLookup interface {
	Find(ctx context.Context, id string) (domain.DriveSession, error)
	Position(ctx context.Context, sessionID string) (domain.Position, error)
}

// SendSignalRequest is one tap.
type SendSignalRequest struct {
	// Kind is one of the fixed phrases. There is no free-text field, by design.
	Kind string `json:"kind" example:"after_you" enums:"after_you,go_ahead,thanks,sorry,waiting,hazard_ahead"`
	// ToSessionID addresses one driver. Omit to tell everyone in range.
	ToSessionID string `json:"to_session_id,omitempty" format:"uuid"`
} // @name SendSignalRequest

// SignalResponse is a signal as a driver receives it.
type SignalResponse struct {
	ID string `json:"id"`
	// FromSessionID is the sender's per-drive pseudonym, for addressing a
	// reply. It means nothing tomorrow.
	FromSessionID string `json:"from_session_id"`
	Kind          string `json:"kind" example:"after_you"`
	// Text is the phrase itself, worded by the service so all three clients
	// say the same thing and so copy can be fixed without a release.
	Text string `json:"text" example:"After you"`
	// Describes is the whole sentence: "the silver sedan says: After you".
	Describes string `json:"describes" example:"the silver sedan says: After you"`
	// IsBroadcast is false when this was aimed at you specifically.
	IsBroadcast bool      `json:"is_broadcast" example:"false"`
	SentAt      time.Time `json:"sent_at"`
	ExpiresAt   time.Time `json:"expires_at"`
} // @name SignalResponse

// InboxResponse is what is being said to you right now.
type InboxResponse struct {
	Signals []SignalResponse `json:"signals"`
	// RangeMetres is how far a signal carries, so a client need not hardcode it.
	RangeMetres float64 `json:"range_metres" example:"150"`
	// TTLSeconds is how long one stays live.
	TTLSeconds int `json:"ttl_seconds" example:"30"`
} // @name InboxResponse

// SendSignal says one of the fixed phrases to the drivers around you.
//
// @Summary      Send a signal
// @Description  Says one of six fixed phrases to the drivers within 150 m, or to one of them. There is no free-text field: a client picks a kind and the service supplies the words, which is the moderation model rather than a simplification — there is nowhere for abuse to arrive. Signals expire after 30 seconds, because one that lands late is worse than none.
// @Tags         Signals
// @Accept       json
// @Produce      json
// @Param        id    path      string             true  "Your drive session ID"  format(uuid)
// @Param        body  body      SendSignalRequest  true  "What to say"
// @Success      201   {object}  SignalResponse
// @Failure      400   {object}  ErrorResponse  "Malformed JSON"
// @Failure      404   {object}  ErrorResponse  "No such drive session"
// @Failure      410   {object}  ErrorResponse  "The drive session has ended"
// @Failure      422   {object}  ErrorResponse  "Unknown signal kind, or signalling yourself"
// @Failure      429   {object}  ErrorResponse  "Too many signals"
// @Router       /drive-sessions/{id}/signals [post]
func SendSignal(
	w http.ResponseWriter, r *http.Request,
	store *Store, sessions SessionLookup, nearby NearbySource,
) {
	fromID := chi.URLParam(r, "id")

	var payload SendSignalRequest
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		httpx.Error(w, http.StatusBadRequest, httpx.CodeBadRequest, "Invalid request payload")
		return
	}

	kind := domain.SignalKind(payload.Kind)
	if !kind.Valid() {
		httpx.Error(w, http.StatusUnprocessableEntity, httpx.CodeValidationFailed,
			"That is not one of the signals this app can send.")
		return
	}
	if payload.ToSessionID == fromID {
		httpx.Error(w, http.StatusUnprocessableEntity, httpx.CodeValidationFailed,
			"You cannot signal yourself.")
		return
	}

	if _, err := sessions.Find(r.Context(), fromID); err != nil {
		httpx.DomainError(w, err)
		return
	}

	recent, err := store.RecentlySent(r.Context(), fromID)
	if err != nil {
		httpx.DomainError(w, err)
		return
	}
	if recent >= MaxSignalsPerMinute {
		httpx.Error(w, http.StatusTooManyRequests, "rate_limited",
			"Slow down — that is more signalling than any junction needs.")
		return
	}

	// An addressed signal must go to somebody actually in range. Without
	// this a client could message any session id it had ever seen, turning a
	// junction feature into a messaging channel between strangers who are
	// nowhere near each other.
	if payload.ToSessionID != "" {
		inRange, err := isInRange(r.Context(), sessions, nearby, fromID, payload.ToSessionID)
		if err != nil {
			httpx.DomainError(w, err)
			return
		}
		if !inRange {
			httpx.Error(w, http.StatusUnprocessableEntity, httpx.CodeValidationFailed,
				"That driver is not near you any more.")
			return
		}
	}

	signal, err := store.Send(r.Context(), fromID, payload.ToSessionID, kind)
	if err != nil {
		httpx.DomainError(w, err)
		return
	}

	httpx.JSON(w, http.StatusCreated, SignalResponse{
		ID:            signal.ID,
		FromSessionID: signal.FromID,
		Kind:          string(signal.Kind),
		Text:          signal.Kind.Text(),
		Describes:     "You said: " + signal.Kind.Text(),
		IsBroadcast:   signal.IsBroadcast(),
		SentAt:        signal.SentAt,
		ExpiresAt:     signal.ExpiresAt,
	})
}

// isInRange reports whether a target session is currently within signal range.
func isInRange(
	ctx context.Context, sessions SessionLookup, nearby NearbySource,
	fromID, toID string,
) (bool, error) {
	position, err := sessions.Position(ctx, fromID)
	if err != nil {
		// No position broadcast yet: nothing is in range, which is the safe
		// answer rather than an error the driver cannot act on.
		return false, nil
	}

	drivers, err := nearby.Drivers(ctx, position.Coordinate, domain.SignalRangeMetres, fromID)
	if err != nil {
		return false, err
	}
	for _, driver := range drivers {
		if driver.SessionID == toID {
			return true, nil
		}
	}
	return false, nil
}

// Inbox returns what is being said to you.
//
// @Summary      Read your signals
// @Description  Returns the live signals aimed at this drive — broadcasts from drivers within range and anything addressed to you — newest first, each already phrased as a sentence ("the silver sedan says: After you"). Expired signals are never returned, because one about a junction you have already left is worse than silence.
// @Tags         Signals
// @Produce      json
// @Param        id  path  string  true  "Your drive session ID"  format(uuid)
// @Success      200  {object}  InboxResponse
// @Failure      404  {object}  ErrorResponse  "No such drive session"
// @Failure      410  {object}  ErrorResponse  "The drive session has ended"
// @Router       /drive-sessions/{id}/signals [get]
func Inbox(
	w http.ResponseWriter, r *http.Request,
	store *Store, sessions SessionLookup, nearby NearbySource,
) {
	sessionID := chi.URLParam(r, "id")

	if _, err := sessions.Find(r.Context(), sessionID); err != nil {
		httpx.DomainError(w, err)
		return
	}

	signals, err := store.Inbox(r.Context(), sessionID)
	if err != nil {
		httpx.DomainError(w, err)
		return
	}

	// Who is around, so each signal can be phrased by the car that sent it
	// rather than by a handle that means nothing to a driver.
	senders := map[string]domain.NearbyDriver{}
	if position, err := sessions.Position(r.Context(), sessionID); err == nil {
		drivers, err := nearby.Drivers(
			r.Context(), position.Coordinate, domain.SignalRangeMetres, sessionID)
		if err != nil {
			httpx.DomainError(w, err)
			return
		}
		for _, driver := range drivers {
			senders[driver.SessionID] = driver
		}
	}

	out := make([]SignalResponse, 0, len(signals))
	for _, signal := range signals {
		sender, known := senders[signal.FromID]

		// A broadcast from somebody who has since driven out of range is
		// dropped rather than shown anonymously: "a driver says after you"
		// is noise when you cannot tell which driver.
		if !known {
			if signal.IsBroadcast() {
				continue
			}
			sender = domain.NearbyDriver{SessionID: signal.FromID}
		}

		out = append(out, SignalResponse{
			ID:            signal.ID,
			FromSessionID: signal.FromID,
			Kind:          string(signal.Kind),
			Text:          signal.Kind.Text(),
			Describes:     domain.DescribeSignal(signal, sender),
			IsBroadcast:   signal.IsBroadcast(),
			SentAt:        signal.SentAt,
			ExpiresAt:     signal.ExpiresAt,
		})
	}

	httpx.JSON(w, http.StatusOK, InboxResponse{
		Signals:     out,
		RangeMetres: domain.SignalRangeMetres,
		TTLSeconds:  int(domain.SignalTTL.Seconds()),
	})
}
