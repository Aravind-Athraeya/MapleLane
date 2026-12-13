-- +goose Up
-- +goose StatementBegin

-- Where a driver currently is, while they are driving.
--
-- This table is the "only while moving" privacy rule given a shape. A position
-- is a broadcast with an expiry, not a history: there is no trail column and
-- no archive table, so the service is structurally unable to reconstruct
-- where somebody has been.
--
-- Crucially, there is no band column. The band served to other drivers is
-- derived by joining to drivers and scoring that history, so a position can
-- never claim an experience level its owner has not earned. The seeded
-- fixtures on iOS and Android hardcoded the band next to a licence class with
-- nothing keeping the two honest; this cannot do that.
CREATE TABLE driver_positions (
    driver_id                UUID PRIMARY KEY
                             REFERENCES drivers (id) ON DELETE CASCADE,
    latitude                 DOUBLE PRECISION NOT NULL,
    longitude                DOUBLE PRECISION NOT NULL,
    lane                     TEXT             NOT NULL,
    -- Metres ahead of the observer. Negative means behind.
    relative_distance_metres DOUBLE PRECISION NOT NULL,
    broadcast_at             TIMESTAMPTZ      NOT NULL DEFAULT now(),
    -- A broadcast goes stale rather than being deleted on a timer the client
    -- has to be trusted to honour.
    expires_at               TIMESTAMPTZ      NOT NULL DEFAULT now() + INTERVAL '2 minutes',

    CONSTRAINT positions_lane_known
        CHECK (lane IN ('left', 'centre', 'right')),
    CONSTRAINT positions_latitude_valid
        CHECK (latitude BETWEEN -90 AND 90),
    CONSTRAINT positions_longitude_valid
        CHECK (longitude BETWEEN -180 AND 180)
);

CREATE INDEX driver_positions_expiry_idx ON driver_positions (expires_at);

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE driver_positions;
-- +goose StatementEnd
