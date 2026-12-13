-- +goose Up
-- +goose StatementBegin

-- Seed data for development, moved here from SampleCollisionData.swift and
-- SampleCollisionData.kt.
--
-- The intersections are real Hamilton locations and the shape of the hourly
-- distribution matches the well-documented weekday afternoon peak, but **the
-- counts are invented**. Every row is flagged is_placeholder = TRUE and every
-- screen showing one says so. Replace this with a real Ontario collision
-- dataset before anyone relies on a number in this app.
--
-- Totals and rear-end counts are computed from the hourly buckets rather than
-- typed in, so the two can never disagree. The Swift seed did this with a
-- private helper function; here the database does it.
WITH seed (name, latitude, longitude, years, rear_end_share, hours) AS (
    VALUES
        ('Upper James St & Rymal Rd W', 43.2086, -79.8850, 3, 0.66,
         ARRAY[1,0,0,0,1,1,2,3,3,2,2,2,3,2,3,4,6,5,3,2,1,1,1,0]),

        ('Upper James St & Mohawk Rd', 43.2275, -79.8862, 3, 0.58,
         ARRAY[0,0,0,0,1,1,2,4,3,2,1,2,2,2,2,3,5,4,3,1,1,1,0,0]),

        ('Barton St E & Kenilworth Ave N', 43.2503, -79.8086, 3, 0.41,
         ARRAY[1,1,0,0,0,1,1,2,2,2,2,3,3,2,2,3,4,3,2,2,2,2,1,1]),

        ('Main St W & Dundurn St S', 43.2576, -79.8930, 3, 0.52,
         ARRAY[0,0,0,0,0,1,1,3,2,1,1,2,2,1,2,2,4,3,2,1,1,1,0,0]),

        ('Upper Wentworth St & Limeridge Rd E', 43.2180, -79.8530, 3, 0.61,
         ARRAY[0,0,0,0,0,0,1,2,2,1,1,2,2,2,2,3,4,3,2,1,1,0,0,0]),

        ('Airport Rd W & Upper James St', 43.1633, -79.9180, 3, 0.47,
         ARRAY[0,0,0,0,0,1,1,2,1,1,1,1,1,1,1,2,3,2,1,1,0,0,0,0])
)
INSERT INTO collision_hotspots (
    name, municipality, latitude, longitude,
    years_of_data, total_collisions, rear_end_collisions, collisions_by_hour,
    is_placeholder, source
)
SELECT
    seed.name,
    'Hamilton, ON',
    seed.latitude,
    seed.longitude,
    seed.years,
    totals.total,
    ROUND(totals.total * seed.rear_end_share),
    seed.hours,
    TRUE,
    'invented placeholder, ported from SampleCollisionData'
FROM seed
CROSS JOIN LATERAL (
    SELECT SUM(hour_count)::INTEGER AS total
    FROM unnest(seed.hours) AS hour_count
) AS totals;

-- +goose StatementEnd

-- +goose StatementBegin

-- The other Maple Lane drivers around you, for development on the simulator.
--
-- The client fixtures stored a band directly next to a licence class, with
-- nothing keeping the two consistent. Here only the history is stored, and the
-- band is derived from it on read, so these fixtures cannot describe a driver
-- who does not add up. The histories below were chosen to land in the same
-- four bands the original fixtures claimed:
--
--   0y G1,  0 collisions, 0 claims -> 30  Learning
--   4y G2,  0 collisions, 1 claim  -> 62  Building
--   12y G,  0 collisions, 0 claims -> 100 Seasoned
--   7y G,   1 collision,  0 claims -> 78  Established
--   3y G2,  0 collisions, 2 claims -> 52  Building
--
-- Spread along Upper James rather than clustered, so the map pins do not sit
-- on top of one another. Latitude tracks how far ahead or behind a driver is;
-- longitude offsets them into their lane.
WITH inserted AS (
    INSERT INTO drivers (years_licensed, licence_class, at_fault_collisions, insurance_claims)
    VALUES
        (0,  'g1', 0, 0),
        (4,  'g2', 0, 1),
        (12, 'g',  0, 0),
        (7,  'g',  1, 0),
        (3,  'g2', 0, 2)
    RETURNING id, years_licensed, licence_class, insurance_claims
),
numbered AS (
    SELECT id, ROW_NUMBER() OVER (
        ORDER BY years_licensed, licence_class, insurance_claims
    ) AS seq
    FROM inserted
),
positions (seq, latitude, longitude, lane, relative_distance_metres) AS (
    VALUES
        (1, 43.1597, -79.9229, 'right',  34.0),   -- 0y  G1 -> Learning
        (2, 43.1487, -79.9243, 'centre', -75.0),  -- 3y  G2 -> Building
        (3, 43.1643, -79.9224, 'right',  118.0),  -- 4y  G2 -> Building
        (4, 43.1689, -79.9261, 'left',   205.0),  -- 7y  G  -> Established
        (5, 43.1528, -79.9268, 'left',   -22.0)   -- 12y G  -> Seasoned
)
INSERT INTO driver_positions (
    driver_id, latitude, longitude, lane, relative_distance_metres, expires_at
)
SELECT
    numbered.id,
    positions.latitude,
    positions.longitude,
    positions.lane,
    positions.relative_distance_metres,
    -- Seeded fixtures do not expire, so the simulator still has traffic
    -- tomorrow. Real broadcasts get the two-minute default.
    now() + INTERVAL '100 years'
FROM numbered
JOIN positions ON positions.seq = numbered.seq;

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DELETE FROM collision_hotspots WHERE source = 'invented placeholder, ported from SampleCollisionData';
-- Positions cascade from drivers.
DELETE FROM drivers WHERE id IN (SELECT driver_id FROM driver_positions);
-- +goose StatementEnd
