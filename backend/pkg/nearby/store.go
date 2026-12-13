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
// excludeID drops the caller's own broadcast, so you are never shown to
// yourself as a nearby driver.
func (s *Store) Drivers(
	ctx context.Context,
	coordinate domain.Coordinate,
	radiusMetres float64,
	excludeID string,
) ([]domain.NearbyDriver, error) {
	// Only unexpired broadcasts. "Only while moving" means a stale position is
	// not a position at all.
	const query = `
		SELECT p.driver_id,
		       p.latitude,
		       p.longitude,
		       p.lane,
		       p.relative_distance_metres,
		       d.years_licensed,
		       d.licence_class,
		       d.at_fault_collisions,
		       d.insurance_claims
		  FROM driver_positions p
		  JOIN drivers d ON d.id = p.driver_id
		 WHERE p.expires_at > now()
		   AND ($1 = '' OR p.driver_id <> $1::uuid)`

	rows, err := s.db.QueryContext(ctx, query, excludeID)
	if err != nil {
		return nil, fmt.Errorf("query nearby drivers: %w", err)
	}
	defer rows.Close()

	out := make([]domain.NearbyDriver, 0, 8)
	for rows.Next() {
		var (
			id                string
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
			&id, &latitude, &longitude, &lane, &relativeDistance,
			&yearsLicensed, &licenceClass, &atFaultCollisions, &insuranceClaims,
		); err != nil {
			return nil, fmt.Errorf("scan nearby driver: %w", err)
		}

		class, err := domain.ParseLicenceClass(licenceClass)
		if err != nil {
			return nil, fmt.Errorf("%w: nearby driver %s: %v",
				domain.ErrCorruptRow, id, err)
		}
		history, err := domain.NewDrivingHistory(
			yearsLicensed, class, atFaultCollisions, insuranceClaims,
		)
		if err != nil {
			return nil, fmt.Errorf("%w: nearby driver %s: %v",
				domain.ErrCorruptRow, id, err)
		}

		position := domain.Coordinate{Latitude: latitude, Longitude: longitude}
		if coordinate.DistanceTo(position) > radiusMetres {
			continue
		}

		lanePosition := domain.LanePosition(lane)
		if !lanePosition.Valid() {
			return nil, fmt.Errorf("%w: nearby driver %s: unknown lane %q",
				domain.ErrCorruptRow, id, lane)
		}

		// The narrowing. A Driver goes in; a NearbyDriver — band and licence
		// class, no score — comes out. This is the only line in the service
		// that produces the public view of somebody else.
		driver := domain.Driver{ID: id, History: history}
		out = append(out, driver.AsNearby(position, lanePosition, relativeDistance))
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate nearby drivers: %w", err)
	}

	domain.SortNearbyByProximity(out)
	return out, nil
}
