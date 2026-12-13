package domain

import "math"

// Coordinate is a point on the map, expressed without any dependency on a map
// provider. Two plain float64s, exactly as on iOS and Android — which is what
// lets the same domain code run here, in a test, or behind any map SDK.
type Coordinate struct {
	Latitude  float64
	Longitude float64
}

// MountHope is the neighbourhood this build centres on, in Hamilton, Ontario.
var MountHope = Coordinate{Latitude: 43.1566, Longitude: -79.9242}

// DistanceTo is a rough great-circle distance in metres. Good enough for
// "is this nearby?", which is the only question asked of it.
func (c Coordinate) DistanceTo(other Coordinate) float64 {
	const earthRadius = 6_371_000.0
	dLat := (other.Latitude - c.Latitude) * math.Pi / 180
	dLon := (other.Longitude - c.Longitude) * math.Pi / 180
	a := math.Sin(dLat/2)*math.Sin(dLat/2) +
		math.Cos(c.Latitude*math.Pi/180)*math.Cos(other.Latitude*math.Pi/180)*
			math.Sin(dLon/2)*math.Sin(dLon/2)
	return earthRadius * 2 * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))
}
