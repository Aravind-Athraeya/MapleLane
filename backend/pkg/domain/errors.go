package domain

import "errors"

// Domain errors describe what is wrong. Turning them into status codes and
// user-facing sentences is the transport layer's job, the same split the iOS
// and Android builds use.
var (
	ErrYearsOutOfRange           = errors.New("years licensed is out of range")
	ErrNegativeCount             = errors.New("count cannot be negative")
	ErrHistoryContradictsLicence = errors.New("driving history contradicts the licence class")
	ErrInvalidLicenceClass       = errors.New("invalid licence class")
	ErrDriverNotFound            = errors.New("driver not found")

	// ErrCorruptRow is a stored row that does not describe a real driver.
	//
	// Distinct from the validation errors above, which describe a *caller's*
	// mistake and are safe to explain. This one is the service's own fault:
	// the CHECK constraints should have made it impossible, so it maps to 500
	// and its detail stays in the log rather than going out on the wire.
	ErrCorruptRow      = errors.New("stored row does not describe a real driver")
	ErrHotspotNotFound = errors.New("hotspot not found")
	ErrInvalidVehicle  = errors.New("invalid vehicle descriptor")
	ErrSessionNotFound = errors.New("drive session not found")
	ErrSessionExpired  = errors.New("drive session has ended")
)
