package estimation

import (
	"time"
)

// State represents the robot's estimated state
type State struct {
	// Local position (meters from origin)
	X  float64 // East position in meters
	Y  float64 // North position in meters
	Vx float64 // East velocity in m/s
	Vy float64 // North velocity in m/s

	// Orientation
	Theta float64 // Heading in radians (0 = East, counterclockwise)
	Omega float64 // Angular velocity in rad/s

	// Global position (WGS84)
	Lat float64 // Latitude in degrees
	Lon float64 // Longitude in degrees
	Alt float64 // Altitude in meters

	// Metadata
	Timestamp      time.Time
	GpsLastUpdate  time.Time
	GpsFixQuality  int     // GPS fix quality (0-9)
	PositionStdDev float64 // Position standard deviation in meters
}

// StateVector is a 6x1 vector [x, y, vx, vy, θ, ω]
type StateVector [6]float64

// Covariance is a 6x6 covariance matrix
type Covariance [6][6]float64

// OdometryMeasurement represents wheel odometry data
type OdometryMeasurement struct {
	LinearVel  float64   // Linear velocity in m/s
	AngularVel float64   // Angular velocity in rad/s
	Timestamp  time.Time
}

// GPSMeasurement represents GPS position data
type GPSMeasurement struct {
	Lat       float64   // Latitude in degrees
	Lon       float64   // Longitude in degrees
	Alt       float64   // Altitude in meters
	HPE       float64   // Horizontal Position Error in meters (uncertainty)
	FixQuality int      // GPS fix quality (0-9)
	Timestamp time.Time
}

// IMUMeasurement represents IMU data (for future use)
type IMUMeasurement struct {
	Ax        float64   // Acceleration X in m/s²
	Ay        float64   // Acceleration Y in m/s²
	Yaw       float64   // Yaw angle in radians
	Timestamp time.Time
}

// Matrix operations helpers

// NewCovariance creates a new covariance matrix with diagonal values
func NewCovariance(diag [6]float64) Covariance {
	var c Covariance
	for i := 0; i < 6; i++ {
		c[i][i] = diag[i]
	}
	return c
}

// Add adds two covariance matrices
func (c *Covariance) Add(other Covariance) {
	for i := 0; i < 6; i++ {
		for j := 0; j < 6; j++ {
			c[i][j] += other[i][j]
		}
	}
}

// Scale multiplies covariance matrix by a scalar
func (c *Covariance) Scale(s float64) {
	for i := 0; i < 6; i++ {
		for j := 0; j < 6; j++ {
			c[i][j] *= s
		}
	}
}

// GetPositionVariance returns the position uncertainty (average of x, y variances)
func (c *Covariance) GetPositionVariance() float64 {
	return (c[0][0] + c[1][1]) / 2.0
}
