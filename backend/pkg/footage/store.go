// Package footage records the rolling window of encrypted video a phone
// uploads while driving, and decides when each blob stops being allowed to
// exist.
//
// Two jobs it does NOT have: it never decrypts anything, and it never
// re-encodes anything. Both are impossible — the phone holds the key. Every
// retention decision is therefore a DELETE, which is why the cameras are
// uploaded as separate blobs: "drop the cabin view after three hours" has to
// be a deletion, not a transcode.
package footage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"time"

	"maplelane/pkg/domain"
	"maplelane/pkg/storage"
)

var (
	ErrSegmentNotFound = errors.New("no such footage segment")
	ErrNotYourFootage  = errors.New("that footage belongs to another drive")
)

type Store struct {
	db    *sql.DB
	blobs storage.Store
}

func NewStore(db *sql.DB, blobs storage.Store) *Store {
	return &Store{db: db, blobs: blobs}
}

// Record stores a blob and indexes it, then trims the rolling window.
//
// The blob is written before the row, so a crash between the two leaves an
// orphan object rather than a row pointing at nothing. An orphan costs disk
// and is swept later; a dangling row would be footage the UI offers and
// cannot produce.
func (s *Store) Record(
	ctx context.Context,
	sessionID string,
	sequence int,
	kind domain.FootageKind,
	body io.Reader,
	size int64,
) (domain.FootageSegment, error) {
	key := domain.StorageKeyFor(sessionID, sequence, kind)

	if err := s.blobs.Put(ctx, key, body, size, "application/octet-stream"); err != nil {
		return domain.FootageSegment{}, fmt.Errorf("store footage blob: %w", err)
	}

	const query = `
		INSERT INTO footage_segments (session_id, sequence, kind, storage_key, size_bytes)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (session_id, sequence, kind) DO UPDATE
		   SET storage_key = EXCLUDED.storage_key,
		       size_bytes = EXCLUDED.size_bytes,
		       recorded_at = now()
		RETURNING id, session_id, sequence, kind, storage_key, size_bytes,
		          recorded_at, pinned, pinned_at, coalesce(pin_reason, '')`

	segment, err := scanSegment(s.db.QueryRowContext(
		ctx, query, sessionID, sequence, string(kind), key, size))
	if err != nil {
		// The blob is already written. Leaving it is the lesser evil: a
		// sweep reclaims it, whereas deleting here could remove a blob a
		// concurrent retry just succeeded in indexing.
		return domain.FootageSegment{}, fmt.Errorf("index footage segment: %w", err)
	}

	// The heartbeat. This is what the dead man's switch watches.
	if _, err := s.db.ExecContext(ctx,
		`UPDATE drive_sessions SET last_upload_at = now() WHERE id = $1`,
		sessionID); err != nil {
		return domain.FootageSegment{}, fmt.Errorf("record heartbeat: %w", err)
	}

	if err := s.trim(ctx, sessionID, kind); err != nil {
		return domain.FootageSegment{}, err
	}
	return segment, nil
}

// trim enforces the rolling window: keep the newest N unpinned segments per
// camera, delete the rest.
//
// Per camera rather than overall, so a drive uploading both views keeps
// fifteen minutes of each rather than seven and a half of one.
func (s *Store) trim(ctx context.Context, sessionID string, kind domain.FootageKind) error {
	const query = `
		SELECT id, session_id, sequence, kind, storage_key, size_bytes,
		       recorded_at, pinned, pinned_at, coalesce(pin_reason, '')
		  FROM footage_segments
		 WHERE session_id = $1 AND kind = $2 AND pinned = FALSE
		 ORDER BY sequence DESC
		 OFFSET $3`

	rows, err := s.db.QueryContext(ctx, query,
		sessionID, string(kind), domain.RollingWindowSegments)
	if err != nil {
		return fmt.Errorf("find expired segments: %w", err)
	}

	stale, err := scanSegments(rows)
	if err != nil {
		return err
	}
	return s.deleteAll(ctx, stale)
}

// Pin freezes a drive's current window so the rolling delete stops touching it.
func (s *Store) Pin(ctx context.Context, sessionID string, reason domain.PinReason) (int64, error) {
	if !reason.Valid() {
		return 0, fmt.Errorf("unknown pin reason %q", reason)
	}

	result, err := s.db.ExecContext(ctx, `
		UPDATE footage_segments
		   SET pinned = TRUE, pinned_at = now(), pin_reason = $2
		 WHERE session_id = $1 AND pinned = FALSE`,
		sessionID, string(reason))
	if err != nil {
		return 0, fmt.Errorf("pin footage: %w", err)
	}
	return result.RowsAffected()
}

// List returns a drive's segments, newest first.
func (s *Store) List(ctx context.Context, sessionID string) ([]domain.FootageSegment, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, session_id, sequence, kind, storage_key, size_bytes,
		       recorded_at, pinned, pinned_at, coalesce(pin_reason, '')
		  FROM footage_segments
		 WHERE session_id = $1
		 ORDER BY sequence DESC, kind`, sessionID)
	if err != nil {
		return nil, fmt.Errorf("list footage: %w", err)
	}
	return scanSegments(rows)
}

// Open returns the bytes of one segment, still encrypted.
//
// The caller decrypts on the device. Nothing in this process can.
func (s *Store) Open(
	ctx context.Context, segmentID string,
) (domain.FootageSegment, io.ReadCloser, error) {
	segment, err := scanSegment(s.db.QueryRowContext(ctx, `
		SELECT id, session_id, sequence, kind, storage_key, size_bytes,
		       recorded_at, pinned, pinned_at, coalesce(pin_reason, '')
		  FROM footage_segments WHERE id = $1`, segmentID))
	if errors.Is(err, sql.ErrNoRows) {
		return domain.FootageSegment{}, nil, fmt.Errorf("%w: %s", ErrSegmentNotFound, segmentID)
	}
	if err != nil {
		return domain.FootageSegment{}, nil, fmt.Errorf("find segment: %w", err)
	}

	reader, _, err := s.blobs.Get(ctx, segment.StorageKey)
	if errors.Is(err, storage.ErrNotFound) {
		return domain.FootageSegment{}, nil,
			fmt.Errorf("%w: blob missing for %s", ErrSegmentNotFound, segmentID)
	}
	if err != nil {
		return domain.FootageSegment{}, nil, fmt.Errorf("open blob: %w", err)
	}
	return segment, reader, nil
}

// SweepResult reports what a maintenance pass did.
type SweepResult struct {
	Frozen       int64
	CabinDropped int64
	PinsExpired  int64
	Orphaned     int64
}

// Sweep runs the retention rules.
//
// Three jobs in a fixed order, and the order matters: freezing runs first so
// that a drive which has just gone silent has its window protected before
// anything else considers deleting from it.
func (s *Store) Sweep(ctx context.Context, now time.Time) (SweepResult, error) {
	var result SweepResult

	frozen, err := s.freezeSilentDrives(ctx)
	if err != nil {
		return result, err
	}
	result.Frozen = frozen

	dropped, err := s.dropOldCabinFootage(ctx)
	if err != nil {
		return result, err
	}
	result.CabinDropped = dropped

	expired, err := s.expirePinned(ctx)
	if err != nil {
		return result, err
	}
	result.PinsExpired = expired

	orphaned, err := s.dropFootageOfDeadSessions(ctx)
	if err != nil {
		return result, err
	}
	result.Orphaned = orphaned

	return result, nil
}

// dropFootageOfDeadSessions deletes blobs whose drive is over, before the
// session sweeper removes the rows that point at them.
//
// footage_segments cascades from drive_sessions, so deleting a session takes
// its rows with it — and leaves every blob on disk forever, referenced by
// nothing and found by no query. The leak is invisible until a disk fills.
//
// This runs first and deletes blob-and-row together through deleteAll, so by
// the time the session sweeper runs there is nothing left to orphan.
func (s *Store) dropFootageOfDeadSessions(ctx context.Context) (int64, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT f.id, f.session_id, f.sequence, f.kind, f.storage_key, f.size_bytes,
		       f.recorded_at, f.pinned, f.pinned_at, coalesce(f.pin_reason, '')
		  FROM footage_segments f
		  JOIN drive_sessions s ON s.id = f.session_id
		 WHERE f.pinned = FALSE
		   AND (s.ended_at IS NOT NULL OR s.expires_at <= now())`)
	if err != nil {
		return 0, fmt.Errorf("find footage of finished drives: %w", err)
	}

	stale, err := scanSegments(rows)
	if err != nil {
		return 0, err
	}
	if err := s.deleteAll(ctx, stale); err != nil {
		return 0, err
	}
	return int64(len(stale)), nil
}

// freezeSilentDrives is the dead man's switch.
//
// A drive that stopped uploading without ever ending is, as far as this
// service can tell, a phone that was destroyed. It cannot ask for its own
// footage to be saved, so silence is the request.
//
// False positives — a tunnel, a flat battery, a force-quit — cost one frozen
// window each. That is the right way round: keeping fifteen minutes nobody
// needed is cheap, and deleting the one crash anybody did is not.
func (s *Store) freezeSilentDrives(ctx context.Context) (int64, error) {
	result, err := s.db.ExecContext(ctx, `
		UPDATE footage_segments f
		   SET pinned = TRUE, pinned_at = now(), pin_reason = $1
		  FROM drive_sessions s
		 WHERE f.session_id = s.id
		   AND f.pinned = FALSE
		   AND s.ended_at IS NULL
		   AND s.last_upload_at IS NOT NULL
		   AND s.last_upload_at < now() - $2::interval`,
		string(domain.PinnedBySilence),
		fmt.Sprintf("%d seconds", int(domain.DeadMansInterval.Seconds())))
	if err != nil {
		return 0, fmt.Errorf("freeze silent drives: %w", err)
	}
	return result.RowsAffected()
}

func (s *Store) dropOldCabinFootage(ctx context.Context) (int64, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, session_id, sequence, kind, storage_key, size_bytes,
		       recorded_at, pinned, pinned_at, coalesce(pin_reason, '')
		  FROM footage_segments
		 WHERE kind = 'cabin' AND pinned = FALSE
		   AND recorded_at < now() - $1::interval`,
		fmt.Sprintf("%d seconds", int(domain.CabinRetention.Seconds())))
	if err != nil {
		return 0, fmt.Errorf("find old cabin footage: %w", err)
	}

	stale, err := scanSegments(rows)
	if err != nil {
		return 0, err
	}
	if err := s.deleteAll(ctx, stale); err != nil {
		return 0, err
	}
	return int64(len(stale)), nil
}

func (s *Store) expirePinned(ctx context.Context) (int64, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, session_id, sequence, kind, storage_key, size_bytes,
		       recorded_at, pinned, pinned_at, coalesce(pin_reason, '')
		  FROM footage_segments
		 WHERE pinned = TRUE AND pinned_at < now() - $1::interval`,
		fmt.Sprintf("%d seconds", int(domain.PinnedRetention.Seconds())))
	if err != nil {
		return 0, fmt.Errorf("find expired pins: %w", err)
	}

	stale, err := scanSegments(rows)
	if err != nil {
		return 0, err
	}
	if err := s.deleteAll(ctx, stale); err != nil {
		return 0, err
	}
	return int64(len(stale)), nil
}

// deleteAll removes blobs then rows.
//
// Blob first, for the same reason Record writes it first: an orphaned object
// is reclaimable, a row pointing at a missing blob is footage the UI offers
// and cannot produce.
func (s *Store) deleteAll(ctx context.Context, segments []domain.FootageSegment) error {
	for _, segment := range segments {
		if err := s.blobs.Delete(ctx, segment.StorageKey); err != nil {
			return fmt.Errorf("delete blob %s: %w", segment.StorageKey, err)
		}
		if _, err := s.db.ExecContext(ctx,
			`DELETE FROM footage_segments WHERE id = $1`, segment.ID); err != nil {
			return fmt.Errorf("delete segment row: %w", err)
		}
	}
	return nil
}

func scanSegment(scanner interface{ Scan(...any) error }) (domain.FootageSegment, error) {
	var (
		segment  domain.FootageSegment
		kind     string
		pinnedAt sql.NullTime
		reason   string
	)
	err := scanner.Scan(
		&segment.ID, &segment.SessionID, &segment.Sequence, &kind,
		&segment.StorageKey, &segment.SizeBytes, &segment.RecordedAt,
		&segment.Pinned, &pinnedAt, &reason,
	)
	if err != nil {
		return domain.FootageSegment{}, err
	}
	segment.Kind = domain.FootageKind(kind)
	segment.PinReason = domain.PinReason(reason)
	if pinnedAt.Valid {
		at := pinnedAt.Time
		segment.PinnedAt = &at
	}
	return segment, nil
}

func scanSegments(rows *sql.Rows) ([]domain.FootageSegment, error) {
	defer rows.Close()

	out := make([]domain.FootageSegment, 0, 8)
	for rows.Next() {
		segment, err := scanSegment(rows)
		if err != nil {
			return nil, fmt.Errorf("scan segment: %w", err)
		}
		out = append(out, segment)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate segments: %w", err)
	}
	return out, nil
}
