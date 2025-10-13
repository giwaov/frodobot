package estimation

import (
	"math"
)

const (
	// Earth radius in meters (WGS84 semi-major axis)
	EarthRadius = 6378137.0

	// Flattening factor for WGS84
	Flattening = 1.0 / 298.257223563
)

// CoordinateFrame handles conversions between local and global coordinates
type CoordinateFrame struct {
	// Origin in global coordinates
	OriginLat float64 // degrees
	OriginLon float64 // degrees
	OriginAlt float64 // meters

	// Cached values for efficiency
	cosLat0   float64 // cos(lat0) for longitude scaling
	radiusLat float64 // radius of curvature in meridian
	radiusLon float64 // radius of curvature in prime vertical
}

// NewCoordinateFrame creates a new coordinate frame with origin at given GPS coordinates
func NewCoordinateFrame(lat0, lon0, alt0 float64) *CoordinateFrame {
	cf := &CoordinateFrame{
		OriginLat: lat0,
		OriginLon: lon0,
		OriginAlt: alt0,
	}

	// Pre-compute values for coordinate transforms
	lat0Rad := lat0 * math.Pi / 180.0
	cf.cosLat0 = math.Cos(lat0Rad)

	// Compute radius of curvature for more accurate transformations
	// These account for Earth's ellipsoidal shape
	sinLat := math.Sin(lat0Rad)
	e2 := 2*Flattening - Flattening*Flattening // eccentricity squared
	N := EarthRadius / math.Sqrt(1-e2*sinLat*sinLat) // prime vertical radius
	M := N * (1 - e2) / (1 - e2*sinLat*sinLat)        // meridian radius

	cf.radiusLat = M
	cf.radiusLon = N * cf.cosLat0

	return cf
}

// GlobalToLocal converts global GPS coordinates (lat, lon, alt) to local NED coordinates (x, y, z)
// Returns: x (East in meters), y (North in meters), z (Down in meters, typically negative for above origin)
func (cf *CoordinateFrame) GlobalToLocal(lat, lon, alt float64) (x, y, z float64) {
	// Convert degrees to radians
	latRad := lat * math.Pi / 180.0
	lonRad := lon * math.Pi / 180.0
	lat0Rad := cf.OriginLat * math.Pi / 180.0
	lon0Rad := cf.OriginLon * math.Pi / 180.0

	// Compute differences
	dLat := latRad - lat0Rad
	dLon := lonRad - lon0Rad

	// For small distances, use local tangent plane approximation
	// This is valid for distances < ~100km from origin
	y = dLat * cf.radiusLat  // North
	x = dLon * cf.radiusLon  // East
	z = -(alt - cf.OriginAlt) // Down (negative altitude difference)

	return x, y, z
}

// LocalToGlobal converts local NED coordinates (x, y, z) to global GPS coordinates (lat, lon, alt)
// Input: x (East in meters), y (North in meters), z (Down in meters)
// Returns: lat (degrees), lon (degrees), alt (meters)
func (cf *CoordinateFrame) LocalToGlobal(x, y, z float64) (lat, lon, alt float64) {
	// Inverse of GlobalToLocal
	dLat := y / cf.radiusLat
	dLon := x / cf.radiusLon

	// Convert to radians, add to origin, convert back to degrees
	lat0Rad := cf.OriginLat * math.Pi / 180.0
	lon0Rad := cf.OriginLon * math.Pi / 180.0

	lat = (lat0Rad + dLat) * 180.0 / math.Pi
	lon = (lon0Rad + dLon) * 180.0 / math.Pi
	alt = cf.OriginAlt - z // Down is negative altitude

	return lat, lon, alt
}

// Distance computes the distance between two GPS coordinates in meters
func Distance(lat1, lon1, lat2, lon2 float64) float64 {
	// Haversine formula for great circle distance
	lat1Rad := lat1 * math.Pi / 180.0
	lat2Rad := lat2 * math.Pi / 180.0
	dLatRad := (lat2 - lat1) * math.Pi / 180.0
	dLonRad := (lon2 - lon1) * math.Pi / 180.0

	a := math.Sin(dLatRad/2)*math.Sin(dLatRad/2) +
		math.Cos(lat1Rad)*math.Cos(lat2Rad)*
			math.Sin(dLonRad/2)*math.Sin(dLonRad/2)
	c := 2 * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))

	return EarthRadius * c
}

// Bearing computes the initial bearing from point 1 to point 2 in degrees (0-360)
func Bearing(lat1, lon1, lat2, lon2 float64) float64 {
	lat1Rad := lat1 * math.Pi / 180.0
	lat2Rad := lat2 * math.Pi / 180.0
	dLonRad := (lon2 - lon1) * math.Pi / 180.0

	y := math.Sin(dLonRad) * math.Cos(lat2Rad)
	x := math.Cos(lat1Rad)*math.Sin(lat2Rad) -
		math.Sin(lat1Rad)*math.Cos(lat2Rad)*math.Cos(dLonRad)

	bearing := math.Atan2(y, x) * 180.0 / math.Pi

	// Normalize to 0-360
	if bearing < 0 {
		bearing += 360.0
	}

	return bearing
}
