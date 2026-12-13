package domain

import (
	"errors"
	"testing"
)

// Mirrors DrivingHistoryTests.swift and DrivingHistoryTest.kt.

func TestAcceptsAPlausibleProfile(t *testing.T) {
	h, err := NewDrivingHistory(4, LicenceG2, 0, 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if h.YearsLicensed != 4 || h.LicenceClass != LicenceG2 {
		t.Errorf("history did not round-trip its inputs: %+v", h)
	}
}

func TestRejectsNegativeCounts(t *testing.T) {
	if _, err := NewDrivingHistory(4, LicenceG2, -1, 0); !errors.Is(err, ErrNegativeCount) {
		t.Errorf("negative collisions: err = %v, want ErrNegativeCount", err)
	}
	if _, err := NewDrivingHistory(4, LicenceG2, 0, -1); !errors.Is(err, ErrNegativeCount) {
		t.Errorf("negative claims: err = %v, want ErrNegativeCount", err)
	}
}

func TestRejectsImpossibleYears(t *testing.T) {
	if _, err := NewDrivingHistory(-1, LicenceG, 0, 0); !errors.Is(err, ErrYearsOutOfRange) {
		t.Errorf("negative years: err = %v, want ErrYearsOutOfRange", err)
	}
	if _, err := NewDrivingHistory(MaxYearsLicensed+1, LicenceG, 0, 0); !errors.Is(err, ErrYearsOutOfRange) {
		t.Errorf("too many years: err = %v, want ErrYearsOutOfRange", err)
	}
}

func TestRejectsALearnerLicensedForADecade(t *testing.T) {
	// A G1 expires after five years, so this combination describes nobody.
	_, err := NewDrivingHistory(10, LicenceG1, 0, 0)
	if !errors.Is(err, ErrHistoryContradictsLicence) {
		t.Errorf("err = %v, want ErrHistoryContradictsLicence", err)
	}
}

func TestAllowsAG1WithinTheFiveYearWindow(t *testing.T) {
	if _, err := NewDrivingHistory(G1MaxYears, LicenceG1, 0, 0); err != nil {
		t.Errorf("a %d-year G1 should be allowed, got %v", G1MaxYears, err)
	}
}

func TestRejectsAnUnknownLicenceClass(t *testing.T) {
	if _, err := NewDrivingHistory(4, LicenceClass("g3"), 0, 0); !errors.Is(err, ErrInvalidLicenceClass) {
		t.Errorf("err = %v, want ErrInvalidLicenceClass", err)
	}
}

func TestParseLicenceClass(t *testing.T) {
	for _, valid := range []string{"g1", "g2", "g"} {
		if _, err := ParseLicenceClass(valid); err != nil {
			t.Errorf("ParseLicenceClass(%q) = %v, want no error", valid, err)
		}
	}
	for _, invalid := range []string{"", "G1 ", "class5", "m"} {
		if _, err := ParseLicenceClass(invalid); err == nil {
			t.Errorf("ParseLicenceClass(%q) should have failed", invalid)
		}
	}
}
