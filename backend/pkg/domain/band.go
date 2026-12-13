package domain

// ExperienceBand is one of the four words other drivers are allowed to see.
//
// Deliberately coarse. A precise number invites ranking and comparison; a band
// invites people to leave more room. The band is the entire public surface of
// a driver's record, and on this service it is the only part that ever crosses
// the wire to anybody but the driver themselves.
type ExperienceBand string

const (
	BandLearning    ExperienceBand = "learning"
	BandBuilding    ExperienceBand = "building"
	BandEstablished ExperienceBand = "established"
	BandSeasoned    ExperienceBand = "seasoned"
)

// AllBands is ordered least to most experienced.
var AllBands = []ExperienceBand{BandLearning, BandBuilding, BandEstablished, BandSeasoned}

type bandRange struct {
	lower, upper int
}

var bandRanges = map[ExperienceBand]bandRange{
	BandLearning:    {0, 39},
	BandBuilding:    {40, 64},
	BandEstablished: {65, 84},
	BandSeasoned:    {85, 100},
}

func (b ExperienceBand) DisplayName() string {
	switch b {
	case BandLearning:
		return "Learning"
	case BandBuilding:
		return "Building"
	case BandEstablished:
		return "Established"
	case BandSeasoned:
		return "Seasoned"
	}
	return string(b)
}

// Guidance is what a nearby driver should actually do about it.
func (b ExperienceBand) Guidance() string {
	switch b {
	case BandLearning:
		return "Give extra space. Expect hesitation at merges and lights."
	case BandBuilding:
		return "Confident in routine driving, less so in heavy merges."
	case BandEstablished:
		return "Full licence, clean record. No special handling needed."
	case BandSeasoned:
		return "A decade or more without a claim."
	}
	return ""
}

func (b ExperienceBand) ScoreRange() (lower, upper int) {
	r := bandRanges[b]
	return r.lower, r.upper
}

// Rank orders the bands so an advisory can pick the least experienced driver.
func (b ExperienceBand) Rank() int {
	for i, candidate := range AllBands {
		if candidate == b {
			return i
		}
	}
	return -1
}

// BandForScore maps a score onto its band. Falls back to Learning so an
// out-of-range value can never produce an empty band on the wire.
func BandForScore(value int) ExperienceBand {
	for _, b := range AllBands {
		r := bandRanges[b]
		if value >= r.lower && value <= r.upper {
			return b
		}
	}
	return BandLearning
}
