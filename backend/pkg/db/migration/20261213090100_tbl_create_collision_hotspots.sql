-- +goose Up
-- +goose StatementBegin

-- Places where collisions keep happening.
--
-- Severity, collisions-per-year and the peak two-hour window are all derived
-- in the domain rather than stored, for the same reason the road score is:
-- a stored derivation is a stored chance to disagree with its inputs.
CREATE TABLE collision_hotspots (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name                TEXT      NOT NULL,
    municipality        TEXT      NOT NULL,
    latitude            DOUBLE PRECISION NOT NULL,
    longitude           DOUBLE PRECISION NOT NULL,
    years_of_data       INTEGER   NOT NULL,
    total_collisions    INTEGER   NOT NULL,
    rear_end_collisions INTEGER   NOT NULL,
    -- 24 buckets, index 0 is midnight.
    collisions_by_hour  INTEGER[] NOT NULL,

    -- Every figure in this table is currently an invented placeholder. The
    -- column makes that machine-readable, so the apps can keep labelling it
    -- and a real import can flip it to false per row rather than all at once.
    is_placeholder      BOOLEAN   NOT NULL DEFAULT TRUE,
    source              TEXT      NOT NULL DEFAULT 'invented placeholder',

    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),

    CONSTRAINT hotspots_hourly_has_24_buckets
        CHECK (array_length(collisions_by_hour, 1) = 24),
    CONSTRAINT hotspots_counts_not_negative
        CHECK (total_collisions >= 0 AND rear_end_collisions >= 0 AND years_of_data >= 0),
    CONSTRAINT hotspots_rear_end_within_total
        CHECK (rear_end_collisions <= total_collisions),
    CONSTRAINT hotspots_latitude_valid
        CHECK (latitude BETWEEN -90 AND 90),
    CONSTRAINT hotspots_longitude_valid
        CHECK (longitude BETWEEN -180 AND 180),
    CONSTRAINT hotspots_name_unique UNIQUE (name, municipality)
);

CREATE INDEX collision_hotspots_location_idx
    ON collision_hotspots (latitude, longitude);

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE collision_hotspots;
-- +goose StatementEnd
