-- +goose Up
-- +goose StatementBegin

-- A driver's volunteered history, and nothing else.
--
-- Note what has no column here: name, licence number, plate, vehicle, email,
-- phone. The service cannot leak identifying information because the schema
-- has nowhere to put it. That is the privacy rule expressed as DDL.
--
-- The road score is deliberately NOT stored. It is derived from this history
-- on every read, so it can never drift out of sync with the history it came
-- from, and recalibrating the weighting needs a deploy rather than a backfill.
CREATE TABLE drivers (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    years_licensed      INTEGER     NOT NULL,
    licence_class       TEXT        NOT NULL,
    at_fault_collisions INTEGER     NOT NULL,
    insurance_claims    INTEGER     NOT NULL,
    joined_at           TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT now(),

    -- The same rules the domain enforces, restated where the data actually
    -- lives. Belt and braces: a bad migration or a direct psql session should
    -- not be able to create a driver the domain would reject.
    CONSTRAINT drivers_years_licensed_range
        CHECK (years_licensed >= 0 AND years_licensed <= 80),
    CONSTRAINT drivers_licence_class_known
        CHECK (licence_class IN ('g1', 'g2', 'g')),
    CONSTRAINT drivers_counts_not_negative
        CHECK (at_fault_collisions >= 0 AND insurance_claims >= 0),
    -- A G1 expires after five years, so a G1 held longer describes nobody.
    CONSTRAINT drivers_g1_cannot_be_held_a_decade
        CHECK (licence_class <> 'g1' OR years_licensed <= 5)
);

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE drivers;
-- +goose StatementEnd
