package domain

import "time"

// FootageKind is which camera a blob came from.
//
// Two kinds, stored as two separate blobs, so the cabin view can be dropped
// on its own schedule. That matters because the service cannot decrypt
// anything: "reduce quality after three hours" is impossible, but "delete one
// of the two files after three hours" is a DELETE. Separating the cameras at
// capture is what turns a re-encode problem into a deletion problem.
type FootageKind string

const (
	// FootageRoad is the forward view. The half an insurer argues over.
	FootageRoad FootageKind = "road"
	// FootageCabin is the driver-facing view. The half that is most
	// intrusive and least evidential, so it is the half that goes first.
	FootageCabin FootageKind = "cabin"
)

var AllFootageKinds = []FootageKind{FootageRoad, FootageCabin}

func (k FootageKind) Valid() bool {
	return k == FootageRoad || k == FootageCabin
}

// Retention windows.
//
// These describe the free tier. The numbers are deliberately short: the
// product promise is "we have the crash", not "we have your life".
const (
	// SegmentLength is how much driving one blob covers.
	SegmentLength = 5 * time.Minute

	// RollingWindowSegments is how many segments stay live per camera —
	// fifteen minutes of driving, continuously overwritten.
	//
	// Continuous upload rather than upload-on-incident because a phone
	// destroyed in the collision never gets to trigger anything. The cost is
	// bandwidth, which is why the live stream is road-only and low bitrate;
	// the full-quality clip is still uploaded separately when the phone
	// survives to do it.
	RollingWindowSegments = 3

	// CabinRetention is how long the driver-facing view survives.
	CabinRetention = 3 * time.Hour

	// PinnedRetention is how long frozen footage is kept.
	PinnedRetention = 72 * time.Hour

	// DeadMansInterval is how long a drive may go silent before the service
	// assumes something happened and freezes the window.
	//
	// Several times the upload interval, so a tunnel or a dropped connection
	// does not freeze footage constantly, and short enough that the freeze
	// lands long before the rolling delete would have erased the crash.
	DeadMansInterval = 90 * time.Second
)

// PinReason records why footage was frozen, because the two cases mean very
// different things to whoever reads it later.
type PinReason string

const (
	// PinnedByDriver is somebody tapping Keep.
	PinnedByDriver PinReason = "driver"
	// PinnedBySilence is a drive that stopped uploading without ending.
	//
	// The collision case. A destroyed phone cannot ask for its own footage to
	// be saved, so the absence of a heartbeat has to be the request.
	PinnedBySilence PinReason = "silence"
	// PinnedByImpact is a hard-braking trigger the phone reported before it
	// stopped.
	PinnedByImpact PinReason = "impact"
)

func (r PinReason) Valid() bool {
	switch r {
	case PinnedByDriver, PinnedBySilence, PinnedByImpact:
		return true
	}
	return false
}

// FootageSegment is one blob's worth of recording.
//
// Note what is absent: any key material. The phone seals each blob before
// upload and keeps the key in its secure element, so this record can point at
// footage the service is permanently unable to watch.
type FootageSegment struct {
	ID         string
	SessionID  string
	Sequence   int
	Kind       FootageKind
	StorageKey string
	SizeBytes  int64
	RecordedAt time.Time
	Pinned     bool
	PinnedAt   *time.Time
	PinReason  PinReason
}

// StorageKeyFor builds the object key for a segment.
//
// Grouped by session so a whole drive is one prefix to list and one prefix to
// delete. The session id is already a pseudonym, so the key reveals nothing a
// listing of the bucket would not.
func StorageKeyFor(sessionID string, sequence int, kind FootageKind) string {
	return sessionID + "/" + kind.String() + "-" + pad6(sequence) + ".enc"
}

func (k FootageKind) String() string { return string(k) }

func pad6(n int) string {
	digits := []byte("000000")
	for i := len(digits) - 1; i >= 0 && n > 0; i-- {
		digits[i] = byte('0' + n%10)
		n /= 10
	}
	return string(digits)
}

// ShouldDropCabin reports whether a cabin segment has outlived its window.
//
// The road view stays for the full retention; the cabin view goes at three
// hours. Dropping the driver-facing camera first is not a storage decision —
// it is the least useful footage to an insurer and the most intrusive to the
// person who recorded it, so it is the obvious thing to lose.
func ShouldDropCabin(segment FootageSegment, now time.Time) bool {
	if segment.Kind != FootageCabin || segment.Pinned {
		return false
	}
	return now.Sub(segment.RecordedAt) >= CabinRetention
}

// ShouldExpirePinned reports whether frozen footage has reached its limit.
func ShouldExpirePinned(segment FootageSegment, now time.Time) bool {
	if !segment.Pinned || segment.PinnedAt == nil {
		return false
	}
	return now.Sub(*segment.PinnedAt) >= PinnedRetention
}

// IsSilent reports whether a drive has stopped uploading without ending.
//
// lastUpload is nil for a session that has started but never uploaded, which
// is not silence — it is a drive that has not begun recording.
func IsSilent(lastUpload *time.Time, endedAt *time.Time, now time.Time) bool {
	if endedAt != nil || lastUpload == nil {
		return false
	}
	return now.Sub(*lastUpload) >= DeadMansInterval
}
