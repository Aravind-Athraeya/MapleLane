package domain

import "fmt"

// The scoring model. This is the central business rule of the product, and as
// of the backend migration this file is the only place it exists.
//
// It used to live in three places: RoadScore.swift, RoadScore.kt, and
// implicitly in whatever each screen displayed. Three copies of a provisional
// weighting is three chances to drift. Now the clients render what the server
// computes and hold no opinion of their own.
//
// The weighting is still provisional. It is a plausible starting point, not an
// actuarial model, and it should be recalibrated against real Ontario
// collision data. The point of moving it here is that recalibration becomes a
// deploy rather than two app releases and a wait for users to update.
const (
	ScoreMin = 0
	ScoreMax = 100

	// Experience is worth up to 60, and stops accruing after ten years — the
	// gap between a new driver and a five-year driver matters far more than
	// the gap between twenty and twenty-five years.
	YearsCap            = 10
	PointsPerYear       = 6
	CollisionFreeBonus  = 30
	PenaltyPerCollision = 18
	PenaltyPerClaim     = 4
)

// RoadScore is a driver's score, 0 to 100, higher meaning more experience and
// a cleaner record.
type RoadScore struct {
	Value int
	Band  ExperienceBand
}

// NewRoadScore computes the score for a history.
func NewRoadScore(h DrivingHistory) RoadScore {
	experience := min(h.YearsLicensed, YearsCap) * PointsPerYear
	licence := h.LicenceClass.ScoreContribution()

	record := CollisionFreeBonus
	if h.AtFaultCollisions > 0 {
		record = max(0, CollisionFreeBonus-h.AtFaultCollisions*PenaltyPerCollision)
	}

	claims := h.InsuranceClaims * PenaltyPerClaim
	raw := experience + licence + record - claims
	value := clamp(raw, ScoreMin, ScoreMax)

	return RoadScore{Value: value, Band: BandForScore(value)}
}

// Contribution is one line of the itemised breakdown shown on the profile
// screen, so a driver can see exactly what their number is made of.
type Contribution struct {
	Label   string
	Points  int
	Maximum int
}

func (c Contribution) IsPenalty() bool { return c.Points < 0 }

// Fraction is how full the bar should be, 0 to 1.
//
// Computed here rather than in each client because three platforms rounding
// the same bar three ways is exactly the sort of drift this migration exists
// to remove.
func (c Contribution) Fraction() float64 {
	if c.Maximum <= 0 {
		return 0
	}
	f := float64(absInt(c.Points)) / float64(c.Maximum)
	if f > 1 {
		return 1
	}
	return f
}

// Contributions is the breakdown for a history, in display order.
func Contributions(h DrivingHistory) []Contribution {
	items := make([]Contribution, 0, 4)

	experience := min(h.YearsLicensed, YearsCap) * PointsPerYear
	items = append(items, Contribution{
		Label:   pluralYears(h.YearsLicensed),
		Points:  experience,
		Maximum: YearsCap * PointsPerYear,
	})

	items = append(items, Contribution{
		Label:   fmt.Sprintf("%s licence", h.LicenceClass.DisplayName()),
		Points:  h.LicenceClass.ScoreContribution(),
		Maximum: LicenceG.ScoreContribution(),
	})

	if h.AtFaultCollisions == 0 {
		items = append(items, Contribution{
			Label:   "No at-fault collisions",
			Points:  CollisionFreeBonus,
			Maximum: CollisionFreeBonus,
		})
	} else {
		items = append(items, Contribution{
			Label:   pluralCollisions(h.AtFaultCollisions),
			Points:  max(0, CollisionFreeBonus-h.AtFaultCollisions*PenaltyPerCollision),
			Maximum: CollisionFreeBonus,
		})
	}

	if h.InsuranceClaims > 0 {
		items = append(items, Contribution{
			Label:   pluralClaims(h.InsuranceClaims),
			Points:  -(h.InsuranceClaims * PenaltyPerClaim),
			Maximum: CollisionFreeBonus,
		})
	}

	return items
}

// ScoringModel describes the weighting itself, so a client can show the
// "how your score is built" copy without hardcoding numbers that this service
// is free to change.
type ScoringModel struct {
	Min                 int
	Max                 int
	YearsCap            int
	PointsPerYear       int
	CollisionFreeBonus  int
	PenaltyPerCollision int
	PenaltyPerClaim     int
	Provisional         bool
	Note                string
	Bands               []ScoringBand
	LicenceClasses      []ScoringLicenceClass
}

type ScoringBand struct {
	Band        ExperienceBand
	DisplayName string
	Guidance    string
	Lower       int
	Upper       int
}

type ScoringLicenceClass struct {
	LicenceClass    LicenceClass
	DisplayName     string
	LongDescription string
	Contribution    int
}

func CurrentScoringModel() ScoringModel {
	bands := make([]ScoringBand, 0, len(AllBands))
	for _, b := range AllBands {
		lower, upper := b.ScoreRange()
		bands = append(bands, ScoringBand{
			Band:        b,
			DisplayName: b.DisplayName(),
			Guidance:    b.Guidance(),
			Lower:       lower,
			Upper:       upper,
		})
	}

	classes := make([]ScoringLicenceClass, 0, len(AllLicenceClasses))
	for _, l := range AllLicenceClasses {
		classes = append(classes, ScoringLicenceClass{
			LicenceClass:    l,
			DisplayName:     l.DisplayName(),
			LongDescription: l.LongDescription(),
			Contribution:    l.ScoreContribution(),
		})
	}

	return ScoringModel{
		Min:                 ScoreMin,
		Max:                 ScoreMax,
		YearsCap:            YearsCap,
		PointsPerYear:       PointsPerYear,
		CollisionFreeBonus:  CollisionFreeBonus,
		PenaltyPerCollision: PenaltyPerCollision,
		PenaltyPerClaim:     PenaltyPerClaim,
		Provisional:         true,
		Note: "A plausible starting point, not an actuarial model. " +
			"Recalibrate against real Ontario collision data.",
		Bands:          bands,
		LicenceClasses: classes,
	}
}

func pluralYears(n int) string {
	if n == 1 {
		return "1 year licensed"
	}
	return fmt.Sprintf("%d years licensed", n)
}

func pluralCollisions(n int) string {
	if n == 1 {
		return "1 at-fault collision"
	}
	return fmt.Sprintf("%d at-fault collisions", n)
}

func pluralClaims(n int) string {
	if n == 1 {
		return "1 insurance claim"
	}
	return fmt.Sprintf("%d insurance claims", n)
}
