package control

import (
	"math"
	"sync"
	"time"
)

// WheelOdometry estimates robot position from wheel encoder measurements
type WheelOdometry struct {
	mu sync.RWMutex

	// Robot pose (position and orientation)
	X     float64 // X position in meters
	Y     float64 // Y position in meters
	Theta float64 // Heading in radians

	// Velocities
	LinearVel  float64 // Linear velocity in m/s
	AngularVel float64 // Angular velocity in rad/s

	// Robot parameters
	WheelRadius float64 // Wheel radius in meters
	Wheelbase   float64 // Distance between left and right wheels in meters
	GearRatio   float64 // Motor gear ratio (90:1)

	// Timing
	LastUpdateTime time.Time
	Initialized    bool
}

// OdometryData contains the odometry state for publishing
type OdometryData struct {
	X          float64   `json:"x"`           // X position in meters
	Y          float64   `json:"y"`           // Y position in meters
	Theta      float64   `json:"theta"`       // Heading in radians
	ThetaDeg   float64   `json:"theta_deg"`   // Heading in degrees
	LinearVel  float64   `json:"linear_vel"`  // Linear velocity in m/s
	AngularVel float64   `json:"angular_vel"` // Angular velocity in rad/s
	Timestamp  time.Time `json:"timestamp"`   // Update timestamp
}

// NewWheelOdometry creates a new wheel odometry estimator
func NewWheelOdometry(wheelRadius, wheelbase float64) *WheelOdometry {
	return &WheelOdometry{
		X:           0.0,
		Y:           0.0,
		Theta:       0.0,
		LinearVel:   0.0,
		AngularVel:  0.0,
		WheelRadius: wheelRadius,
		Wheelbase:   wheelbase,
		GearRatio:   90.0, // 90:1 gear reduction
		Initialized: false,
	}
}

// Update processes new sensor data and updates the odometry estimate
// rpmFL, rpmFR: motor shaft RPM for front left and front right motors
func (wo *WheelOdometry) Update(rpmFL, rpmFR float64) {
	wo.mu.Lock()
	defer wo.mu.Unlock()

	currentTime := time.Now()

	// Initialize on first update
	if !wo.Initialized {
		wo.LastUpdateTime = currentTime
		wo.Initialized = true
		return
	}

	// Calculate time delta
	dt := currentTime.Sub(wo.LastUpdateTime).Seconds()
	if dt <= 0 || dt > 1.0 { // Skip if dt is invalid or too large (> 1 second)
		wo.LastUpdateTime = currentTime
		return
	}

	// Convert motor RPM to wheel RPM (divide by gear ratio)
	wheelRPM_Left := rpmFL / wo.GearRatio
	wheelRPM_Right := rpmFR / wo.GearRatio

	// Convert wheel RPM to linear velocity (m/s)
	// v = (2 * pi * r * RPM) / 60
	vLeft := (2.0 * math.Pi * wo.WheelRadius * wheelRPM_Left) / 60.0
	vRight := (2.0 * math.Pi * wo.WheelRadius * wheelRPM_Right) / 60.0

	// Differential drive kinematics
	// Linear velocity: average of left and right wheel velocities
	wo.LinearVel = (vLeft + vRight) / 2.0

	// Angular velocity: difference in wheel velocities divided by wheelbase
	wo.AngularVel = (vRight - vLeft) / wo.Wheelbase

	// Update pose using simple Euler integration
	// For small time steps, this is a reasonable approximation
	if math.Abs(wo.AngularVel) < 1e-6 {
		// Moving straight - no rotation
		wo.X += wo.LinearVel * math.Cos(wo.Theta) * dt
		wo.Y += wo.LinearVel * math.Sin(wo.Theta) * dt
	} else {
		// Moving with rotation - use arc motion model
		// Calculate instantaneous center of curvature (ICC)
		R := wo.LinearVel / wo.AngularVel // Radius of curvature

		// Update heading first
		dTheta := wo.AngularVel * dt
		wo.Theta += dTheta

		// Update position using arc motion
		wo.X += R * (math.Sin(wo.Theta) - math.Sin(wo.Theta-dTheta))
		wo.Y += R * (-math.Cos(wo.Theta) + math.Cos(wo.Theta-dTheta))
	}

	// Normalize theta to [-pi, pi]
	wo.Theta = normalizeAngle(wo.Theta)

	wo.LastUpdateTime = currentTime
}

// GetOdometry returns the current odometry data
func (wo *WheelOdometry) GetOdometry() OdometryData {
	wo.mu.RLock()
	defer wo.mu.RUnlock()

	return OdometryData{
		X:          wo.X,
		Y:          wo.Y,
		Theta:      wo.Theta,
		ThetaDeg:   wo.Theta * 180.0 / math.Pi,
		LinearVel:  wo.LinearVel,
		AngularVel: wo.AngularVel,
		Timestamp:  time.Now(),
	}
}

// Reset resets the odometry to the origin
func (wo *WheelOdometry) Reset() {
	wo.mu.Lock()
	defer wo.mu.Unlock()

	wo.X = 0.0
	wo.Y = 0.0
	wo.Theta = 0.0
	wo.LinearVel = 0.0
	wo.AngularVel = 0.0
	wo.Initialized = false
}

// SetPose allows manual override of the current pose (e.g., from GPS)
func (wo *WheelOdometry) SetPose(x, y, theta float64) {
	wo.mu.Lock()
	defer wo.mu.Unlock()

	wo.X = x
	wo.Y = y
	wo.Theta = normalizeAngle(theta)
}

// normalizeAngle normalizes an angle to the range [-pi, pi]
func normalizeAngle(angle float64) float64 {
	for angle > math.Pi {
		angle -= 2.0 * math.Pi
	}
	for angle < -math.Pi {
		angle += 2.0 * math.Pi
	}
	return angle
}
