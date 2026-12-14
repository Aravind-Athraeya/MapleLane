package domain

import (
	"testing"
	"time"
)

// The retention rules, which are the whole dash cam product in four
// decisions: how long the road view lives, how long the cabin view lives,
// what freezing means, and how the service notices a crash.

func TestCabinFootageGoesFirst(t *testing.T) {
	now := time.Now()

	fresh := FootageSegment{Kind: FootageCabin, RecordedAt: now.Add(-time.Hour)}
	if ShouldDropCabin(fresh, now) {
		t.Error("cabin footage dropped an hour in, before its three-hour window")
	}

	old := FootageSegment{Kind: FootageCabin, RecordedAt: now.Add(-CabinRetention - time.Minute)}
	if !ShouldDropCabin(old, now) {
		t.Error("cabin footage outlived its window")
	}
}

// The road view is the half an insurer argues over, so it must not be caught
// by the cabin rule.
func TestRoadFootageIsNeverDroppedByTheCabinRule(t *testing.T) {
	now := time.Now()
	ancient := FootageSegment{
		Kind:       FootageRoad,
		RecordedAt: now.Add(-30 * 24 * time.Hour),
	}

	if ShouldDropCabin(ancient, now) {
		t.Error("the cabin rule deleted road footage")
	}
}

func TestPinnedCabinFootageSurvivesItsWindow(t *testing.T) {
	now := time.Now()
	pinnedAt := now.Add(-time.Hour)
	segment := FootageSegment{
		Kind:       FootageCabin,
		RecordedAt: now.Add(-CabinRetention - time.Hour),
		Pinned:     true,
		PinnedAt:   &pinnedAt,
		PinReason:  PinnedByDriver,
	}

	if ShouldDropCabin(segment, now) {
		t.Error("pinned footage was dropped; a kept clip is somebody's insurance claim")
	}
}

func TestPinnedFootageExpiresEventually(t *testing.T) {
	now := time.Now()

	recent := now.Add(-time.Hour)
	fresh := FootageSegment{Pinned: true, PinnedAt: &recent}
	if ShouldExpirePinned(fresh, now) {
		t.Error("pinned footage expired an hour in")
	}

	old := now.Add(-PinnedRetention - time.Minute)
	stale := FootageSegment{Pinned: true, PinnedAt: &old}
	if !ShouldExpirePinned(stale, now) {
		t.Error("pinned footage never expires")
	}
}

func TestUnpinnedFootageIsNotSubjectToThePinnedClock(t *testing.T) {
	now := time.Now()
	segment := FootageSegment{Pinned: false, RecordedAt: now.Add(-100 * time.Hour)}

	if ShouldExpirePinned(segment, now) {
		t.Error("the pinned expiry applied to unpinned footage")
	}
}

// MARK: the dead man's switch

// The case the whole design exists for. You crash at 4:00pm, the phone is
// destroyed, uploads stop. A rolling delete that kept running would erase the
// 4:00 segment at 4:15 — deleting the only footage anybody wanted, exactly on
// schedule.
func TestADriveThatStopsUploadingIsTreatedAsAnIncident(t *testing.T) {
	now := time.Now()
	lastUpload := now.Add(-DeadMansInterval - time.Second)

	if !IsSilent(&lastUpload, nil, now) {
		t.Error("a drive that went silent was not noticed")
	}
}

// A tunnel or a brief signal drop must not freeze footage constantly.
func TestABriefGapIsNotSilence(t *testing.T) {
	now := time.Now()
	lastUpload := now.Add(-DeadMansInterval / 3)

	if IsSilent(&lastUpload, nil, now) {
		t.Error("a short gap was treated as a crash")
	}
}

// A driver who parks and closes the app has ended their drive on purpose.
// Their footage should roll away normally.
func TestACleanlyEndedDriveIsNotSilence(t *testing.T) {
	now := time.Now()
	lastUpload := now.Add(-time.Hour)
	endedAt := now.Add(-time.Hour)

	if IsSilent(&lastUpload, &endedAt, now) {
		t.Error("a drive the driver ended was treated as a crash")
	}
}

// A session that started but never uploaded has not gone silent — it has not
// started recording. Freezing nothing would be harmless but it would also
// pin an empty window forever.
func TestASessionThatNeverUploadedIsNotSilence(t *testing.T) {
	if IsSilent(nil, nil, time.Now()) {
		t.Error("a session with no uploads was treated as a crash")
	}
}

// The freeze has to land before the rolling delete would have erased the
// crash, or the dead man's switch is decorative.
func TestTheFreezeLandsBeforeTheRollingDeleteWouldErase(t *testing.T) {
	windowLength := time.Duration(RollingWindowSegments) * SegmentLength

	if DeadMansInterval >= windowLength {
		t.Fatalf("the window is %v and the switch fires after %v — the crash "+
			"would be deleted before the service noticed", windowLength, DeadMansInterval)
	}

	// And with margin: firing at the last moment would race the sweeper.
	if DeadMansInterval > windowLength/3 {
		t.Errorf("the switch fires after %v of a %v window, which is cutting it fine",
			DeadMansInterval, windowLength)
	}
}

// MARK: keys

func TestStorageKeysGroupBySessionAndSort(t *testing.T) {
	first := StorageKeyFor("abc", 1, FootageRoad)
	tenth := StorageKeyFor("abc", 10, FootageRoad)

	if first != "abc/road-000001.enc" {
		t.Errorf("key = %q", first)
	}
	// Zero-padded so a lexical listing is also chronological, which is what
	// object stores give you cheaply and what a numeric sort is not.
	if !(first < tenth) {
		t.Errorf("%q should sort before %q", first, tenth)
	}

	cabin := StorageKeyFor("abc", 1, FootageCabin)
	if cabin == first {
		t.Error("the two cameras collided on one key")
	}
	// One prefix per drive, so a whole drive is one listing and one delete.
	for _, key := range []string{first, tenth, cabin} {
		if len(key) < 4 || key[:4] != "abc/" {
			t.Errorf("%q is not under the session prefix", key)
		}
	}
}

func TestFootageKindsAreValidated(t *testing.T) {
	for _, kind := range AllFootageKinds {
		if !kind.Valid() {
			t.Errorf("%q should be valid", kind)
		}
	}
	for _, kind := range []FootageKind{"", "dash", "ROAD", "front"} {
		if kind.Valid() {
			t.Errorf("%q should not be valid", kind)
		}
	}
}

func TestPinReasonsAreValidated(t *testing.T) {
	for _, reason := range []PinReason{PinnedByDriver, PinnedBySilence, PinnedByImpact} {
		if !reason.Valid() {
			t.Errorf("%q should be valid", reason)
		}
	}
	if PinReason("because").Valid() {
		t.Error("an arbitrary reason was accepted")
	}
}
