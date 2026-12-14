package hotspots

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/lib/pq"

	"maplelane/pkg/domain"
)

type Store struct {
	db *sql.DB
}

func NewStore(db *sql.DB) *Store { return &Store{db: db} }

const hotspotColumns = `
	id, name, municipality, latitude, longitude,
	years_of_data, total_collisions, rear_end_collisions, collisions_by_hour,
	is_placeholder`

// Hotspot pairs the domain value with the provenance flags, which are a
// property of this dataset rather than of the business rule.
type Hotspot struct {
	domain.CollisionHotspot
	IsPlaceholder bool
}

func scanHotspot(scanner interface{ Scan(...any) error }) (Hotspot, error) {
	var (
		h     Hotspot
		hours pq.Int64Array
	)
	err := scanner.Scan(
		&h.ID, &h.Name, &h.Municipality,
		&h.Coordinate.Latitude, &h.Coordinate.Longitude,
		&h.YearsOfData, &h.TotalCollisions, &h.RearEndCollisions, &hours,
		&h.IsPlaceholder,
	)
	if err != nil {
		return Hotspot{}, err
	}

	h.CollisionsByHour = make([]int, 0, len(hours))
	for _, value := range hours {
		h.CollisionsByHour = append(h.CollisionsByHour, int(value))
	}
	return h, nil
}

func (s *Store) scanAll(rows *sql.Rows) ([]Hotspot, error) {
	defer rows.Close()

	out := make([]Hotspot, 0, 8)
	for rows.Next() {
		h, err := scanHotspot(rows)
		if err != nil {
			return nil, fmt.Errorf("scan hotspot: %w", err)
		}
		out = append(out, h)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate hotspots: %w", err)
	}
	return out, nil
}

// All returns every hotspot, most dangerous first.
func (s *Store) All(ctx context.Context) ([]Hotspot, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+hotspotColumns+` FROM collision_hotspots`)
	if err != nil {
		return nil, fmt.Errorf("query hotspots: %w", err)
	}

	hotspots, err := s.scanAll(rows)
	if err != nil {
		return nil, err
	}

	sortByDanger(hotspots)
	return hotspots, nil
}

// Near returns the hotspots within radiusMetres of a point, most dangerous
// first.
//
// Filtering happens in Go rather than in SQL because the distance function is
// a domain rule, and PostGIS is not worth a dependency for six rows in
// Hamilton. Revisit when the table holds all of Ontario: the latitude and
// longitude index is already in place for a bounding-box prefilter.
func (s *Store) Near(
	ctx context.Context, coordinate domain.Coordinate, radiusMetres float64,
) ([]Hotspot, error) {
	all, err := s.All(ctx)
	if err != nil {
		return nil, err
	}

	near := make([]Hotspot, 0, len(all))
	for _, h := range all {
		if coordinate.DistanceTo(h.Coordinate) <= radiusMetres {
			near = append(near, h)
		}
	}
	return near, nil
}

// sortByDanger applies the domain's ordering to the wrapper type.
func sortByDanger(hotspots []Hotspot) {
	inner := make([]domain.CollisionHotspot, 0, len(hotspots))
	for _, h := range hotspots {
		inner = append(inner, h.CollisionHotspot)
	}
	domain.SortHotspotsByDanger(inner)

	placeholderByID := make(map[string]bool, len(hotspots))
	for _, h := range hotspots {
		placeholderByID[h.ID] = h.IsPlaceholder
	}

	for i, h := range inner {
		hotspots[i] = Hotspot{CollisionHotspot: h, IsPlaceholder: placeholderByID[h.ID]}
	}
}

// NearDomain returns the plain domain values, dropping the provenance flags.
//
// For callers that only need the collision history itself — route scoring,
// for instance — so they need not import this package's wrapper type just to
// unwrap it immediately.
func (s *Store) NearDomain(
	ctx context.Context, coordinate domain.Coordinate, radiusMetres float64,
) ([]domain.CollisionHotspot, error) {
	near, err := s.Near(ctx, coordinate, radiusMetres)
	if err != nil {
		return nil, err
	}

	out := make([]domain.CollisionHotspot, 0, len(near))
	for _, hotspot := range near {
		out = append(out, hotspot.CollisionHotspot)
	}
	return out, nil
}
