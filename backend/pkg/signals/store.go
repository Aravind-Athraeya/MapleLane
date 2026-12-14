// Package signals carries the fixed phrases one driver taps at another.
//
// No free-form text anywhere: a client sends a kind from a known list and the
// service supplies the words. That is not a simplification — it is the
// moderation model. There is no field for abuse to arrive in, nothing to
// filter and nothing to report, because the entire vocabulary is six phrases
// chosen in advance.
package signals

import (
	"context"
	"database/sql"
	"fmt"

	"maplelane/pkg/domain"
)

type Store struct {
	db *sql.DB
}

func NewStore(db *sql.DB) *Store { return &Store{db: db} }

// Send records a signal. toID is empty for a broadcast to everyone in range.
func (s *Store) Send(
	ctx context.Context, fromID, toID string, kind domain.SignalKind,
) (domain.Signal, error) {
	var recipient any
	if toID != "" {
		recipient = toID
	}

	const query = `
		INSERT INTO signals (from_id, to_id, kind, expires_at)
		VALUES ($1, $2, $3, now() + $4::interval)
		RETURNING id, from_id, coalesce(to_id::text, ''), kind, sent_at, expires_at`

	var (
		signal  domain.Signal
		rawKind string
	)
	err := s.db.QueryRowContext(ctx, query,
		fromID, recipient, string(kind),
		fmt.Sprintf("%d seconds", int(domain.SignalTTL.Seconds())),
	).Scan(&signal.ID, &signal.FromID, &signal.ToID, &rawKind,
		&signal.SentAt, &signal.ExpiresAt)
	if err != nil {
		return domain.Signal{}, fmt.Errorf("send signal: %w", err)
	}

	signal.Kind = domain.SignalKind(rawKind)
	return signal, nil
}

// Inbox returns the live signals aimed at a drive.
//
// Expiry is filtered in the query rather than relying on the sweeper, so a
// driver polling at an awkward moment never sees a stale phrase. A signal
// about a junction you have already left is worse than no signal.
func (s *Store) Inbox(ctx context.Context, sessionID string) ([]domain.Signal, error) {
	const query = `
		SELECT id, from_id, coalesce(to_id::text, ''), kind, sent_at, expires_at
		  FROM signals
		 WHERE expires_at > now()
		   AND from_id <> $1::uuid
		   AND (to_id IS NULL OR to_id = $1::uuid)
		 ORDER BY sent_at DESC
		 LIMIT 20`

	rows, err := s.db.QueryContext(ctx, query, sessionID)
	if err != nil {
		return nil, fmt.Errorf("read signal inbox: %w", err)
	}
	defer rows.Close()

	out := make([]domain.Signal, 0, 8)
	for rows.Next() {
		var (
			signal  domain.Signal
			rawKind string
		)
		if err := rows.Scan(&signal.ID, &signal.FromID, &signal.ToID, &rawKind,
			&signal.SentAt, &signal.ExpiresAt); err != nil {
			return nil, fmt.Errorf("scan signal: %w", err)
		}
		signal.Kind = domain.SignalKind(rawKind)
		out = append(out, signal)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate signals: %w", err)
	}
	return out, nil
}

// Sweep deletes expired signals.
func (s *Store) Sweep(ctx context.Context) (int64, error) {
	result, err := s.db.ExecContext(ctx, `DELETE FROM signals WHERE expires_at <= now()`)
	if err != nil {
		return 0, fmt.Errorf("sweep signals: %w", err)
	}
	return result.RowsAffected()
}

// RecentlySent counts a drive's signals in the last minute.
//
// The rate limit's input. Somebody tapping "after you" forty times is not
// communicating, and the screen receiving it is in a moving car.
func (s *Store) RecentlySent(ctx context.Context, fromID string) (int, error) {
	var count int
	err := s.db.QueryRowContext(ctx,
		`SELECT count(*) FROM signals
		  WHERE from_id = $1::uuid AND sent_at > now() - INTERVAL '1 minute'`,
		fromID).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("count recent signals: %w", err)
	}
	return count, nil
}
