package nearby

import (
	"context"
	"database/sql"
	"fmt"

	"maplelane/pkg/domain"
)

// Store serves the other drivers around you.
//
// Every query in this file selects the columns needed to *derive* a band and
// nothing more. It deliberately does not have a method that returns a
// domain.Driver, because a method that could would be a method somebody could
// accidentally wire to a handler.
//
// Since v0.4.0 it also never selects `drivers.id`. The public identity is the
// drive session's id, and `driver_positions` no longer has a driver column, so
// the permanent identity cannot reach a response even by accident.
type Store struct {
	db *sql.DB
}

func NewStore(db *sql.DB) *Store { return &Store{db: db} }

// Drivers returns the live broadcasts within radiusMetres of a point.
//
// The band is computed here from each driver's stored history rather than read
// from a column, so a position can never claim an experience level its owner
// has not earned.
//
// excludeSessionID drops the caller's own broadcast, so you are never shown to
// yourself as a nearby driver.
func (s *Store) Drivers(
	ctx context.Context,
	coordinate domain.Coordinate,
	radiusMetres float64,
	excludeSessionID string,
) ([]domain.NearbyDriver, error) {
	// Only unexpired positions on unexpired sessions. "Only while moving"
	// means a stale position is not a position at all.
	//
	// Note what is not in the SELECT list: d.id. The join exists to reach the
	// history the band is derived from, and nothing else.
	const query = `
		SELECT sess.id,
		       sess.vehicle_colour,
		       sess.vehicle_body,
		       p.latitude,
		       p.longitude,
		       p.lane,
		       p.relative_distance_metres,
		       d.years_licensed,
		       d.licence_class,
		       d.at_fault_collisions,
		       d.insurance_claims
		  FROM driver_positions p
		  JOIN drive_sessions sess ON sess.id = p.session_id
		  JOIN drivers d          ON d.id = sess.driver_id
		 WHERE p.expires_at > now()
		   AND sess.expires_at > now()
		   AND ($1 = '' OR sess.id <> $1::uuid)`

	rows, err := s.db.QueryContext(ctx, query, excludeSessionID)
	if err != nil {
		return nil, fmt.Errorf("query nearby drivers: %w", err)
	}
	defer rows.Close()

	out := make([]domain.NearbyDriver, 0, 8)
	for rows.Next() {
		var (
			sessionID         string
			colour            sql.NullString
			body              sql.NullString
			latitude          float64
			longitude         float64
			lane              string
			relativeDistance  float64
			yearsLicensed     int
			licenceClass      string
			atFaultCollisions int
			insuranceClaims   int
		)
		if err := rows.Scan(
			&sessionID, &colour, &body,
			&latitude, &longitude, &lane, &relativeDistance,
			&yearsLicensed, &licenceClass, &atFaultCollisions, &insuranceClaims,
		); err != nil {
			return nil, fmt.Errorf("scan nearby driver: %w", err)
		}

		class, err := domain.ParseLicenceClass(licenceClass)
		if err != nil {
			return nil, fmt.Errorf("%w: session %s: %v",
				domain.ErrCorruptRow, sessionID, err)
		}
		history, err := domain.NewDrivingHistory(
			yearsLicensed, class, atFaultCollisions, insuranceClaims,
		)
		if err != nil {
			return nil, fmt.Errorf("%w: session %s: %v",
				domain.ErrCorruptRow, sessionID, err)
		}

		position := domain.Coordinate{Latitude: latitude, Longitude: longitude}
		if coordinate.DistanceTo(position) > radiusMetres {
			continue
		}

		lanePosition := domain.LanePosition(lane)
		if !lanePosition.Valid() {
			return nil, fmt.Errorf("%w: session %s: unknown lane %q",
				domain.ErrCorruptRow, sessionID, lane)
		}

		var vehicle *domain.Vehicle
		if colour.Valid && body.Valid {
			described, err := domain.NewVehicle(
				domain.VehicleColour(colour.String), domain.VehicleBody(body.String),
			)
			if err != nil {
				return nil, fmt.Errorf("%w: session %s: %v",
					domain.ErrCorruptRow, sessionID, err)
			}
			vehicle = &described
		}

		// The narrowing. A Driver and a session go in; a NearbyDriver — band,
		// licence class, pseudonym, no score and no permanent id — comes out.
		// This is the only line in the service that produces the public view
		// of somebody else.
		//
		// The driver value is built with an empty ID on purpose: nothing below
		// this point has any use for it, and leaving it blank means a future
		// edit cannot accidentally pass it along.
		driver := domain.Driver{History: history}
		session := domain.DriveSession{ID: sessionID, Vehicle: vehicle}
		out = append(out, driver.AsNearby(session, position, lanePosition, relativeDistance))
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate nearby drivers: %w", err)
	}

	domain.SortNearbyByProximity(out)
	return out, nil
}
