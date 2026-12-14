-- +goose Up
-- +goose StatementBegin

-- Where each footage blob lives, and when it stops being allowed to.
--
-- The blobs themselves are in object storage (local disk or S3); this table
-- is the index. It holds no video and no key — only a pointer, a size and an
-- expiry — so a dump of this database reveals that somebody drove, never what
-- the camera saw.
CREATE TABLE footage_segments (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    session_id  UUID NOT NULL REFERENCES drive_sessions (id) ON DELETE CASCADE,

    -- Monotonic per session, so the rolling window is "keep the highest N"
    -- rather than a timestamp comparison that a phone with a wrong clock
    -- could defeat.
    sequence    INTEGER NOT NULL,

    -- Which camera. Separate rows, and separate blobs, so the cabin view can
    -- be deleted on its own schedule without decrypting or re-encoding
    -- anything — the server could not re-encode if it wanted to.
    kind        TEXT NOT NULL,

    storage_key TEXT NOT NULL,
    size_bytes  BIGINT NOT NULL,
    recorded_at TIMESTAMPTZ NOT NULL DEFAULT now(),

    -- Pinned footage survives the rolling delete.
    --
    -- Set two ways: the driver taps Keep, or the service notices a drive that
    -- stopped uploading without ever saying goodbye. The second is the
    -- collision case — a phone destroyed in the crash cannot ask for its own
    -- footage to be saved, so silence has to be the signal.
    pinned      BOOLEAN NOT NULL DEFAULT FALSE,
    pinned_at   TIMESTAMPTZ,
    pin_reason  TEXT,

    CONSTRAINT footage_kind_known CHECK (kind IN ('road', 'cabin')),
    CONSTRAINT footage_sequence_positive CHECK (sequence >= 0),
    CONSTRAINT footage_size_positive CHECK (size_bytes > 0),
    CONSTRAINT footage_pin_has_reason
        CHECK (pinned = FALSE OR (pinned_at IS NOT NULL AND pin_reason IS NOT NULL)),
    CONSTRAINT footage_one_blob_per_slot UNIQUE (session_id, sequence, kind)
);

CREATE INDEX footage_session_idx  ON footage_segments (session_id, sequence DESC);
CREATE INDEX footage_pinned_idx   ON footage_segments (pinned) WHERE pinned = FALSE;
CREATE INDEX footage_recorded_idx ON footage_segments (recorded_at);

-- +goose StatementEnd

-- +goose StatementBegin

-- A drive that ended on purpose, versus one that simply stopped.
--
-- Without this the rolling delete cannot tell "the driver parked and closed
-- the app" from "the phone was destroyed at 4:00pm", and would erase the
-- collision fifteen minutes after it happened — deleting the only footage
-- anyone wanted, exactly on schedule.
ALTER TABLE drive_sessions ADD COLUMN ended_at TIMESTAMPTZ;
ALTER TABLE drive_sessions ADD COLUMN last_upload_at TIMESTAMPTZ;

CREATE INDEX drive_sessions_unfinished_idx
    ON drive_sessions (last_upload_at)
    WHERE ended_at IS NULL;

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE footage_segments;
ALTER TABLE drive_sessions DROP COLUMN ended_at;
ALTER TABLE drive_sessions DROP COLUMN last_upload_at;
-- +goose StatementEnd
