// Package sessions owns a drive: the pseudonym other drivers see, the
// optional vehicle descriptor, and the live position broadcast while moving.
//
// It is the only package that writes `driver_positions`, and the only one that
// mints a public identity. Keeping both in one place is what makes "the
// permanent driver id never reaches a response" checkable by reading one file.
package sessions

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"maplelane/pkg/domain"
)

type Store struct {
	db *sql.DB
}

func NewStore(db *sql.DB) *Store { return &Store{db: db} }

// Start mints a new pseudonym for a drive.
//
// A driver may hold several sessions at once in principle — two phones, a
// crashed app that left one running — and that is harmless: each is just
// another anonymous handle, and they expire on their own.
func (s *Store) Start(
	ctx context.Context, driverID string, vehicle *domain.Vehicle,
) (domain.DriveSession, error) {
	var (
		colour sql.NullString
		body   sql.NullString
	)
	if vehicle != nil {
		colour = sql.NullString{String: string(vehicle.Colour), Valid: true}
		body = sql.NullString{String: string(vehicle.Body), Valid: true}
	}

	const query = `
		INSERT INTO drive_sessions (driver_id, expires_at, vehicle_colour, vehicle_body)
		VALUES ($1, now() + $2::interval, $3, $4)
		RETURNING id, driver_id, started_at, expires_at`

	var session domain.DriveSession
	err := s.db.QueryRowContext(ctx, query,
		driverID,
		fmt.Sprintf("%d seconds", int(domain.DefaultSessionLength.Seconds())),
		colour, body,
	).Scan(&session.ID, &session.DriverID, &session.StartedAt, &session.ExpiresAt)
	if err != nil {
		return domain.DriveSession{}, fmt.Errorf("start drive session: %w", err)
	}

	session.Vehicle = vehicle
	return session, nil
}

// Find returns a session, refusing one that has expired.
func (s *Store) Find(ctx context.Context, id string) (domain.DriveSession, error) {
	const query = `
		SELECT id, driver_id, started_at, expires_at, vehicle_colour, vehicle_body
		  FROM drive_sessions
		 WHERE id = $1`

	var (
		session domain.DriveSession
		colour  sql.NullString
		body    sql.NullString
	)
	err := s.db.QueryRowContext(ctx, query, id).Scan(
		&session.ID, &session.DriverID, &session.StartedAt, &session.ExpiresAt,
		&colour, &body,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return domain.DriveSession{}, fmt.Errorf("%w: %s", domain.ErrSessionNotFound, id)
	}
	if err != nil {
		return domain.DriveSession{}, fmt.Errorf("find drive session: %w", err)
	}

	if colour.Valid && body.Valid {
		vehicle, err := domain.NewVehicle(
			domain.VehicleColour(colour.String), domain.VehicleBody(body.String),
		)
		if err != nil {
			return domain.DriveSession{}, fmt.Errorf("%w: session %s: %v",
				domain.ErrCorruptRow, id, err)
		}
		session.Vehicle = &vehicle
	}

	if session.IsExpired(time.Now()) {
		return domain.DriveSession{}, fmt.Errorf("%w: %s", domain.ErrSessionExpired, id)
	}
	return session, nil
}

// Broadcast records where a driver currently is.
//
// Upserted rather than appended: there is one row per session and it is
// overwritten, so the table holds a present position and never a trail. That
// is "only while moving" as a storage shape rather than as a promise — there
// is no history for anyone to subpoena, sell or lose, because none is kept.
func (s *Store) Broadcast(ctx context.Context, position domain.Position) error {
	const query = `
		INSERT INTO driver_positions
		    (session_id, latitude, longitude, lane, relative_distance_metres, broadcast_at, expires_at)
		VALUES ($1, $2, $3, $4, $5, now(), now() + $6::interval)
		ON CONFLICT (session_id) DO UPDATE
		   SET latitude = EXCLUDED.latitude,
		       longitude = EXCLUDED.longitude,
		       lane = EXCLUDED.lane,
		       relative_distance_metres = EXCLUDED.relative_distance_metres,
		       broadcast_at = EXCLUDED.broadcast_at,
		       expires_at = EXCLUDED.expires_at`

	_, err := s.db.ExecContext(ctx, query,
		position.SessionID,
		position.Coordinate.Latitude,
		position.Coordinate.Longitude,
		string(position.Lane),
		position.RelativeDistanceMetres,
		fmt.Sprintf("%d seconds", int(domain.PositionTTL.Seconds())),
	)
	if err != nil {
		return fmt.Errorf("broadcast position: %w", err)
	}
	return nil
}

// End retires a pseudonym.
//
// The position cascades with it, so stopping a drive stops the broadcast in
// the same statement. Ending twice is not an error: an app that retries a
// failed end should not be told it has done something wrong.
func (s *Store) End(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM drive_sessions WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("end drive session: %w", err)
	}
	return nil
}

// Sweep deletes sessions and positions that have expired.
//
// Expiry is already enforced on read, so this is housekeeping rather than a
// guarantee — it stops the table growing, and it means an expired position
// does not linger on disk once it can no longer be served.
func (s *Store) Sweep(ctx context.Context) (int64, error) {
	result, err := s.db.ExecContext(ctx,
		`DELETE FROM drive_sessions WHERE expires_at <= now()`)
	if err != nil {
		return 0, fmt.Errorf("sweep drive sessions: %w", err)
	}
	return result.RowsAffected()
}
