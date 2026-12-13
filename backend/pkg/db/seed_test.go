package db

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"testing"

	"maplelane/pkg/domain"
)

// The seed coordinates used to be checked by CoordinateTests.swift, which
// could read SampleCollisionData directly. The seed lives in SQL now, so the
// check lives here — reading the migration rather than the database, so it
// still runs with no Postgres and no Android SDK, like every other test in
// this repo.

var seedRowPattern = regexp.MustCompile(
	`\('([^']+)',\s*(-?\d+\.\d+),\s*(-?\d+\.\d+),\s*(\d+),\s*(\d*\.?\d+),`,
)

func seedMigration(t *testing.T) string {
	t.Helper()
	matches, err := filepath.Glob("migration/*_tbl_insert_seed_data.sql")
	if err != nil || len(matches) == 0 {
		t.Fatalf("could not find the seed migration: %v", err)
	}
	content, err := os.ReadFile(matches[0])
	if err != nil {
		t.Fatalf("could not read the seed migration: %v", err)
	}
	return string(content)
}

func TestSeedHotspotsAreInGreaterHamilton(t *testing.T) {
	rows := seedRowPattern.FindAllStringSubmatch(seedMigration(t), -1)
	if len(rows) == 0 {
		t.Fatal("parsed no hotspot rows out of the seed migration")
	}
	if len(rows) != 6 {
		t.Errorf("found %d seeded hotspots, expected 6", len(rows))
	}

	for _, row := range rows {
		name := row[1]
		latitude, _ := strconv.ParseFloat(row[2], 64)
		longitude, _ := strconv.ParseFloat(row[3], 64)

		coordinate := domain.Coordinate{Latitude: latitude, Longitude: longitude}
		km := domain.MountHope.DistanceTo(coordinate) / 1000

		// Sanity check: everything should be inside greater Hamilton, not
		// accidentally in another province.
		if km > 25 {
			t.Errorf("%s is %.0f km from Mount Hope", name, km)
		}
	}
}

func TestSeedHotspotsAreNotStackedOnTopOfOneAnother(t *testing.T) {
	rows := seedRowPattern.FindAllStringSubmatch(seedMigration(t), -1)

	type point struct {
		name       string
		coordinate domain.Coordinate
	}
	var points []point
	for _, row := range rows {
		latitude, _ := strconv.ParseFloat(row[2], 64)
		longitude, _ := strconv.ParseFloat(row[3], 64)
		points = append(points, point{
			name:       row[1],
			coordinate: domain.Coordinate{Latitude: latitude, Longitude: longitude},
		})
	}

	// Map pins that sit on top of one another hide each other.
	for i, a := range points {
		for _, b := range points[i+1:] {
			if metres := a.coordinate.DistanceTo(b.coordinate); metres < 200 {
				t.Errorf("%s and %s are only %.0f m apart; their pins will overlap",
					a.name, b.name, metres)
			}
		}
	}
}

func TestSeedRearEndSharesArePlausible(t *testing.T) {
	rows := seedRowPattern.FindAllStringSubmatch(seedMigration(t), -1)

	for _, row := range rows {
		share, err := strconv.ParseFloat(row[5], 64)
		if err != nil {
			t.Fatalf("%s: could not parse rear-end share %q", row[1], row[5])
		}
		if share < 0 || share > 1 {
			t.Errorf("%s: rear-end share %v is not a fraction", row[1], share)
		}
	}
}
