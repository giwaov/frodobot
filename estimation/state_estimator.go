package estimation

import (
	"math"
	"sync"
	"time"
)

// StateEstimator implements an Extended Kalman Filter for robot state estimation
type StateEstimator struct {
	mu sync.RWMutex

	// State vector: [x, y, vx, vy, θ, ω]
	state StateVector

	// Covariance matrix (6x6)
	covariance Covariance

	// Coordinate frame for local/global conversions
	frame *CoordinateFrame

	// Process noise (tuning parameters)
	processNoise Covariance

	// Measurement noise
	gpsNoise       float64 // GPS position measurement noise (meters²)
	odomVelNoise   float64 // Odometry velocity noise (m/s)²
	odomOmegaNoise float64 // Odometry angular velocity noise (rad/s)²

	// State
	initialized     bool
	lastUpdateTime  time.Time
	lastGPSTime     time.Time
	currentFixQuality int
}

// NewStateEstimator creates a new state estimator
// Will initialize coordinate frame on first GPS fix
func NewStateEstimator() *StateEstimator {
	se := &StateEstimator{
		state:       StateVector{0, 0, 0, 0, 0, 0},
		covariance:  NewCovariance([6]float64{10.0, 10.0, 1.0, 1.0, 0.5, 0.1}),
		initialized: false,

		// Process noise (tuning parameters)
		// These represent uncertainty in the motion model
		processNoise: NewCovariance([6]float64{
			0.01,  // x position process noise (m²)
			0.01,  // y position process noise (m²)
			0.05,  // vx velocity process noise ((m/s)²)
			0.05,  // vy velocity process noise ((m/s)²)
			0.001, // θ heading process noise (rad²)
			0.01,  // ω angular velocity process noise ((rad/s)²)
		}),

		// Measurement noise
		gpsNoise:       1.0,  // Will be updated based on HPE
		odomVelNoise:   0.1,  // Odometry velocity noise ((m/s)²)
		odomOmegaNoise: 0.05, // Odometry angular velocity noise ((rad/s)²)
	}

	return se
}

// InitializeWithGPS initializes the estimator with the first GPS fix
func (se *StateEstimator) InitializeWithGPS(gps GPSMeasurement) {
	se.mu.Lock()
	defer se.mu.Unlock()

	if se.initialized {
		return // Already initialized
	}

	// Create coordinate frame with origin at first GPS fix
	se.frame = NewCoordinateFrame(gps.Lat, gps.Lon, gps.Alt)

	// Initialize state at origin
	se.state = StateVector{0, 0, 0, 0, 0, 0}

	// Initialize covariance based on GPS accuracy
	gpsVar := gps.HPE * gps.HPE
	if gpsVar < 0.01 {
		gpsVar = 0.01 // Minimum 10cm uncertainty
	}
	se.covariance = NewCovariance([6]float64{
		gpsVar, // x
		gpsVar, // y
		1.0,    // vx
		1.0,    // vy
		0.5,    // θ
		0.1,    // ω
	})

	se.initialized = true
	se.lastUpdateTime = gps.Timestamp
	se.lastGPSTime = gps.Timestamp
	se.currentFixQuality = gps.FixQuality
}

// PredictWithOdometry performs EKF prediction step using odometry
func (se *StateEstimator) PredictWithOdometry(odom OdometryMeasurement, heading float64) {
	se.mu.Lock()
	defer se.mu.Unlock()

	if !se.initialized {
		return
	}

	// Calculate time step
	dt := odom.Timestamp.Sub(se.lastUpdateTime).Seconds()
	if dt <= 0 || dt > 1.0 {
		// Skip invalid time steps
		se.lastUpdateTime = odom.Timestamp
		return
	}

	// Current state
	x := se.state[0]
	y := se.state[1]
	vx := se.state[2]
	vy := se.state[3]
	theta := se.state[4]
	_ = se.state[5] // omega - not used since we use AHRS heading directly

	// Use AHRS heading instead of integrating omega (more accurate)
	theta = heading

	// Predict new state using motion model
	// x_{k+1} = x_k + vx * dt
	// y_{k+1} = y_k + vy * dt
	// vx_{k+1} = v * cos(θ)  (from odometry)
	// vy_{k+1} = v * sin(θ)  (from odometry)
	// θ_{k+1} = θ (from AHRS)
	// ω_{k+1} = ω_measured (from odometry)

	// Convert odometry velocity to local frame velocities
	vx_new := odom.LinearVel * math.Cos(theta)
	vy_new := odom.LinearVel * math.Sin(theta)

	// Update state
	se.state[0] = x + vx*dt
	se.state[1] = y + vy*dt
	se.state[2] = vx_new
	se.state[3] = vy_new
	se.state[4] = theta
	se.state[5] = odom.AngularVel

	// Compute Jacobian of motion model: F
	// F is the derivative of the motion model with respect to state
	F := [6][6]float64{
		{1, 0, dt, 0, 0, 0},                             // dx/d[x,y,vx,vy,θ,ω]
		{0, 1, 0, dt, 0, 0},                             // dy/d[x,y,vx,vy,θ,ω]
		{0, 0, 0, 0, -odom.LinearVel * math.Sin(theta), 0}, // dvx/d[x,y,vx,vy,θ,ω]
		{0, 0, 0, 0, odom.LinearVel * math.Cos(theta), 0},  // dvy/d[x,y,vx,vy,θ,ω]
		{0, 0, 0, 0, 1, 0},                              // dθ/d[x,y,vx,vy,θ,ω]
		{0, 0, 0, 0, 0, 0},                              // dω/d[x,y,vx,vy,θ,ω] (direct measurement)
	}

	// Update covariance: P = F * P * F^T + Q
	// First compute F * P
	var FP [6][6]float64
	for i := 0; i < 6; i++ {
		for j := 0; j < 6; j++ {
			sum := 0.0
			for k := 0; k < 6; k++ {
				sum += F[i][k] * se.covariance[k][j]
			}
			FP[i][j] = sum
		}
	}

	// Then compute F * P * F^T
	var FPFT [6][6]float64
	for i := 0; i < 6; i++ {
		for j := 0; j < 6; j++ {
			sum := 0.0
			for k := 0; k < 6; k++ {
				sum += FP[i][k] * F[j][k] // F^T means we swap indices
			}
			FPFT[i][j] = sum
		}
	}

	// Add process noise: P = F*P*F^T + Q
	for i := 0; i < 6; i++ {
		for j := 0; j < 6; j++ {
			se.covariance[i][j] = FPFT[i][j] + se.processNoise[i][j]*dt
		}
	}

	se.lastUpdateTime = odom.Timestamp
}

// CorrectWithGPS performs EKF correction/update step using GPS measurements
func (se *StateEstimator) CorrectWithGPS(gps GPSMeasurement) {
	se.mu.Lock()
	defer se.mu.Unlock()

	if !se.initialized {
		return
	}

	// Convert GPS to local coordinates
	x_gps, y_gps, _ := se.frame.GlobalToLocal(gps.Lat, gps.Lon, gps.Alt)

	// Measurement vector: z = [x_gps, y_gps]
	z := [2]float64{x_gps, y_gps}

	// Predicted measurement: h(x) = [x, y]
	h := [2]float64{se.state[0], se.state[1]}

	// Innovation (measurement residual): y = z - h(x)
	innovation := [2]float64{z[0] - h[0], z[1] - h[1]}

	// Measurement Jacobian: H = dh/dx
	// Since h is just [x, y], H is simple:
	H := [2][6]float64{
		{1, 0, 0, 0, 0, 0}, // dx_measured/d[x,y,vx,vy,θ,ω]
		{0, 1, 0, 0, 0, 0}, // dy_measured/d[x,y,vx,vy,θ,ω]
	}

	// Measurement noise covariance: R
	// Use HPE as measurement uncertainty
	gpsVar := gps.HPE * gps.HPE
	if gpsVar < 0.01 {
		gpsVar = 0.01 // Minimum 10cm
	}
	R := [2][2]float64{
		{gpsVar, 0},
		{0, gpsVar},
	}

	// Innovation covariance: S = H * P * H^T + R
	// First compute H * P
	var HP [2][6]float64
	for i := 0; i < 2; i++ {
		for j := 0; j < 6; j++ {
			sum := 0.0
			for k := 0; k < 6; k++ {
				sum += H[i][k] * se.covariance[k][j]
			}
			HP[i][j] = sum
		}
	}

	// Then compute H * P * H^T
	var HPHT [2][2]float64
	for i := 0; i < 2; i++ {
		for j := 0; j < 2; j++ {
			sum := 0.0
			for k := 0; k < 6; k++ {
				sum += HP[i][k] * H[j][k]
			}
			HPHT[i][j] = sum
		}
	}

	// Innovation covariance S = H*P*H^T + R
	S := [2][2]float64{
		{HPHT[0][0] + R[0][0], HPHT[0][1] + R[0][1]},
		{HPHT[1][0] + R[1][0], HPHT[1][1] + R[1][1]},
	}

	// Compute Kalman gain: K = P * H^T * S^(-1)
	// First invert S (2x2 matrix inversion)
	det := S[0][0]*S[1][1] - S[0][1]*S[1][0]
	if math.Abs(det) < 1e-10 {
		// Matrix is singular, skip update
		return
	}

	Sinv := [2][2]float64{
		{S[1][1] / det, -S[0][1] / det},
		{-S[1][0] / det, S[0][0] / det},
	}

	// Compute P * H^T
	var PHT [6][2]float64
	for i := 0; i < 6; i++ {
		for j := 0; j < 2; j++ {
			sum := 0.0
			for k := 0; k < 6; k++ {
				sum += se.covariance[i][k] * H[j][k]
			}
			PHT[i][j] = sum
		}
	}

	// Kalman gain: K = P*H^T * S^(-1)
	var K [6][2]float64
	for i := 0; i < 6; i++ {
		for j := 0; j < 2; j++ {
			sum := 0.0
			for k := 0; k < 2; k++ {
				sum += PHT[i][k] * Sinv[k][j]
			}
			K[i][j] = sum
		}
	}

	// Update state: x = x + K * innovation
	for i := 0; i < 6; i++ {
		correction := K[i][0]*innovation[0] + K[i][1]*innovation[1]
		se.state[i] += correction
	}

	// Update covariance: P = (I - K*H) * P
	// Compute K*H
	var KH [6][6]float64
	for i := 0; i < 6; i++ {
		for j := 0; j < 6; j++ {
			sum := 0.0
			for k := 0; k < 2; k++ {
				sum += K[i][k] * H[k][j]
			}
			KH[i][j] = sum
		}
	}

	// Compute (I - K*H)
	var IKH [6][6]float64
	for i := 0; i < 6; i++ {
		for j := 0; j < 6; j++ {
			if i == j {
				IKH[i][j] = 1.0 - KH[i][j]
			} else {
				IKH[i][j] = -KH[i][j]
			}
		}
	}

	// Compute (I - K*H) * P
	var newCov [6][6]float64
	for i := 0; i < 6; i++ {
		for j := 0; j < 6; j++ {
			sum := 0.0
			for k := 0; k < 6; k++ {
				sum += IKH[i][k] * se.covariance[k][j]
			}
			newCov[i][j] = sum
		}
	}

	se.covariance = newCov
	se.lastGPSTime = gps.Timestamp
	se.currentFixQuality = gps.FixQuality
}

// GetState returns the current estimated state
func (se *StateEstimator) GetState() State {
	se.mu.RLock()
	defer se.mu.RUnlock()

	if !se.initialized {
		return State{
			Timestamp:      time.Now(),
			PositionStdDev: 999.0,
		}
	}

	// Convert local position back to global coordinates
	lat, lon, alt := se.frame.LocalToGlobal(se.state[0], se.state[1], 0)

	// Compute position standard deviation from covariance
	posVar := se.covariance.GetPositionVariance()
	posStdDev := math.Sqrt(posVar)

	return State{
		X:              se.state[0],
		Y:              se.state[1],
		Vx:             se.state[2],
		Vy:             se.state[3],
		Theta:          se.state[4],
		Omega:          se.state[5],
		Lat:            lat,
		Lon:            lon,
		Alt:            alt,
		Timestamp:      time.Now(),
		GpsLastUpdate:  se.lastGPSTime,
		GpsFixQuality:  se.currentFixQuality,
		PositionStdDev: posStdDev,
	}
}

// IsInitialized returns whether the estimator has been initialized with GPS
func (se *StateEstimator) IsInitialized() bool {
	se.mu.RLock()
	defer se.mu.RUnlock()
	return se.initialized
}

// Reset resets the estimator state
func (se *StateEstimator) Reset() {
	se.mu.Lock()
	defer se.mu.Unlock()

	se.state = StateVector{0, 0, 0, 0, 0, 0}
	se.covariance = NewCovariance([6]float64{10.0, 10.0, 1.0, 1.0, 0.5, 0.1})
	se.initialized = false
	se.frame = nil
}
