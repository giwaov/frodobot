package main

import (
	"math"
	"sync"
)

// Madgwick AHRS filter for sensor fusion
// Combines accelerometer, gyroscope, and magnetometer data to estimate orientation
type MadgwickFilter struct {
	q0, q1, q2, q3 float64 // Quaternion elements
	beta           float64 // Filter gain
	sampleFreq     float64 // Sample frequency in Hz
	mutex          sync.RWMutex
}

// NewMadgwickFilter creates a new filter instance
func NewMadgwickFilter(sampleFreq, beta float64) *MadgwickFilter {
	return &MadgwickFilter{
		q0:         1.0, // Initialize to no rotation
		q1:         0.0,
		q2:         0.0,
		q3:         0.0,
		beta:       beta,      // Typical value: 0.1 to 0.6
		sampleFreq: sampleFreq, // Hz
	}
}

// Update filter with new sensor readings (9-DOF: gyro + accel + mag)
// gx, gy, gz: gyroscope in rad/s
// ax, ay, az: accelerometer in g
// mx, my, mz: magnetometer in arbitrary units (will be normalized)
func (f *MadgwickFilter) Update(gx, gy, gz, ax, ay, az, mx, my, mz float64) {
	f.mutex.Lock()
	defer f.mutex.Unlock()

	q0, q1, q2, q3 := f.q0, f.q1, f.q2, f.q3
	recipNorm := 0.0
	s0, s1, s2, s3 := 0.0, 0.0, 0.0, 0.0
	qDot1, qDot2, qDot3, qDot4 := 0.0, 0.0, 0.0, 0.0
	hx, hy := 0.0, 0.0
	_2q0mx, _2q0my, _2q0mz, _2q1mx := 0.0, 0.0, 0.0, 0.0
	_2bx, _2bz := 0.0, 0.0
	_4bx, _4bz := 0.0, 0.0
	_2q0, _2q1, _2q2, _2q3, _2q0q2, _2q2q3, q0q0, q0q1, q0q2, q0q3, q1q1, q1q2, q1q3, q2q2, q2q3, q3q3 := 0.0, 0.0, 0.0, 0.0, 0.0, 0.0, 0.0, 0.0, 0.0, 0.0, 0.0, 0.0, 0.0, 0.0, 0.0, 0.0

	// Use 9-DOF algorithm if magnetometer data is valid
	if !((mx == 0.0) && (my == 0.0) && (mz == 0.0)) {
		// Normalize accelerometer
		recipNorm = invSqrt(ax*ax + ay*ay + az*az)
		ax *= recipNorm
		ay *= recipNorm
		az *= recipNorm

		// Normalize magnetometer
		recipNorm = invSqrt(mx*mx + my*my + mz*mz)
		mx *= recipNorm
		my *= recipNorm
		mz *= recipNorm

		// Auxiliary variables
		_2q0mx = 2.0 * q0 * mx
		_2q0my = 2.0 * q0 * my
		_2q0mz = 2.0 * q0 * mz
		_2q1mx = 2.0 * q1 * mx
		_2q0 = 2.0 * q0
		_2q1 = 2.0 * q1
		_2q2 = 2.0 * q2
		_2q3 = 2.0 * q3
		_2q0q2 = 2.0 * q0 * q2
		_2q2q3 = 2.0 * q2 * q3
		q0q0 = q0 * q0
		q0q1 = q0 * q1
		q0q2 = q0 * q2
		q0q3 = q0 * q3
		q1q1 = q1 * q1
		q1q2 = q1 * q2
		q1q3 = q1 * q3
		q2q2 = q2 * q2
		q2q3 = q2 * q3
		q3q3 = q3 * q3

		// Reference direction of Earth's magnetic field
		hx = mx*_2q0*_2q0 + _2q0my*q1 + _2q0mz*q2 + mx*q1q1 + _2q1*my*q2 + _2q1*mz*q3 - mx*q2q2 - mx*q3q3
		hy = _2q0mx*q1 + my*_2q0*_2q0 - _2q0mz*q3 + _2q1mx*q2 - my*q1q1 + my*q2q2 + _2q2*mz*q3 - my*q3q3
		_2bx = math.Sqrt(hx*hx + hy*hy)
		_2bz = -_2q0mx*q2 + _2q0my*q3 + mz*_2q0*_2q0 + _2q1mx*q3 - mz*q1q1 + _2q2*my*q3 - mz*q2q2 + mz*q3q3
		_4bx = 2.0 * _2bx
		_4bz = 2.0 * _2bz

		// Gradient descent algorithm corrective step
		s0 = -_2q2*(2.0*q1q3-_2q0q2-ax) + _2q1*(2.0*q0q1+_2q2q3-ay) - _2bz*q2*(_2bx*(0.5-q2q2-q3q3)+_2bz*(q1q3-q0q2)-mx) + (-_2bx*q3+_2bz*q1)*(_2bx*(q1q2-q0q3)+_2bz*(q0q1+q2q3)-my) + _2bx*q2*(_2bx*(q0q2+q1q3)+_2bz*(0.5-q1q1-q2q2)-mz)
		s1 = _2q3*(2.0*q1q3-_2q0q2-ax) + _2q0*(2.0*q0q1+_2q2q3-ay) - 4.0*q1*(1.0-2.0*q1q1-2.0*q2q2-az) + _2bz*q3*(_2bx*(0.5-q2q2-q3q3)+_2bz*(q1q3-q0q2)-mx) + (_2bx*q2+_2bz*q0)*(_2bx*(q1q2-q0q3)+_2bz*(q0q1+q2q3)-my) + (_2bx*q3-_4bz*q1)*(_2bx*(q0q2+q1q3)+_2bz*(0.5-q1q1-q2q2)-mz)
		s2 = -_2q0*(2.0*q1q3-_2q0q2-ax) + _2q3*(2.0*q0q1+_2q2q3-ay) - 4.0*q2*(1.0-2.0*q1q1-2.0*q2q2-az) + (-_4bx*q2-_2bz*q0)*(_2bx*(0.5-q2q2-q3q3)+_2bz*(q1q3-q0q2)-mx) + (_2bx*q1+_2bz*q3)*(_2bx*(q1q2-q0q3)+_2bz*(q0q1+q2q3)-my) + (_2bx*q0-_4bz*q2)*(_2bx*(q0q2+q1q3)+_2bz*(0.5-q1q1-q2q2)-mz)
		s3 = _2q1*(2.0*q1q3-_2q0q2-ax) + _2q2*(2.0*q0q1+_2q2q3-ay) + (-_4bx*q3+_2bz*q1)*(_2bx*(0.5-q2q2-q3q3)+_2bz*(q1q3-q0q2)-mx) + (-_2bx*q0+_2bz*q2)*(_2bx*(q1q2-q0q3)+_2bz*(q0q1+q2q3)-my) + _2bx*q1*(_2bx*(q0q2+q1q3)+_2bz*(0.5-q1q1-q2q2)-mz)

		recipNorm = invSqrt(s0*s0 + s1*s1 + s2*s2 + s3*s3)
		s0 *= recipNorm
		s1 *= recipNorm
		s2 *= recipNorm
		s3 *= recipNorm

		// Apply feedback step
		qDot1 = 0.5*(-q1*gx-q2*gy-q3*gz) - f.beta*s0
		qDot2 = 0.5*(q0*gx+q2*gz-q3*gy) - f.beta*s1
		qDot3 = 0.5*(q0*gy-q1*gz+q3*gx) - f.beta*s2
		qDot4 = 0.5*(q0*gz+q1*gy-q2*gx) - f.beta*s3
	} else {
		// 6-DOF algorithm (accel + gyro only)
		// Normalize accelerometer
		recipNorm = invSqrt(ax*ax + ay*ay + az*az)
		ax *= recipNorm
		ay *= recipNorm
		az *= recipNorm

		// Auxiliary variables
		_2q0 = 2.0 * q0
		_2q1 = 2.0 * q1
		_2q2 = 2.0 * q2
		_2q3 = 2.0 * q3
		_4q0 := 4.0 * q0
		_4q1 := 4.0 * q1
		_4q2 := 4.0 * q2
		_8q1 := 8.0 * q1
		_8q2 := 8.0 * q2
		q0q0 = q0 * q0
		q1q1 = q1 * q1
		q2q2 = q2 * q2
		q3q3 = q3 * q3

		// Gradient descent algorithm corrective step
		s0 = _4q0*q2q2 + _2q2*ax + _4q0*q1q1 - _2q1*ay
		s1 = _4q1*q3q3 - _2q3*ax + 4.0*q0q0*q1 - _2q0*ay - _4q1 + _8q1*q1q1 + _8q1*q2q2 + _4q1*az
		s2 = 4.0*q0q0*q2 + _2q0*ax + _4q2*q3q3 - _2q3*ay - _4q2 + _8q2*q1q1 + _8q2*q2q2 + _4q2*az
		s3 = 4.0*q1q1*q3 - _2q1*ax + 4.0*q2q2*q3 - _2q2*ay

		recipNorm = invSqrt(s0*s0 + s1*s1 + s2*s2 + s3*s3)
		s0 *= recipNorm
		s1 *= recipNorm
		s2 *= recipNorm
		s3 *= recipNorm

		// Apply feedback step
		qDot1 = 0.5*(-q1*gx-q2*gy-q3*gz) - f.beta*s0
		qDot2 = 0.5*(q0*gx+q2*gz-q3*gy) - f.beta*s1
		qDot3 = 0.5*(q0*gy-q1*gz+q3*gx) - f.beta*s2
		qDot4 = 0.5*(q0*gz+q1*gy-q2*gx) - f.beta*s3
	}

	// Integrate rate of change to yield quaternion
	q0 += qDot1 * (1.0 / f.sampleFreq)
	q1 += qDot2 * (1.0 / f.sampleFreq)
	q2 += qDot3 * (1.0 / f.sampleFreq)
	q3 += qDot4 * (1.0 / f.sampleFreq)

	// Normalize quaternion
	recipNorm = invSqrt(q0*q0 + q1*q1 + q2*q2 + q3*q3)
	f.q0 = q0 * recipNorm
	f.q1 = q1 * recipNorm
	f.q2 = q2 * recipNorm
	f.q3 = q3 * recipNorm
}

// GetEulerAngles returns roll, pitch, yaw in degrees
func (f *MadgwickFilter) GetEulerAngles() (roll, pitch, yaw float64) {
	f.mutex.RLock()
	defer f.mutex.RUnlock()

	q0, q1, q2, q3 := f.q0, f.q1, f.q2, f.q3

	// Roll (x-axis rotation)
	sinr_cosp := 2.0 * (q0*q1 + q2*q3)
	cosr_cosp := 1.0 - 2.0*(q1*q1+q2*q2)
	roll = math.Atan2(sinr_cosp, cosr_cosp)

	// Pitch (y-axis rotation)
	sinp := 2.0 * (q0*q2 - q3*q1)
	if math.Abs(sinp) >= 1 {
		pitch = math.Copysign(math.Pi/2, sinp) // Use 90 degrees if out of range
	} else {
		pitch = math.Asin(sinp)
	}

	// Yaw (z-axis rotation)
	siny_cosp := 2.0 * (q0*q3 + q1*q2)
	cosy_cosp := 1.0 - 2.0*(q2*q2+q3*q3)
	yaw = math.Atan2(siny_cosp, cosy_cosp)

	// Convert to degrees
	roll = roll * 180.0 / math.Pi
	pitch = pitch * 180.0 / math.Pi
	yaw = yaw * 180.0 / math.Pi

	return roll, pitch, yaw
}

// GetQuaternion returns the current quaternion
func (f *MadgwickFilter) GetQuaternion() (q0, q1, q2, q3 float64) {
	f.mutex.RLock()
	defer f.mutex.RUnlock()
	return f.q0, f.q1, f.q2, f.q3
}

// Fast inverse square root
func invSqrt(x float64) float64 {
	if x <= 0 {
		return 0
	}
	return 1.0 / math.Sqrt(x)
}
