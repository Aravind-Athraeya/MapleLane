package main

import (
	"encoding/json"
	"math"
	"sort"
	"strconv"
	"strings"
)

// fieldStats accumulates everything worth knowing about one JSON attribute.
//
// It deliberately records the observed JSON kinds rather than trusting the
// layer metadata, because the two disagree: ArcGIS declares every field in
// the traffic table as a 4000-character string, including the year, the
// month and two booleans. A column type chosen from the declaration would
// be TEXT for all seventeen of them.
type fieldStats struct {
	Name string

	Rows   int // rows examined
	Absent int // the key was not present at all
	Null   int // the key was present and JSON null
	Empty  int // a string that is empty or only whitespace

	// Values holds every distinct non-null, non-empty value with its
	// count. Held in full rather than sampled: these are coded fields and
	// the complete vocabulary is the entire point of the exercise. The
	// widest of them (a location description) is some tens of thousands of
	// entries, which is nothing next to the rows themselves.
	Values map[string]int

	// Observed JSON kinds. More than one means the field is not uniform
	// and any import has to decide which to believe.
	SawString bool
	SawNumber bool
	SawBool   bool

	MaxLen int

	// Numeric summary, populated for fields that parse as numbers —
	// whether they arrived as JSON numbers or as numeric strings.
	NumCount       int
	NumMin, NumMax float64
	NumSum         float64
	numeric        []float64
}

func newFieldStats(name string) *fieldStats {
	return &fieldStats{
		Name:   name,
		Values: make(map[string]int),
		NumMin: math.Inf(1),
		NumMax: math.Inf(-1),
	}
}

// observe folds one row's value for this field into the running totals.
//
// raw is nil when the key was absent, which is distinct from a present JSON
// null. Both mean "no value" to a NULL column, but only the second tells
// you the publisher knows the field exists for that row, and the two
// occurring in the same layer is itself a finding.
func (f *fieldStats) observe(raw json.RawMessage) {
	f.Rows++
	if raw == nil {
		f.Absent++
		return
	}
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "null" {
		f.Null++
		return
	}

	switch {
	case trimmed == "true" || trimmed == "false":
		f.SawBool = true
		f.Values[trimmed]++
		return
	case trimmed != "" && (trimmed[0] == '"'):
		f.SawString = true
		var value string
		if err := json.Unmarshal(raw, &value); err != nil {
			return
		}
		value = strings.TrimSpace(value)
		if value == "" {
			f.Empty++
			return
		}
		if len(value) > f.MaxLen {
			f.MaxLen = len(value)
		}
		f.Values[value]++
		// Numeric strings are tracked as numbers too. ACCIDENT_YEAR
		// arrives as "2008" and is obviously a year; recording its range
		// is more useful than recording that it has nineteen values.
		if n, ok := parseNumber(value); ok {
			f.addNumber(n)
		}
	default:
		f.SawNumber = true
		var value float64
		if err := json.Unmarshal(raw, &value); err != nil {
			return
		}
		f.Values[formatNumber(value)]++
		f.addNumber(value)
	}
}

func (f *fieldStats) addNumber(n float64) {
	f.NumCount++
	f.NumSum += n
	if n < f.NumMin {
		f.NumMin = n
	}
	if n > f.NumMax {
		f.NumMax = n
	}
	f.numeric = append(f.numeric, n)
}

// Missing is every flavour of "nothing here", which is what a NOT NULL
// decision actually turns on.
func (f *fieldStats) Missing() int { return f.Absent + f.Null + f.Empty }

func (f *fieldStats) Distinct() int { return len(f.Values) }

// IsNumericThroughout reports whether every value present parsed as a
// number, which is the test for whether an integer column is safe.
func (f *fieldStats) IsNumericThroughout() bool {
	present := f.Rows - f.Missing()
	return present > 0 && f.NumCount == present
}

// Quantile returns an order statistic of the numeric values.
//
// Used for ages, where the mean hides what the min and max reveal: a
// distribution with a plausible middle and an implausible tail.
func (f *fieldStats) Quantile(q float64) float64 {
	if len(f.numeric) == 0 {
		return 0
	}
	sorted := append([]float64(nil), f.numeric...)
	sort.Float64s(sorted)
	index := int(q * float64(len(sorted)-1))
	return sorted[index]
}

// valueCount is one entry of a field's vocabulary, ready to be sorted.
type valueCount struct {
	Value string
	Count int
}

// Sorted returns the vocabulary most frequent first, ties broken
// alphabetically so the report is reproducible between runs.
func (f *fieldStats) Sorted() []valueCount {
	out := make([]valueCount, 0, len(f.Values))
	for value, count := range f.Values {
		out = append(out, valueCount{value, count})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Value < out[j].Value
	})
	return out
}

// Top returns at most n entries of the vocabulary.
func (f *fieldStats) Top(n int) []valueCount {
	sorted := f.Sorted()
	if len(sorted) > n {
		return sorted[:n]
	}
	return sorted
}

// layerStats is one layer's worth of field statistics plus the field order
// as it appeared on the wire, which is the order the publisher thinks in
// and therefore the most readable order for the report.
type layerStats struct {
	Slug   string
	Rows   int
	Fields map[string]*fieldStats
	Order  []string
}

func newLayerStats(slug string) *layerStats {
	return &layerStats{Slug: slug, Fields: make(map[string]*fieldStats)}
}

// seed fixes the field order before any row is read.
//
// Without it the order comes from Go's map iteration on the first record,
// which is deliberately randomised, so the report's field tables would come
// out shuffled differently on every run and two runs could not be diffed.
// The order passed in is the publisher's own, read off the wire.
func (l *layerStats) seed(order []string) {
	for _, name := range order {
		l.field(name)
	}
}

func (l *layerStats) field(name string) *fieldStats {
	if existing, ok := l.Fields[name]; ok {
		return existing
	}
	created := newFieldStats(name)
	l.Fields[name] = created
	l.Order = append(l.Order, name)
	return created
}

// observeRow folds one record's attributes in.
//
// Fields seen for the first time on a late row are back-filled with the
// absences they missed, so every field's Rows total equals the layer's and
// "absent on 90% of rows" is visible rather than invisible.
func (l *layerStats) observeRow(attributes map[string]json.RawMessage) {
	l.Rows++
	for name, raw := range attributes {
		stats := l.field(name)
		for stats.Rows < l.Rows-1 {
			stats.Rows++
			stats.Absent++
		}
		stats.observe(raw)
	}
	for _, name := range l.Order {
		stats := l.Fields[name]
		if stats.Rows < l.Rows {
			stats.observe(nil)
		}
	}
}

func parseNumber(value string) (float64, bool) {
	var parsed float64
	// json.Unmarshal is a stricter number parser than strconv and rejects
	// the leading zeros and stray signs that would otherwise make a
	// postcode look like an integer.
	if err := json.Unmarshal([]byte(value), &parsed); err != nil {
		return 0, false
	}
	return parsed, true
}

// formatNumber renders a number the way the report should read it: an
// integral value as an integer, so a year is "2008" and not "2008.000000".
func formatNumber(value float64) string {
	if value == math.Trunc(value) && math.Abs(value) < 1e15 {
		return strconv.FormatInt(int64(value), 10)
	}
	return strconv.FormatFloat(value, 'f', -1, 64)
}
