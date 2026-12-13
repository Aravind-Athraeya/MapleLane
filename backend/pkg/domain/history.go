package domain

import "fmt"

// MaxYearsLicensed is the upper bound on a plausible driving career.
const MaxYearsLicensed = 80

// G1MaxYears is how long a G1 licence can be held before it expires.
const G1MaxYears = 5

// DrivingHistory is everything a driver volunteers about their experience.
//
// Note what is absent: no name, no licence number, no plate, no vehicle. The
// service cannot leak identifying information because it never collects any.
// That is a design rule expressed as a type, in all three languages.
//
// Construct one only through NewDrivingHistory, so that no layer above this
// can hold an incoherent history.
type DrivingHistory struct {
	YearsLicensed     int
	LicenceClass      LicenceClass
	AtFaultCollisions int
	InsuranceClaims   int
}

// NewDrivingHistory validates the four volunteered answers.
//
// This validation used to run on each client. It runs here now because the
// clients cannot be trusted to agree with each other, and because recalibrating
// a rule should not require an App Store release.
func NewDrivingHistory(
	yearsLicensed int,
	licenceClass LicenceClass,
	atFaultCollisions int,
	insuranceClaims int,
) (DrivingHistory, error) {
	if yearsLicensed < 0 || yearsLicensed > MaxYearsLicensed {
		return DrivingHistory{}, fmt.Errorf(
			"%w: expected 0 to %d, got %d",
			ErrYearsOutOfRange, MaxYearsLicensed, yearsLicensed,
		)
	}
	if !licenceClass.Valid() {
		return DrivingHistory{}, fmt.Errorf(
			"%w: %q is not one of g1, g2, g",
			ErrInvalidLicenceClass, licenceClass,
		)
	}
	if atFaultCollisions < 0 {
		return DrivingHistory{}, fmt.Errorf(
			"%w: at-fault collisions was %d", ErrNegativeCount, atFaultCollisions,
		)
	}
	if insuranceClaims < 0 {
		return DrivingHistory{}, fmt.Errorf(
			"%w: insurance claims was %d", ErrNegativeCount, insuranceClaims,
		)
	}

	// A G1 holder cannot have been licensed for a decade; the licence expires
	// after five years. Catching it here keeps every screen on every platform
	// honest, and keeps the rule in one place.
	if licenceClass == LicenceG1 && yearsLicensed > G1MaxYears {
		return DrivingHistory{}, fmt.Errorf(
			"%w: a G1 licence expires after %d years, so %d years on a G1 describes nobody",
			ErrHistoryContradictsLicence, G1MaxYears, yearsLicensed,
		)
	}

	return DrivingHistory{
		YearsLicensed:     yearsLicensed,
		LicenceClass:      licenceClass,
		AtFaultCollisions: atFaultCollisions,
		InsuranceClaims:   insuranceClaims,
	}, nil
}
