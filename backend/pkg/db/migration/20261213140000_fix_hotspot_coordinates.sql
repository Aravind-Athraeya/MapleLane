-- +goose Up
-- Put the six hotspots where the junctions they name actually are.
--
-- The seed migration used hand-estimated coordinates. The names were real
-- Hamilton intersections and the hourly shape was real, but the latitude and
-- longitude were guesses, wrong by between 235 m and 973 m.
--
-- That is not a cosmetic error. Route scoring matches a hotspot against the
-- route's geometry within 120 m, so a junction placed 400 m away is simply
-- not on the road it belongs to — and may be on a different one. Reverse
-- geocoding the old "Upper James St & Mohawk Rd" point returned
-- "547 West 5th Street", a road a kilometre west. Live Google routing
-- therefore reported the hotspot on a West 5th Street route, which does not
-- pass it, and reported no hotspot on the Upper James route, which does.
-- Both failures came from this table, not from the matching.
--
-- Each coordinate below was forward-geocoded from the junction name and then
-- reverse-geocoded back as a check; the two Upper James junctions round-trip
-- to "UPPER JAMES at MOHAWK" and "RYMAL at UPPER JAMES" exactly. The
-- collision counts remain invented, and is_placeholder still says so — this
-- migration fixes where, not how many.

UPDATE collision_hotspots SET latitude = 43.15576, longitude = -79.91193
 WHERE name = 'Airport Rd W & Upper James St';

UPDATE collision_hotspots SET latitude = 43.24920, longitude = -79.80610
 WHERE name = 'Barton St E & Kenilworth Ave N';

UPDATE collision_hotspots SET latitude = 43.25980, longitude = -79.88890
 WHERE name = 'Main St W & Dundurn St S';

UPDATE collision_hotspots SET latitude = 43.22890, longitude = -79.88170
 WHERE name = 'Upper James St & Mohawk Rd';

UPDATE collision_hotspots SET latitude = 43.20260, longitude = -79.89330
 WHERE name = 'Upper James St & Rymal Rd W';

UPDATE collision_hotspots SET latitude = 43.21150, longitude = -79.85170
 WHERE name = 'Upper Wentworth St & Limeridge Rd E';

-- +goose Down
UPDATE collision_hotspots SET latitude = 43.1633, longitude = -79.9180
 WHERE name = 'Airport Rd W & Upper James St';
UPDATE collision_hotspots SET latitude = 43.2503, longitude = -79.8086
 WHERE name = 'Barton St E & Kenilworth Ave N';
UPDATE collision_hotspots SET latitude = 43.2576, longitude = -79.8930
 WHERE name = 'Main St W & Dundurn St S';
UPDATE collision_hotspots SET latitude = 43.2275, longitude = -79.8862
 WHERE name = 'Upper James St & Mohawk Rd';
UPDATE collision_hotspots SET latitude = 43.2086, longitude = -79.8850
 WHERE name = 'Upper James St & Rymal Rd W';
UPDATE collision_hotspots SET latitude = 43.2180, longitude = -79.8530
 WHERE name = 'Upper Wentworth St & Limeridge Rd E';
