package domain

import "fmt"

// LicenceClass is one of Ontario's graduated licensing levels.
//
// This is the single most useful thing one driver can know about another, and
// it is what the UK's L plate communicates with a sticker. Maple Lane
// communicates it digitally and in both directions.
type LicenceClass string

const (
	LicenceG1 LicenceClass = "g1"
	LicenceG2 LicenceClass = "g2"
	LicenceG  LicenceClass = "g"
)

// AllLicenceClasses is ordered least to most privileged.
var AllLicenceClasses = []LicenceClass{LicenceG1, LicenceG2, LicenceG}

func (l LicenceClass) Valid() bool {
	switch l {
	case LicenceG1, LicenceG2, LicenceG:
		return true
	}
	return false
}

func (l LicenceClass) DisplayName() string {
	switch l {
	case LicenceG1:
		return "G1"
	case LicenceG2:
		return "G2"
	case LicenceG:
		return "G"
	}
	return string(l)
}

func (l LicenceClass) LongDescription() string {
	switch l {
	case LicenceG1:
		return "Learner. Must drive with a fully licensed driver."
	case LicenceG2:
		return "Can drive alone. Restrictions still apply."
	case LicenceG:
		return "Full licence."
	}
	return ""
}

// ScoreContribution is this licence class's share of the road score.
// Experience with a full licence is worth more than the same number of years
// under supervision.
func (l LicenceClass) ScoreContribution() int {
	switch l {
	case LicenceG1:
		return 0
	case LicenceG2:
		return 12
	case LicenceG:
		return 24
	}
	return 0
}

// Rank orders the classes so callers can compare experience without knowing
// the underlying strings.
func (l LicenceClass) Rank() int {
	switch l {
	case LicenceG1:
		return 0
	case LicenceG2:
		return 1
	case LicenceG:
		return 2
	}
	return -1
}

func ParseLicenceClass(s string) (LicenceClass, error) {
	l := LicenceClass(s)
	if !l.Valid() {
		return "", fmt.Errorf("%w: %q is not one of g1, g2, g", ErrInvalidLicenceClass, s)
	}
	return l, nil
}
