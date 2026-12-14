package domain

// Google's encoded polyline format.
//
// Both routing providers return it — Google natively, OSRM when asked — so
// the service decodes one thing whichever answered, and so does each app.
//
// It matters here for a reason beyond transport. A route's *steps* are
// instructions, not geometry: "turn left onto Upper James St" can stand for
// seven and a half kilometres of road that bends, and treating that as a
// straight line puts the route up to a few hundred metres away from where
// the car actually drives. The polyline is the road itself, at a point every
// few metres, which is what hotspot matching has to measure against.

// DecodePolyline turns the encoded form into coordinates.
//
// Returns nil for an empty or malformed string rather than a partial line:
// a half-decoded route would be a plausible-looking path through the wrong
// streets, which is worse than having no geometry and saying so.
func DecodePolyline(encoded string) []Coordinate {
	if encoded == "" {
		return nil
	}

	points := make([]Coordinate, 0, len(encoded)/4)
	index, latitude, longitude := 0, 0, 0

	for index < len(encoded) {
		latitudeDelta, next, ok := decodeValue(encoded, index)
		if !ok {
			return nil
		}
		longitudeDelta, next, ok := decodeValue(encoded, next)
		if !ok {
			return nil
		}
		index = next

		latitude += latitudeDelta
		longitude += longitudeDelta
		points = append(points, Coordinate{
			Latitude:  float64(latitude) / 1e5,
			Longitude: float64(longitude) / 1e5,
		})
	}
	return points
}

// decodeValue reads one signed value, returning the index after it.
func decodeValue(encoded string, index int) (value, next int, ok bool) {
	result, shift := 0, 0
	for index < len(encoded) {
		chunk := int(encoded[index]) - 63
		index++
		result |= (chunk & 0x1F) << shift
		shift += 5
		if chunk < 0x20 {
			// The low bit is the sign, and the value is inverted when set.
			if result&1 != 0 {
				return ^(result >> 1), index, true
			}
			return result >> 1, index, true
		}
		if shift > 30 {
			// Longer than any real value: the string is not a polyline.
			return 0, index, false
		}
	}
	// Ran off the end mid-value.
	return 0, index, false
}
