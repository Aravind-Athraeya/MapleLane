package domain

// min and max are Go 1.21 builtins; these are the two small helpers that are
// not, kept here so the scoring code reads like the Swift and Kotlin it was
// ported from.

func clamp(value, lower, upper int) int {
	if value < lower {
		return lower
	}
	if value > upper {
		return upper
	}
	return value
}

func absInt(value int) int {
	if value < 0 {
		return -value
	}
	return value
}
