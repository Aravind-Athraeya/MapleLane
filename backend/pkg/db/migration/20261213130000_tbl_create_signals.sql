-- +goose Up
-- +goose StatementBegin

-- One thing said at a junction, once.
--
-- Both ends are drive-session pseudonyms, never driver ids, so a signal
-- cannot be traced to a person and the record of it dies with the drive it
-- belongs to. The table holds a kind, not text: a client picks from a fixed
-- list and the service supplies the words, so there is no free-form field for
-- anyone to put abuse in.
CREATE TABLE signals (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    from_id    UUID NOT NULL REFERENCES drive_sessions (id) ON DELETE CASCADE,
    -- NULL addresses everyone in range.
    to_id      UUID REFERENCES drive_sessions (id) ON DELETE CASCADE,
    kind       TEXT NOT NULL,
    sent_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at TIMESTAMPTZ NOT NULL DEFAULT now() + INTERVAL '30 seconds',

    CONSTRAINT signals_kind_known CHECK (kind IN
        ('after_you', 'go_ahead', 'thanks', 'sorry', 'waiting', 'hazard_ahead')),
    CONSTRAINT signals_not_to_self CHECK (to_id IS NULL OR to_id <> from_id)
);

CREATE INDEX signals_expiry_idx ON signals (expires_at);
CREATE INDEX signals_to_idx     ON signals (to_id, sent_at DESC);
CREATE INDEX signals_from_idx   ON signals (from_id, sent_at DESC);

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE signals;
-- +goose StatementEnd
