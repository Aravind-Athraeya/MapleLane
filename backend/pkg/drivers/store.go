package drivers

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"maplelane/pkg/domain"
)

// Store is the drivers table.
//
// Brahmi generates its data access with SQLBoiler. This service writes the
// queries by hand: the schema is four tables, the queries are short, and
// generating several thousand lines of ORM code to avoid writing forty lines
// of SQL is a poor trade at this size. If the schema grows, revisit — the
// sqlboiler.toml is already here.
type Store struct {
	db *sql.DB
}

func NewStore(db *sql.DB) *Store { return &Store{db: db} }

const driverColumns = `
	id, years_licensed, licence_class, at_fault_collisions, insurance_claims, joined_at`

// row is the raw shape before validation.
type row struct {
	id                string
	yearsLicensed     int
	licenceClass      string
	atFaultCollisions int
	insuranceClaims   int
	joinedAt          time.Time
}

// toDomain rebuilds a validated Driver.
//
// Rows are revalidated on the way out rather than trusted. The CHECK
// constraints make a bad row unlikely, but "unlikely" is not the same as
// "impossible", and a driver that fails validation should surface as an error
// rather than a silently wrong score.
func (r row) toDomain() (domain.Driver, error) {
	class, err := domain.ParseLicenceClass(r.licenceClass)
	if err != nil {
		return domain.Driver{}, fmt.Errorf("%w: driver %s: %v",
			domain.ErrCorruptRow, r.id, err)
	}
	history, err := domain.NewDrivingHistory(
		r.yearsLicensed, class, r.atFaultCollisions, r.insuranceClaims,
	)
	if err != nil {
		return domain.Driver{}, fmt.Errorf("%w: driver %s: %v",
			domain.ErrCorruptRow, r.id, err)
	}
	return domain.Driver{ID: r.id, History: history, JoinedAt: r.joinedAt}, nil
}

func scanDriver(scanner interface{ Scan(...any) error }) (domain.Driver, error) {
	var r row
	err := scanner.Scan(
		&r.id, &r.yearsLicensed, &r.licenceClass,
		&r.atFaultCollisions, &r.insuranceClaims, &r.joinedAt,
	)
	if err != nil {
		return domain.Driver{}, err
	}
	return r.toDomain()
}

// Find returns one driver by id.
func (s *Store) Find(ctx context.Context, id string) (domain.Driver, error) {
	query := `SELECT ` + driverColumns + ` FROM drivers WHERE id = $1`

	driver, err := scanDriver(s.db.QueryRowContext(ctx, query, id))
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Driver{}, fmt.Errorf("%w: %s", domain.ErrDriverNotFound, id)
	}
	if err != nil {
		return domain.Driver{}, fmt.Errorf("find driver: %w", err)
	}
	return driver, nil
}

// Create inserts a new driver and returns it with its generated id.
func (s *Store) Create(ctx context.Context, history domain.DrivingHistory) (domain.Driver, error) {
	query := `
		INSERT INTO drivers (years_licensed, licence_class, at_fault_collisions, insurance_claims)
		VALUES ($1, $2, $3, $4)
		RETURNING ` + driverColumns

	driver, err := scanDriver(s.db.QueryRowContext(ctx, query,
		history.YearsLicensed, string(history.LicenceClass),
		history.AtFaultCollisions, history.InsuranceClaims,
	))
	if err != nil {
		return domain.Driver{}, fmt.Errorf("create driver: %w", err)
	}
	return driver, nil
}

// Update replaces a driver's history, keeping their identity and join date.
func (s *Store) Update(
	ctx context.Context, id string, history domain.DrivingHistory,
) (domain.Driver, error) {
	query := `
		UPDATE drivers
		   SET years_licensed = $2,
		       licence_class = $3,
		       at_fault_collisions = $4,
		       insurance_claims = $5,
		       updated_at = now()
		 WHERE id = $1
		RETURNING ` + driverColumns

	driver, err := scanDriver(s.db.QueryRowContext(ctx, query, id,
		history.YearsLicensed, string(history.LicenceClass),
		history.AtFaultCollisions, history.InsuranceClaims,
	))
	if errors.Is(err, sql.ErrNoRows) {
		return domain.Driver{}, fmt.Errorf("%w: %s", domain.ErrDriverNotFound, id)
	}
	if err != nil {
		return domain.Driver{}, fmt.Errorf("update driver: %w", err)
	}
	return driver, nil
}

// Delete removes a driver. Their broadcast position cascades with them, which
// is the "no identity, ever" rule meaning what it says: clearing a profile
// leaves nothing behind.
func (s *Store) Delete(ctx context.Context, id string) error {
	result, err := s.db.ExecContext(ctx, `DELETE FROM drivers WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("delete driver: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("delete driver: %w", err)
	}
	if affected == 0 {
		return fmt.Errorf("%w: %s", domain.ErrDriverNotFound, id)
	}
	return nil
}
