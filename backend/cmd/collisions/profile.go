package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	// tzdata is embedded rather than read from the host. The conversion
	// below is the single most consequential thing this tool asserts, and
	// it must not quietly become a no-op on a machine — a scratch
	// container, most obviously — that has no zoneinfo installed.
	_ "time/tzdata"
)

// eastern is the only timezone this data may be read in. See timeZoneCheck.
var eastern = mustLoadEastern()

func mustLoadEastern() *time.Location {
	location, err := time.LoadLocation("America/Toronto")
	if err != nil {
		panic("America/Toronto is unavailable even with embedded tzdata: " + err.Error())
	}
	return location
}

// Hamilton's bounding box, generously drawn.
//
// The amalgamated city runs from the Burlington boundary down past
// Binbrook and out to Flamborough, so this is wider than the urban area on
// purpose. It is a sanity check for coordinates that are somewhere else
// entirely, not a boundary test.
const (
	hamiltonMinLat = 43.00
	hamiltonMaxLat = 43.55
	hamiltonMinLon = -80.30
	hamiltonMaxLon = -79.55
)

// feature is one line of a downloaded file.
type feature struct {
	Attributes map[string]json.RawMessage `json:"attributes"`
	Geometry   *struct {
		X *float64 `json:"x"`
		Y *float64 `json:"y"`
	} `json:"geometry"`
}

// analysis is everything the report needs, computed once.
type analysis struct {
	Traffic *layerStats
	Injury  *layerStats

	TrafficManifest manifest
	InjuryManifest  manifest

	TrafficBytes int64
	InjuryBytes  int64

	// Year coverage. The traffic layer carries a year string; the injury
	// layer only a timestamp, so its years are derived in Eastern time —
	// which matters for the handful of collisions in the small hours of
	// 1 January, whose UTC year is the previous one.
	TrafficYears map[string]int
	InjuryYears  map[int]int

	EarliestInjury time.Time
	LatestInjury   time.Time

	// Hour-of-day histograms, both readings, so the report can show the
	// difference rather than assert it.
	HourLocal [24]int
	HourUTC   [24]int
	Weekday   [7]int
	MonthOf   [13]int

	ZoneCheck timeZoneCheck

	// Geometry.
	MinLat, MaxLat     float64
	MinLon, MaxLon     float64
	GeometryMissing    int
	GeometryNullIsland int
	GeometryOutside    int
	OutsideExamples    []string

	// Location text.
	TrafficLocationShapes map[string]int
	InjuryLocationShapes  map[string]int
	TrafficLocExamples    map[string][]string
	InjuryLocExamples     map[string][]string

	// Join analysis.
	TrafficLocDistinct  int
	InjuryLocDistinct   int
	LocationExactShared int
	LocationNormShared  int
	GeoIDDistinct       int
	GeoIDPerLocation    map[string]int
	LocationsPerGeoID   map[string]int
	GeoIDAmbiguous      int
	LocationAmbiguous   int

	// Duplicates and contradictions.
	TrafficDuplicateRows    int
	TrafficDuplicateSample  []string
	InjuryDupAccidentNos    int
	InjuryDupExamples       []string
	InjuryDupSameCoord      int
	InjuryDupDiffCoord      int
	DriverAgeImplausible    int
	DriverAgeTooYoung       int
	DriverAgeTooOld         int
	AgeOutliers             map[int]int
	OriginExamples          []string
	DirectionHoldsParty     int
	SecondPartyNotMotorised int
	ChildAgeBand            int
	ChildAgeBandVulnerable  int
	FutureDated             int
	PedestrianContradicts   int
	CyclistContradicts      int
	NonASCII                map[string]int
	NonASCIIExamples        []string

	// Severity cross-reference between layers.
	TrafficInjuryRows int

	scratch
}

// timeZoneCheck is the self-check on ACCIDENT_DATE's epoch.
//
// The claim being tested: ACCIDENT_DATE is epoch milliseconds in real UTC,
// not in local time pretending to be UTC, which is the more common ArcGIS
// publishing mistake. If it were the latter, converting to Eastern would
// shift every collision five hours early and the conclusions drawn from
// hour-of-day would be wrong by most of a working day.
//
// The evidence is the LIGHT field, which the attending officer recorded
// independently of the clock. Hamilton is at 43 degrees north, so
// "Daylight" is possible roughly between 05:00 and 21:30 across the year
// and impossible at 03:00 in any season. Reading the timestamps as UTC puts
// a large share of Daylight collisions in the small hours; reading them in
// Eastern does not. That asymmetry is the check, and it is recomputed on
// every profile run so that a future republication in a different epoch is
// caught rather than inherited.
type timeZoneCheck struct {
	DaylightRows int
	// Share of Daylight-flagged collisions falling in a plausible daylight
	// window, under each reading.
	LocalPlausible float64
	UTCPlausible   float64
	// Mean hour, circularly meaningless but descriptively useful here
	// because the mass is nowhere near midnight under either reading.
	LocalMeanHour float64
	UTCMeanHour   float64
	// Darkness, the mirror test: rows the officer called Dark should not
	// be at midday.
	DarkRows           int
	LocalImplausible   float64
	UTCImplausibleDark float64
	Passed             bool
	Notes              []string
}

// plausibleDaylight is the window in which daylight is possible in Hamilton
// at some point in the year. Generous at both ends: midsummer sunrise is
// about 05:40 and midsummer sunset about 21:05 local, and the officer's
// judgement at the margins is not being second-guessed.
func plausibleDaylight(hour int) bool { return hour >= 5 && hour <= 21 }

func runProfile(dir, out string) error {
	a := &analysis{
		Traffic:               newLayerStats("hamilton_traffic_collisions"),
		Injury:                newLayerStats("hamilton_injury_collisions"),
		TrafficYears:          map[string]int{},
		InjuryYears:           map[int]int{},
		TrafficLocationShapes: map[string]int{},
		InjuryLocationShapes:  map[string]int{},
		TrafficLocExamples:    map[string][]string{},
		InjuryLocExamples:     map[string][]string{},
		GeoIDPerLocation:      map[string]int{},
		LocationsPerGeoID:     map[string]int{},
		NonASCII:              map[string]int{},
		AgeOutliers:           map[int]int{},
		MinLat:                math.Inf(1),
		MaxLat:                math.Inf(-1),
		MinLon:                math.Inf(1),
		MaxLon:                math.Inf(-1),
		scratch: scratch{
			trafficRowKeys:   map[string]int{},
			injuryLocations:  map[string]struct{}{},
			trafficLocations: map[string]struct{}{},
			accidentNumbers:  map[string][]string{},
			geoIDToLocations: map[string]map[string]struct{}{},
			locationToGeoIDs: map[string]map[string]struct{}{},
		},
	}

	var err error
	if a.TrafficManifest, err = readManifest(filepath.Join(dir, a.Traffic.Slug+".manifest.json")); err != nil {
		return fmt.Errorf("traffic manifest (run `collisions fetch` first): %w", err)
	}
	if a.InjuryManifest, err = readManifest(filepath.Join(dir, a.Injury.Slug+".manifest.json")); err != nil {
		return fmt.Errorf("injury manifest (run `collisions fetch` first): %w", err)
	}
	if !a.TrafficManifest.Complete || !a.InjuryManifest.Complete {
		return fmt.Errorf("a download is incomplete; re-run `collisions fetch`")
	}

	// Field order comes off the wire rather than out of a Go map, so two
	// profile runs produce the same document.
	trafficOrder, err := attributeOrder(filepath.Join(dir, a.Traffic.Slug+".ndjson"))
	if err != nil {
		return err
	}
	a.Traffic.seed(trafficOrder)
	injuryOrder, err := attributeOrder(filepath.Join(dir, a.Injury.Slug+".ndjson"))
	if err != nil {
		return err
	}
	a.Injury.seed(injuryOrder)

	if a.TrafficBytes, err = scanLayer(filepath.Join(dir, a.Traffic.Slug+".ndjson"), a.scanTraffic); err != nil {
		return err
	}
	if a.InjuryBytes, err = scanLayer(filepath.Join(dir, a.Injury.Slug+".ndjson"), a.scanInjury); err != nil {
		return err
	}

	a.finish()
	return writeReport(out, a)
}

// attributeOrder reads the key order of the first record's attributes.
//
// JSON objects are unordered by specification and ordered on the wire in
// practice, and ArcGIS emits them in the layer's declared field order —
// which is the order the publisher's own documentation uses and therefore
// the most readable order for a report. A streaming decoder is used rather
// than unmarshalling into a map precisely because a map throws the order
// away.
func attributeOrder(path string) ([]string, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	reader := bufio.NewReaderSize(file, 1<<20)
	line, err := reader.ReadBytes('\n')
	if err != nil && len(line) == 0 {
		return nil, fmt.Errorf("%s: no records", filepath.Base(path))
	}

	var record struct {
		Attributes json.RawMessage `json:"attributes"`
	}
	if err := json.Unmarshal(line, &record); err != nil {
		return nil, err
	}

	decoder := json.NewDecoder(bytes.NewReader(record.Attributes))
	if _, err := decoder.Token(); err != nil { // opening brace
		return nil, err
	}
	var order []string
	for decoder.More() {
		key, err := decoder.Token()
		if err != nil {
			return nil, err
		}
		name, ok := key.(string)
		if !ok {
			return nil, fmt.Errorf("%s: non-string attribute key", filepath.Base(path))
		}
		order = append(order, name)
		// Skip the value, whatever shape it is.
		var discard json.RawMessage
		if err := decoder.Decode(&discard); err != nil {
			return nil, err
		}
	}
	return order, nil
}

// scanLayer streams one newline-delimited JSON file past a callback.
//
// Streamed rather than loaded because the traffic file is 140,000 records
// and there is no reason for all of them to be resident at once; the
// statistics are all single-pass accumulators.
func scanLayer(path string, each func(feature, int) error) (int64, error) {
	file, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil {
		return 0, err
	}

	scanner := bufio.NewScanner(file)
	// A single record is small, but the default 64 KB token limit is close
	// enough to a 4000-character-field layer's worst case to be worth
	// raising rather than debugging later.
	scanner.Buffer(make([]byte, 0, 1<<20), 8<<20)

	line := 0
	for scanner.Scan() {
		line++
		raw := scanner.Bytes()
		if len(strings.TrimSpace(string(raw))) == 0 {
			continue
		}
		var f feature
		if err := json.Unmarshal(raw, &f); err != nil {
			return 0, fmt.Errorf("%s line %d: %w", filepath.Base(path), line, err)
		}
		if err := each(f, line); err != nil {
			return 0, err
		}
	}
	if err := scanner.Err(); err != nil {
		return 0, err
	}
	return info.Size(), nil
}

func (a *analysis) scanTraffic(f feature, _ int) error {
	a.Traffic.observeRow(f.Attributes)

	if year := text(f.Attributes, "ACCIDENT_YEAR"); year != "" {
		a.TrafficYears[year]++
	}
	if class := text(f.Attributes, "CLASSIFICATION_OF_ACCIDENT"); strings.Contains(strings.ToLower(class), "injury") {
		a.TrafficInjuryRows++
	}

	location := text(f.Attributes, "LOCDESCRIP")
	a.recordLocationShape(a.TrafficLocationShapes, a.TrafficLocExamples, location)
	a.recordNonASCII("LOCDESCRIP", location)

	// GEO_ID against location text, to settle whether GEO_ID identifies a
	// place or merely a row.
	geoID := text(f.Attributes, "GEO_ID")
	if geoID != "" && location != "" {
		a.geoIDPair(geoID, normaliseLocation(location))
	}

	// Age bands that no driver can be in. Ontario issues a G1 at sixteen,
	// so a "driver" in the 0-4 band is not a driver, and the question is
	// what the publisher is using the slot for.
	for _, field := range []string{"DRIVER_1_AGEGROUP", "DRIVER_2_AGEGROUP"} {
		switch text(f.Attributes, field) {
		case "0-4", "5-9", "10-14":
			a.ChildAgeBand++
			if text(f.Attributes, "PEDESTRIAN_INVOLVED") == "true" ||
				text(f.Attributes, "CYCLIST_INVOLVED") == "true" {
				a.ChildAgeBandVulnerable++
			}
		}
	}

	// Duplicate detection on the whole attribute set minus the row id.
	// Two collisions genuinely can share every coded field — same junction,
	// same month, same manoeuvre — so these are candidates, not proven
	// duplicates, and the report says so.
	a.trafficRowKeys[trafficRowKey(f.Attributes)]++

	// Pedestrian and cyclist flags against the injury columns that should
	// accompany them.
	if text(f.Attributes, "PEDESTRIAN_INVOLVED") == "true" {
		a.trafficPedRows++
	}
	if text(f.Attributes, "CYCLIST_INVOLVED") == "true" {
		a.trafficCycRows++
	}
	return nil
}

func (a *analysis) scanInjury(f feature, _ int) error {
	a.Injury.observeRow(f.Attributes)

	if millis, ok := epochMillis(f.Attributes, "ACCIDENT_DATE"); ok {
		utc := time.UnixMilli(millis).UTC()
		local := utc.In(eastern)

		a.HourUTC[utc.Hour()]++
		a.HourLocal[local.Hour()]++
		a.Weekday[int(local.Weekday())]++
		a.MonthOf[int(local.Month())]++
		a.InjuryYears[local.Year()]++

		if a.EarliestInjury.IsZero() || local.Before(a.EarliestInjury) {
			a.EarliestInjury = local
		}
		if local.After(a.LatestInjury) {
			a.LatestInjury = local
		}
		if local.After(time.Now()) {
			a.FutureDated++
		}

		switch text(f.Attributes, "LIGHT") {
		case "Daylight":
			a.ZoneCheck.DaylightRows++
			if plausibleDaylight(local.Hour()) {
				a.zoneLocalOK++
			}
			if plausibleDaylight(utc.Hour()) {
				a.zoneUTCOK++
			}
			a.zoneLocalHourSum += float64(local.Hour())
			a.zoneUTCHourSum += float64(utc.Hour())
		case "Dark", "Dark, artificial":
			a.ZoneCheck.DarkRows++
			// Darkness at 13:00 local is impossible in Hamilton in any
			// season, so this is the mirror of the daylight test.
			if local.Hour() >= 11 && local.Hour() <= 15 {
				a.zoneLocalDarkBad++
			}
			if utc.Hour() >= 11 && utc.Hour() <= 15 {
				a.zoneUTCDarkBad++
			}
		}
	}

	if f.Geometry == nil || f.Geometry.X == nil || f.Geometry.Y == nil {
		a.GeometryMissing++
	} else {
		lon, lat := *f.Geometry.X, *f.Geometry.Y
		switch {
		case math.Abs(lat) < 0.01:
			// The projected origin. Testing for exactly 0, 0 does not
			// work and that is the trap: these rows are stored at easting
			// 0, northing 0 in UTM zone 17, and asking the server to
			// reproject to WGS84 turns that into latitude -0.000003,
			// longitude -85.488748 — a point in the Pacific off Ecuador
			// that is not equal to zero in either coordinate. An import
			// filtering on `lat = 0 AND lon = 0` keeps every one of them.
			a.GeometryNullIsland++
			if len(a.OriginExamples) < 4 {
				a.OriginExamples = append(a.OriginExamples, fmt.Sprintf(
					"%s at %.6f, %.6f with LOCATION %q",
					text(f.Attributes, "ACCIDENT_NUMBER"), lat, lon,
					text(f.Attributes, "LOCATION")))
			}
		case lat < hamiltonMinLat || lat > hamiltonMaxLat || lon < hamiltonMinLon || lon > hamiltonMaxLon:
			a.GeometryOutside++
			if len(a.OutsideExamples) < 8 {
				a.OutsideExamples = append(a.OutsideExamples, fmt.Sprintf(
					"%s at %.6f, %.6f (%s)",
					text(f.Attributes, "ACCIDENT_NUMBER"), lat, lon,
					text(f.Attributes, "LOCATION")))
			}
		default:
			a.MinLat = math.Min(a.MinLat, lat)
			a.MaxLat = math.Max(a.MaxLat, lat)
			a.MinLon = math.Min(a.MinLon, lon)
			a.MaxLon = math.Max(a.MaxLon, lon)
		}
	}

	location := text(f.Attributes, "LOCATION")
	a.recordLocationShape(a.InjuryLocationShapes, a.InjuryLocExamples, location)
	a.recordNonASCII("LOCATION", location)
	if location != "" {
		a.injuryLocations[normaliseLocation(location)] = struct{}{}
	}

	if number := text(f.Attributes, "ACCIDENT_NUMBER"); number != "" {
		coordKey := "none"
		if f.Geometry != nil && f.Geometry.X != nil && f.Geometry.Y != nil {
			coordKey = fmt.Sprintf("%.5f,%.5f", *f.Geometry.Y, *f.Geometry.X)
		}
		a.accidentNumbers[number] = append(a.accidentNumbers[number], coordKey)
	}

	for _, field := range []string{"DRIVER_1_AGE", "DRIVER_2_AGE"} {
		if age, ok := number(f.Attributes, field); ok {
			if age < 16 {
				a.DriverAgeTooYoung++
			}
			if age > 100 {
				a.DriverAgeTooOld++
			}
			if age < 16 || age > 100 {
				a.DriverAgeImplausible++
				a.AgeOutliers[int(age)]++
			}
		}
	}

	// The second-party slot. VEHICLE_2_INITIAL_DIRECTION is nominally a
	// compass bearing, and some rows put a party type in it instead.
	switch text(f.Attributes, "VEHICLE_2_INITIAL_DIRECTION") {
	case "Pedestrian", "Cyclist", "Other motor vehicle":
		a.DirectionHoldsParty++
	}
	if vehicle := text(f.Attributes, "VEHICLE_2_TYPE"); vehicle != "" {
		if !isMotorVehicle(vehicle) {
			a.SecondPartyNotMotorised++
		}
	}

	// A "No" in PEDESTRIAN_INVOLVED alongside a recorded pedestrian
	// injury is a contradiction one way; a "Yes" with no pedestrian detail
	// at all is a contradiction the other way. Both matter, because a
	// pedestrian-aware route scorer would believe whichever it read.
	ped := text(f.Attributes, "PEDESTRIAN_INVOLVED")
	pedDetail := text(f.Attributes, "PEDESTRIAN_1_INJURY") != "" ||
		text(f.Attributes, "PEDESTRIAN_1_ACTION") != ""
	if (ped == "No" && pedDetail) || (ped == "Yes" && !pedDetail) {
		a.PedestrianContradicts++
	}
	cyc := text(f.Attributes, "CYCLIST_INVOLVED")
	cycDetail := text(f.Attributes, "CYCLIST_INJURY") != ""
	if (cyc == "No" && cycDetail) || (cyc == "Yes" && !cycDetail) {
		a.CyclistContradicts++
	}
	return nil
}

// Scratch accumulators. Kept off the exported surface of analysis because
// they are intermediate: finish turns them into the figures the report
// quotes.
type scratch struct {
	trafficRowKeys   map[string]int
	trafficPedRows   int
	trafficCycRows   int
	injuryLocations  map[string]struct{}
	trafficLocations map[string]struct{}
	accidentNumbers  map[string][]string
	geoIDToLocations map[string]map[string]struct{}
	locationToGeoIDs map[string]map[string]struct{}

	zoneLocalOK      int
	zoneUTCOK        int
	zoneLocalHourSum float64
	zoneUTCHourSum   float64
	zoneLocalDarkBad int
	zoneUTCDarkBad   int
}

func (a *analysis) recordLocationShape(shapes map[string]int, examples map[string][]string, location string) {
	shape := locationShape(location)
	shapes[shape]++
	if len(examples[shape]) < 4 && location != "" {
		examples[shape] = append(examples[shape], location)
	}
}

// locationShape classifies a location string by its separator.
//
// Two shapes dominate and they mean different geometry: " @ " is a point
// (an intersection) and " btwn " is a line (a mid-block segment between two
// cross streets). Any schema has to carry both, which is the argument
// against a single latitude/longitude column standing in for "where".
func locationShape(location string) string {
	trimmed := strings.TrimSpace(location)
	switch {
	case trimmed == "":
		return "empty"
	case strings.Contains(trimmed, " @ "):
		if strings.Contains(trimmed, " btwn ") {
			return "both @ and btwn"
		}
		return "intersection (X @ Y)"
	case strings.Contains(trimmed, " btwn "):
		if !strings.Contains(trimmed, " & ") {
			return "segment, no & (X btwn A)"
		}
		return "segment (X btwn A & B)"
	default:
		return "other"
	}
}

// normaliseLocation reduces a location string to something two layers could
// be joined on, if a join were possible at all.
//
// Case, punctuation and the direction suffixes are all inconsistently
// applied between the two layers, so an exact-string join is hopeless
// before it starts. This normalisation is the most generous version — if
// even this does not match, nothing will.
func normaliseLocation(location string) string {
	upper := strings.ToUpper(strings.TrimSpace(location))
	upper = strings.ReplaceAll(upper, ".", "")
	upper = strings.ReplaceAll(upper, ",", "")
	upper = strings.ReplaceAll(upper, "'", "")
	// Sort the two sides of an intersection so "A @ B" and "B @ A" agree.
	if parts := strings.SplitN(upper, " @ ", 2); len(parts) == 2 {
		left, right := strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1])
		if left > right {
			left, right = right, left
		}
		return "@|" + squash(left) + "|" + squash(right)
	}
	if parts := strings.SplitN(upper, " BTWN ", 2); len(parts) == 2 {
		road := squash(strings.TrimSpace(parts[0]))
		cross := strings.SplitN(strings.TrimSpace(parts[1]), " & ", 2)
		if len(cross) == 2 {
			left, right := squash(strings.TrimSpace(cross[0])), squash(strings.TrimSpace(cross[1]))
			if left > right {
				left, right = right, left
			}
			return "btwn|" + road + "|" + left + "|" + right
		}
		return "btwn|" + road + "|" + squash(strings.TrimSpace(parts[1]))
	}
	return "other|" + squash(upper)
}

func squash(value string) string { return strings.Join(strings.Fields(value), " ") }

func (a *analysis) geoIDPair(geoID, normalised string) {
	a.geoIDToLocations[geoID] = addToSet(a.geoIDToLocations[geoID], normalised)
	a.locationToGeoIDs[normalised] = addToSet(a.locationToGeoIDs[normalised], geoID)
	a.trafficLocations[normalised] = struct{}{}
}

func addToSet(set map[string]struct{}, value string) map[string]struct{} {
	if set == nil {
		set = make(map[string]struct{}, 1)
	}
	set[value] = struct{}{}
	return set
}

func (a *analysis) recordNonASCII(field, value string) {
	for _, r := range value {
		if r > 127 {
			a.NonASCII[field]++
			if len(a.NonASCIIExamples) < 8 {
				a.NonASCIIExamples = append(a.NonASCIIExamples, field+": "+value)
			}
			return
		}
	}
}

// finish turns the scratch accumulators into reportable figures.
func (a *analysis) finish() {
	// Duplicates in the traffic table.
	for key, count := range a.trafficRowKeys {
		if count > 1 {
			a.TrafficDuplicateRows += count - 1
			if len(a.TrafficDuplicateSample) < 5 {
				a.TrafficDuplicateSample = append(a.TrafficDuplicateSample,
					fmt.Sprintf("%d copies of %s", count, strings.ReplaceAll(key, "\x1f", " | ")))
			}
		}
	}
	sort.Strings(a.TrafficDuplicateSample)

	// Repeated accident numbers in the injury layer. A repeat with the
	// same coordinates is almost certainly a second record of one
	// collision — a second pedestrian, a third vehicle. A repeat at
	// different coordinates is harder to explain and worth flagging
	// separately, because deduplicating on the number alone would then
	// discard a real, differently-placed record.
	for number, coords := range a.accidentNumbers {
		if len(coords) < 2 {
			continue
		}
		a.InjuryDupAccidentNos += len(coords) - 1
		unique := map[string]struct{}{}
		for _, c := range coords {
			unique[c] = struct{}{}
		}
		if len(unique) == 1 {
			a.InjuryDupSameCoord += len(coords) - 1
		} else {
			a.InjuryDupDiffCoord += len(coords) - 1
			if len(a.InjuryDupExamples) < 6 {
				a.InjuryDupExamples = append(a.InjuryDupExamples,
					fmt.Sprintf("%s appears %d times at %d distinct points", number, len(coords), len(unique)))
			}
		}
	}
	sort.Strings(a.InjuryDupExamples)

	a.TrafficLocDistinct = len(a.trafficLocations)
	a.InjuryLocDistinct = len(a.injuryLocations)
	for normalised := range a.injuryLocations {
		if _, ok := a.trafficLocations[normalised]; ok {
			a.LocationNormShared++
		}
	}
	if traffic := a.Traffic.Fields["LOCDESCRIP"]; traffic != nil {
		if injury := a.Injury.Fields["LOCATION"]; injury != nil {
			for value := range injury.Values {
				if _, ok := traffic.Values[value]; ok {
					a.LocationExactShared++
				}
			}
		}
	}

	a.GeoIDDistinct = len(a.geoIDToLocations)
	for geoID, locations := range a.geoIDToLocations {
		a.LocationsPerGeoID[geoID] = len(locations)
		if len(locations) > 1 {
			a.GeoIDAmbiguous++
		}
	}
	for location, ids := range a.locationToGeoIDs {
		a.GeoIDPerLocation[location] = len(ids)
		if len(ids) > 1 {
			a.LocationAmbiguous++
		}
	}

	// The timezone self-check.
	z := &a.ZoneCheck
	if z.DaylightRows > 0 {
		z.LocalPlausible = float64(a.zoneLocalOK) / float64(z.DaylightRows)
		z.UTCPlausible = float64(a.zoneUTCOK) / float64(z.DaylightRows)
		z.LocalMeanHour = a.zoneLocalHourSum / float64(z.DaylightRows)
		z.UTCMeanHour = a.zoneUTCHourSum / float64(z.DaylightRows)
	}
	if z.DarkRows > 0 {
		z.LocalImplausible = float64(a.zoneLocalDarkBad) / float64(z.DarkRows)
		z.UTCImplausibleDark = float64(a.zoneUTCDarkBad) / float64(z.DarkRows)
	}
	z.Passed = true
	if z.DaylightRows < 1000 {
		z.Passed = false
		z.Notes = append(z.Notes, fmt.Sprintf(
			"only %d rows are flagged Daylight, too few to conclude anything", z.DaylightRows))
	}
	if z.LocalPlausible <= z.UTCPlausible {
		z.Passed = false
		z.Notes = append(z.Notes, fmt.Sprintf(
			"reading the epoch as UTC places Daylight collisions in daylight at least as often as converting to Eastern (%.1f%% vs %.1f%%); the epoch may have changed and every hour-of-day figure below is suspect",
			z.UTCPlausible*100, z.LocalPlausible*100))
	}
	if z.LocalPlausible < 0.97 {
		z.Passed = false
		z.Notes = append(z.Notes, fmt.Sprintf(
			"after conversion to Eastern, only %.2f%% of Daylight collisions fall between 05:00 and 21:59; something other than a timezone is wrong",
			z.LocalPlausible*100))
	}
	if z.LocalImplausible >= z.UTCImplausibleDark {
		z.Passed = false
		z.Notes = append(z.Notes, fmt.Sprintf(
			"the Dark mirror-test does not favour Eastern (%.2f%% of Dark rows at midday local vs %.2f%% UTC)",
			z.LocalImplausible*100, z.UTCImplausibleDark*100))
	}
	if z.Passed {
		z.Notes = append(z.Notes, "ACCIDENT_DATE is epoch milliseconds in real UTC; convert to America/Toronto before taking an hour of day.")
	}
}

// worstWindow returns the start hour of the busiest two-hour window and its
// share of all collisions, wrapping past midnight.
func worstWindow(hours [24]int) (int, int, float64) {
	total := 0
	for _, n := range hours {
		total += n
	}
	best, bestCount := 0, -1
	for start := 0; start < 24; start++ {
		count := hours[start] + hours[(start+1)%24]
		if count > bestCount {
			best, bestCount = start, count
		}
	}
	share := 0.0
	if total > 0 {
		share = float64(bestCount) / float64(total)
	}
	return best, bestCount, share
}

// trafficRowKey builds a duplicate-detection key from every coded field,
// excluding only the surrogate row id.
func trafficRowKey(attributes map[string]json.RawMessage) string {
	names := make([]string, 0, len(attributes))
	for name := range attributes {
		if name == "FID" {
			continue
		}
		names = append(names, name)
	}
	sort.Strings(names)
	parts := make([]string, 0, len(names))
	for _, name := range names {
		parts = append(parts, name+"="+text(attributes, name))
	}
	return strings.Join(parts, "\x1f")
}

func text(attributes map[string]json.RawMessage, name string) string {
	raw, ok := attributes[name]
	if !ok {
		return ""
	}
	var value string
	if err := json.Unmarshal(raw, &value); err != nil {
		// Numbers and booleans come back as their literal form, which is
		// what the callers comparing against "true" want.
		trimmed := strings.TrimSpace(string(raw))
		if trimmed == "null" {
			return ""
		}
		return trimmed
	}
	return strings.TrimSpace(value)
}

// number reads a numeric attribute.
//
// The explicit null test is not defensive padding. json.Unmarshal of the
// literal `null` into a float64 succeeds and leaves the value at zero,
// which in the first version of this tool turned 13,262 absent driver ages
// into 13,262 drivers aged nought and reported them as implausible. The
// bug was caught because the implausible count was two orders of magnitude
// larger than the published ages justified.
func number(attributes map[string]json.RawMessage, name string) (float64, bool) {
	raw, ok := attributes[name]
	if !ok {
		return 0, false
	}
	if strings.TrimSpace(string(raw)) == "null" {
		return 0, false
	}
	var value float64
	if err := json.Unmarshal(raw, &value); err != nil {
		return 0, false
	}
	return value, true
}

func epochMillis(attributes map[string]json.RawMessage, name string) (int64, bool) {
	raw, ok := attributes[name]
	if !ok {
		return 0, false
	}
	if strings.TrimSpace(string(raw)) == "null" {
		return 0, false
	}
	var value int64
	if err := json.Unmarshal(raw, &value); err != nil {
		return 0, false
	}
	return value, true
}

// isMotorVehicle reports whether a VEHICLE_n_TYPE value is a motor vehicle.
//
// The list is deliberately the exclusions rather than the inclusions: the
// vocabulary has forty-odd values and grows, so enumerating what counts as
// a car would need editing every time the city adds a truck variant, while
// the set of things that are not motor vehicles is small and stable.
func isMotorVehicle(vehicle string) bool {
	switch vehicle {
	case "Bicycle", "Bike", "E-bike", "Moped", "Other non-motorized",
		"Pedestrian", "Cyclist", "Unknown", "Other", "-":
		return false
	}
	return true
}
