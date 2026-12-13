-- +goose Up
-- +goose StatementBegin

-- A single drive, and the only identity other drivers ever see.
--
-- Until now `GET /nearby-drivers` returned `drivers.id` — a permanent UUID.
-- Anyone within range could log it and recognise the same driver tomorrow,
-- next week, outside their house. The privacy tests did not catch it because
-- they look for a score, a name or a plate, and a stable opaque identifier is
-- none of those. It was a tracking vector hiding inside the type whose whole
-- job is to prevent tracking.
--
-- Encrypting the driver id would not have fixed it. Deterministic encryption
-- of the same input yields the same ciphertext, and a stable opaque string is
-- a perfect tracking handle whether or not anyone can decrypt it — the
-- follower never needs to know *who* you are, only that today's car is
-- yesterday's car.
--
-- What is needed is an identifier stable *within* an encounter and unlinkable
-- *across* them. That is this table: a session id minted when a drive starts,
-- retired when it ends. drivers.id never leaves the server.
CREATE TABLE drive_sessions (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    driver_id   UUID        NOT NULL REFERENCES drivers (id) ON DELETE CASCADE,
    started_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at  TIMESTAMPTZ NOT NULL DEFAULT now() + INTERVAL '4 hours',

    -- The opt-in vehicle descriptor, deliberately held here and not on
    -- `drivers`. It is a property of this drive, not of the person: it dies
    -- with the session, and a driver who shares it today shares nothing
    -- tomorrow unless they choose to again.
    --
    -- Colour and body only. A make and model is distinctive enough for an
    -- unusual car to function as a persistent identifier all on its own,
    -- which would reintroduce exactly what the session id removes.
    vehicle_colour TEXT,
    vehicle_body   TEXT,

    CONSTRAINT sessions_colour_known
        CHECK (vehicle_colour IS NULL OR vehicle_colour IN
               ('silver', 'white', 'black', 'grey', 'blue', 'red')),
    CONSTRAINT sessions_body_known
        CHECK (vehicle_body IS NULL OR vehicle_body IN
               ('sedan', 'hatchback', 'suv', 'pickup', 'van')),
    -- Either both or neither: "the silver" and "the sedan" are both useless.
    CONSTRAINT sessions_vehicle_is_whole
        CHECK ((vehicle_colour IS NULL) = (vehicle_body IS NULL))
);

CREATE INDEX drive_sessions_driver_idx  ON drive_sessions (driver_id);
CREATE INDEX drive_sessions_expiry_idx  ON drive_sessions (expires_at);

-- +goose StatementEnd

-- +goose StatementBegin

-- Repoint positions at the session rather than the driver.
--
-- A position is now doubly anonymous: it carries a session id, and the band
-- served alongside it is still derived by joining through to the history.
ALTER TABLE driver_positions ADD COLUMN session_id UUID;

-- Give every seeded position a session so the fixtures survive the change.
WITH created AS (
    INSERT INTO drive_sessions (driver_id, expires_at, vehicle_colour, vehicle_body)
    SELECT p.driver_id,
           now() + INTERVAL '100 years',
           -- The five seeded cars, so the walkie-talkie fixtures read as
           -- "the silver sedan" rather than "a driver on your left".
           (ARRAY['silver', 'white', 'black', 'blue', 'grey'])[
               1 + (row_number() OVER (ORDER BY p.driver_id))::INT % 5],
           (ARRAY['sedan', 'pickup', 'suv', 'hatchback', 'van'])[
               1 + (row_number() OVER (ORDER BY p.driver_id))::INT % 5]
    FROM driver_positions p
    RETURNING id, driver_id
)
UPDATE driver_positions p
   SET session_id = created.id
  FROM created
 WHERE created.driver_id = p.driver_id;

ALTER TABLE driver_positions ALTER COLUMN session_id SET NOT NULL;
ALTER TABLE driver_positions
    ADD CONSTRAINT positions_session_fk
    FOREIGN KEY (session_id) REFERENCES drive_sessions (id) ON DELETE CASCADE;

-- driver_id goes: a position must not carry the permanent identity at all,
-- so that no future query can accidentally select it.
ALTER TABLE driver_positions DROP CONSTRAINT driver_positions_pkey;
ALTER TABLE driver_positions DROP COLUMN driver_id;
ALTER TABLE driver_positions ADD PRIMARY KEY (session_id);

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE driver_positions DROP CONSTRAINT driver_positions_pkey;
ALTER TABLE driver_positions ADD COLUMN driver_id UUID;
UPDATE driver_positions p
   SET driver_id = s.driver_id
  FROM drive_sessions s
 WHERE s.id = p.session_id;
ALTER TABLE driver_positions ALTER COLUMN driver_id SET NOT NULL;
ALTER TABLE driver_positions ADD PRIMARY KEY (driver_id);
ALTER TABLE driver_positions DROP COLUMN session_id;
DROP TABLE drive_sessions;
-- +goose StatementEnd
