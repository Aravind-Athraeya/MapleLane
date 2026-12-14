package main

import (
	"encoding/json"
	"testing"
	"time"
)

// TestCollisionsNumberRejectsNull guards the bug that produced the first
// draft of this profile's worst figure.
//
// json.Unmarshal of the literal `null` into a float64 succeeds and leaves
// the value at zero. Reading an absent DRIVER_2_AGE that way turned 13,262
// missing ages into 13,262 drivers aged nought, which was then reported as
// implausible. The test exists because the mistake is invisible: there is
// no error to check and the value looks like data.
func TestCollisionsNumberRejectsNull(t *testing.T) {
	attributes := map[string]json.RawMessage{
		"present": json.RawMessage(`42`),
		"null":    json.RawMessage(`null`),
	}

	if value, ok := number(attributes, "present"); !ok || value != 42 {
		t.Errorf("present: got %v, %v; want 42, true", value, ok)
	}
	if value, ok := number(attributes, "null"); ok {
		t.Errorf("null: got %v, true; want 0, false — a JSON null is not a zero", value)
	}
	if _, ok := number(attributes, "absent"); ok {
		t.Error("absent: got true; want false")
	}
}

// TestCollisionsEpochIsUTC pins the conversion the whole hour-of-day
// analysis rests on.
//
// The timestamp below is one of the real published values. Read as UTC it
// is 23:14, which the source row records as Daylight — impossible in
// Hamilton. Converted to Eastern it is 19:14 in July, which is daylight.
func TestCollisionsEpochIsUTC(t *testing.T) {
	const millis = 1341875640000

	utc := time.UnixMilli(millis).UTC()
	local := utc.In(eastern)

	if utc.Hour() != 23 {
		t.Fatalf("UTC hour: got %d, want 23 — the fixture has changed", utc.Hour())
	}
	if local.Hour() != 19 {
		t.Errorf("Eastern hour: got %d, want 19", local.Hour())
	}
	if plausibleDaylight(utc.Hour()) {
		t.Error("23:00 should not be a plausible daylight hour")
	}
	if !plausibleDaylight(local.Hour()) {
		t.Error("19:00 Eastern in July should be a plausible daylight hour")
	}
	// Daylight saving has to be applied, not a fixed offset: this date is
	// EDT, four hours behind, not the EST five.
	if _, offset := local.Zone(); offset != -4*3600 {
		t.Errorf("July offset: got %d seconds, want -14400 (EDT)", offset)
	}
}

// TestCollisionsLocationShape covers the two location formats and the
// whitespace difference between the layers, which is real: the traffic
// table writes two spaces around the separator and the injury layer one.
func TestCollisionsLocationShape(t *testing.T) {
	cases := []struct {
		location string
		want     string
	}{
		{"KENILWORTH AV S @ MAPLE AV", "intersection (X @ Y)"},
		{"UPPER JAMES ST  @  WHITE CHURCH RD W", "intersection (X @ Y)"},
		{"PARKSIDE DR btwn BOULDING & RAILWAY LINE", "segment (X btwn A & B)"},
		{"NIKOLA TESLA BV", "other"},
		{"", "empty"},
	}
	for _, c := range cases {
		if got := locationShape(c.location); got != c.want {
			t.Errorf("locationShape(%q) = %q, want %q", c.location, got, c.want)
		}
	}
}

// TestCollisionsNormaliseLocation checks that the generous join key is
// actually generous: the two sides of an intersection are order-independent
// and the layers' differing whitespace does not matter.
func TestCollisionsNormaliseLocation(t *testing.T) {
	if a, b := normaliseLocation("MAIN ST E  @  WELLINGTON ST S"),
		normaliseLocation("Wellington St S @ Main St E"); a != b {
		t.Errorf("intersection sides should be order-independent: %q vs %q", a, b)
	}
	if a, b := normaliseLocation("KING ST E btwn SANFORD & WENTWORTH"),
		normaliseLocation("King St E btwn Wentworth & Sanford"); a != b {
		t.Errorf("segment cross streets should be order-independent: %q vs %q", a, b)
	}
	if a, b := normaliseLocation("MAIN ST E @ JOHN ST S"),
		normaliseLocation("MAIN ST E btwn JOHN & CATHARINE"); a == b {
		t.Error("an intersection and a segment must not normalise to the same key")
	}
}

// TestCollisionsFieldStats exercises the accumulator on the three value
// shapes the layers actually publish, including the empty string that the
// publisher uses interchangeably with null.
func TestCollisionsFieldStats(t *testing.T) {
	f := newFieldStats("ACCIDENT_YEAR")
	for _, raw := range []string{`"2008"`, `"2009"`, `"2008"`, `null`, `"   "`} {
		f.observe(json.RawMessage(raw))
	}
	f.observe(nil)

	if f.Rows != 6 {
		t.Errorf("Rows = %d, want 6", f.Rows)
	}
	if f.Missing() != 3 {
		t.Errorf("Missing = %d, want 3 (one null, one blank, one absent)", f.Missing())
	}
	if f.Distinct() != 2 {
		t.Errorf("Distinct = %d, want 2", f.Distinct())
	}
	if !f.IsNumericThroughout() {
		t.Error("a year published as a string should still read as numeric")
	}
	if f.NumMin != 2008 || f.NumMax != 2009 {
		t.Errorf("range = %v..%v, want 2008..2009", f.NumMin, f.NumMax)
	}
	if top := f.Top(1); len(top) != 1 || top[0].Value != "2008" || top[0].Count != 2 {
		t.Errorf("Top(1) = %v, want 2008 twice", top)
	}
}

// TestCollisionsSuggestedTypes checks that the types come from the values
// rather than from the layer's declaration, which calls everything a
// 4000-character string.
func TestCollisionsSuggestedTypes(t *testing.T) {
	year := newFieldStats("ACCIDENT_YEAR")
	year.observe(json.RawMessage(`"2008"`))
	if _, sql := suggestedTypes(year); sql != "SMALLINT NOT NULL" {
		t.Errorf("year: got %q, want SMALLINT NOT NULL", sql)
	}

	flag := newFieldStats("PEDESTRIAN_INVOLVED")
	flag.observe(json.RawMessage(`"true"`))
	flag.observe(json.RawMessage(`null`))
	if goType, sql := suggestedTypes(flag); goType != "*bool" || sql != "BOOLEAN" {
		t.Errorf("tri-state flag: got %q/%q, want *bool/BOOLEAN", goType, sql)
	}

	// "Yes"/"No" is the same boolean in the other layer's spelling.
	yesNo := newFieldStats("CYCLIST_INVOLVED")
	yesNo.observe(json.RawMessage(`"Yes"`))
	yesNo.observe(json.RawMessage(`"No"`))
	if _, sql := suggestedTypes(yesNo); sql != "BOOLEAN NOT NULL" {
		t.Errorf("Yes/No: got %q, want BOOLEAN NOT NULL", sql)
	}

	empty := newFieldStats("PEDESTRIAN_2_INJURY")
	empty.observe(json.RawMessage(`null`))
	if _, sql := suggestedTypes(empty); sql != "— (always empty)" {
		t.Errorf("empty field: got %q", sql)
	}
}

// TestCollisionsWorstWindow checks the two-hour window, including the wrap
// past midnight that a naive loop over 0..22 would miss.
func TestCollisionsWorstWindow(t *testing.T) {
	var hours [24]int
	hours[16], hours[17] = 100, 110
	if start, count, _ := worstWindow(hours); start != 16 || count != 210 {
		t.Errorf("afternoon peak: got start %d count %d, want 16 and 210", start, count)
	}

	var wrapping [24]int
	wrapping[23], wrapping[0] = 50, 60
	if start, count, _ := worstWindow(wrapping); start != 23 || count != 110 {
		t.Errorf("wrapping peak: got start %d count %d, want 23 and 110", start, count)
	}
}

func TestCollisionsCommas(t *testing.T) {
	for _, c := range []struct {
		in   int
		want string
	}{{0, "0"}, {999, "999"}, {1000, "1,000"}, {142030, "142,030"}, {-1234, "-1,234"}} {
		if got := commas(c.in); got != c.want {
			t.Errorf("commas(%d) = %q, want %q", c.in, got, c.want)
		}
	}
}

// TestCollisionsFormatNumber guards a formatting bug that turned 2008 into
// 28: trimming trailing zeros off an integer is only safe after a decimal
// point, and json.Marshal does not add one.
func TestCollisionsFormatNumber(t *testing.T) {
	for _, c := range []struct {
		in   float64
		want string
	}{{2008, "2008"}, {100, "100"}, {0, "0"}, {43.25, "43.25"}} {
		if got := formatNumber(c.in); got != c.want {
			t.Errorf("formatNumber(%v) = %q, want %q", c.in, got, c.want)
		}
	}
}
