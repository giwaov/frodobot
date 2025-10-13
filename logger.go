package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/vmihailenco/msgpack/v5"
)

const (
	LogDir         = "/data/logs"
	LogVersion     = 1
	MaxRecordsInMemory = 10000 // Flush to disk after this many records
)

// LogHeader is written at the start of each log file
type LogHeader struct {
	Version   int       `msgpack:"v"`
	StartTime time.Time `msgpack:"st"`
	KeyMap    []string  `msgpack:"km"`
}

// LogFooter is written at the end of each log file
type LogFooter struct {
	EndTime     time.Time `msgpack:"et"`
	RecordCount int       `msgpack:"rc"`
}

// LogMetadata contains information about a log file
type LogMetadata struct {
	Filename    string    `json:"filename"`
	StartTime   time.Time `json:"start_time"`
	EndTime     time.Time `json:"end_time,omitempty"`
	RecordCount int       `json:"record_count"`
	SizeBytes   int64     `json:"size_bytes"`
	Active      bool      `json:"active"`
}

// Logger manages recording websocket data to disk
type Logger struct {
	mu            sync.RWMutex
	active        bool
	paused        bool
	file          *os.File
	encoder       *msgpack.Encoder
	keyMap        []string
	recordCount   int
	currentLogFile string
	startTime     time.Time
	stopChan      chan struct{} // Signal to stop logging goroutine
	stoppedChan   chan struct{} // Signal that logging goroutine has stopped
}

// Global logger instance
var (
	dataLogger     *Logger
	dataLoggerOnce sync.Once
)

// GetLogger returns the singleton logger instance
func GetLogger() *Logger {
	dataLoggerOnce.Do(func() {
		dataLogger = &Logger{}
		// Create logs directory if it doesn't exist
		os.MkdirAll(LogDir, 0755)
	})
	return dataLogger
}

// generateKeyMap creates a key map from a SensorData structure
func generateKeyMap() []string {
	// Define the order of keys for encoding sensor data
	// This must match the order used in sensorDataToArray()
	return []string{
		"battery", "voltage", "current", "power", "signal_level", "orientation",
		"roll", "pitch", "yaw", "lamp", "speed", "gps_signal", "avg_snr",
		"latitude", "longitude", "altitude", "satellites", "fix_quality",
		"hdop", "hpe", "gps_heading", "gps_speed", "vibration", "timestamp",
		// Array fields - we'll encode these as nested structures
		"snr_values", "accels", "gyros", "mags", "rpms",
		// Odometry fields (raw dead reckoning)
		"odom_x", "odom_y", "odom_theta", "odom_theta_deg",
		"odom_linear_vel", "odom_angular_vel",
		// State estimation fields (fused sensor data)
		"est_x", "est_y", "est_vx", "est_vy", "est_theta", "est_theta_deg",
		"est_lat", "est_lon", "est_uncertainty", "est_initialized",
		// Network interface stats
		"network",
		// WiFi client status
		"wifi",
		// LTE modem status
		"lte",
	}
}

// sensorDataToArray converts SensorData to an array following keyMap order
func sensorDataToArray(data *SensorData, keyMap []string) []interface{} {
	// Create array in the same order as keyMap
	arr := make([]interface{}, len(keyMap))

	arr[0] = data.Battery
	arr[1] = data.Voltage
	arr[2] = data.Current
	arr[3] = data.Power
	arr[4] = data.SignalLevel
	arr[5] = data.Orientation
	arr[6] = data.Roll
	arr[7] = data.Pitch
	arr[8] = data.Yaw
	arr[9] = data.Lamp
	arr[10] = data.Speed
	arr[11] = data.GPSSignal
	arr[12] = data.AvgSNR
	arr[13] = data.Latitude
	arr[14] = data.Longitude
	arr[15] = data.Altitude
	arr[16] = data.Satellites
	arr[17] = data.FixQuality
	arr[18] = data.HDOP
	arr[19] = data.HPE
	arr[20] = data.GPSHeading
	arr[21] = data.GPSSpeed
	arr[22] = data.Vibration
	arr[23] = data.Timestamp
	arr[24] = data.SNRValues
	arr[25] = data.Accels
	arr[26] = data.Gyros
	arr[27] = data.Mags
	arr[28] = data.RPMs
	arr[29] = data.OdomX
	arr[30] = data.OdomY
	arr[31] = data.OdomTheta
	arr[32] = data.OdomThetaDeg
	arr[33] = data.OdomLinearVel
	arr[34] = data.OdomAngularVel
	arr[35] = data.EstX
	arr[36] = data.EstY
	arr[37] = data.EstVx
	arr[38] = data.EstVy
	arr[39] = data.EstTheta
	arr[40] = data.EstThetaDeg
	arr[41] = data.EstLat
	arr[42] = data.EstLon
	arr[43] = data.EstUncertainty
	arr[44] = data.EstInitialized
	arr[45] = data.Network
	arr[46] = data.WiFi
	arr[47] = data.LTE

	return arr
}

// StartLog begins a new logging session
func (l *Logger) StartLog() error {
	l.mu.Lock()
	defer l.mu.Unlock()

	if l.active {
		return fmt.Errorf("logging already active")
	}

	// Generate filename with timestamp
	timestamp := time.Now().Format("20060102_150405")
	filename := fmt.Sprintf("log_%s.msgpack", timestamp)
	filepath := filepath.Join(LogDir, filename)

	// Open file for writing
	file, err := os.Create(filepath)
	if err != nil {
		return fmt.Errorf("failed to create log file: %v", err)
	}

	// Create msgpack encoder
	encoder := msgpack.NewEncoder(file)

	// Generate key map
	keyMap := generateKeyMap()

	// Write header
	header := LogHeader{
		Version:   LogVersion,
		StartTime: time.Now(),
		KeyMap:    keyMap,
	}
	if err := encoder.Encode(header); err != nil {
		file.Close()
		return fmt.Errorf("failed to write log header: %v", err)
	}

	// Update logger state
	l.file = file
	l.encoder = encoder
	l.keyMap = keyMap
	l.recordCount = 0
	l.currentLogFile = filename
	l.startTime = time.Now()
	l.active = true
	l.paused = false
	l.stopChan = make(chan struct{})
	l.stoppedChan = make(chan struct{})

	// Start independent logging goroutine
	go l.loggingLoop()

	fmt.Printf("[Logger] Started logging to %s at 50 Hz\n", filename)
	return nil
}

// StopLog ends the current logging session
func (l *Logger) StopLog() error {
	l.mu.Lock()

	if !l.active {
		l.mu.Unlock()
		return fmt.Errorf("no active logging session")
	}

	// Signal the logging goroutine to stop
	close(l.stopChan)
	l.mu.Unlock()

	// Wait for goroutine to finish
	<-l.stoppedChan

	// Now lock again to write footer and clean up
	l.mu.Lock()
	defer l.mu.Unlock()

	// Write footer with metadata
	footer := LogFooter{
		EndTime:     time.Now(),
		RecordCount: l.recordCount,
	}
	if err := l.encoder.Encode(footer); err != nil {
		fmt.Printf("[Logger] Warning: failed to write footer: %v\n", err)
	}

	// Close file
	if err := l.file.Close(); err != nil {
		return fmt.Errorf("failed to close log file: %v", err)
	}

	fmt.Printf("[Logger] Stopped logging. Recorded %d samples to %s\n", l.recordCount, l.currentLogFile)

	// Reset state
	l.active = false
	l.paused = false
	l.file = nil
	l.encoder = nil
	l.currentLogFile = ""

	return nil
}

// PauseLog pauses logging without closing the file
func (l *Logger) PauseLog() error {
	l.mu.Lock()
	defer l.mu.Unlock()

	if !l.active {
		return fmt.Errorf("no active logging session")
	}
	if l.paused {
		return fmt.Errorf("logging already paused")
	}

	l.paused = true
	fmt.Printf("[Logger] Logging paused\n")
	return nil
}

// ResumeLog resumes a paused logging session
func (l *Logger) ResumeLog() error {
	l.mu.Lock()
	defer l.mu.Unlock()

	if !l.active {
		return fmt.Errorf("no active logging session")
	}
	if !l.paused {
		return fmt.Errorf("logging not paused")
	}

	l.paused = false
	fmt.Printf("[Logger] Logging resumed\n")
	return nil
}

// loggingLoop runs independently at 50 Hz, recording sensor data
func (l *Logger) loggingLoop() {
	defer close(l.stoppedChan)

	ticker := time.NewTicker(20 * time.Millisecond) // 50 Hz
	defer ticker.Stop()

	for {
		select {
		case <-l.stopChan:
			// Stop signal received
			return

		case <-ticker.C:
			// Check if paused
			l.mu.RLock()
			paused := l.paused
			l.mu.RUnlock()

			if paused {
				continue
			}

			// Get sensor data
			data, err := getSensorData()
			if err != nil {
				// Skip this cycle if data not available yet
				continue
			}

			// Convert sensor data to array
			l.mu.RLock()
			arr := sensorDataToArray(data, l.keyMap)
			l.mu.RUnlock()

			// Encode to msgpack
			l.mu.Lock()
			if err := l.encoder.Encode(arr); err != nil {
				fmt.Printf("[Logger] Failed to encode data: %v\n", err)
				l.mu.Unlock()
				continue
			}

			l.recordCount++

			// Periodic flush to ensure data is written to disk
			if l.recordCount%100 == 0 {
				if err := l.file.Sync(); err != nil {
					fmt.Printf("[Logger] Warning: failed to sync file: %v\n", err)
				}
			}
			l.mu.Unlock()
		}
	}
}

// GetStatus returns the current logging status
func (l *Logger) GetStatus() map[string]interface{} {
	l.mu.RLock()
	defer l.mu.RUnlock()

	status := map[string]interface{}{
		"active":       l.active,
		"paused":       l.paused,
		"record_count": l.recordCount,
	}

	if l.active {
		status["current_file"] = l.currentLogFile
		status["start_time"] = l.startTime
		status["duration_seconds"] = time.Since(l.startTime).Seconds()
	}

	return status
}

// ListLogs returns metadata for all log files
func ListLogs() ([]LogMetadata, error) {
	// Ensure logs directory exists
	if _, err := os.Stat(LogDir); os.IsNotExist(err) {
		return []LogMetadata{}, nil
	}

	// Read directory
	files, err := os.ReadDir(LogDir)
	if err != nil {
		return nil, fmt.Errorf("failed to read logs directory: %v", err)
	}

	logs := []LogMetadata{}
	for _, file := range files {
		if file.IsDir() {
			continue
		}

		// Only include .msgpack files
		if filepath.Ext(file.Name()) != ".msgpack" {
			continue
		}

		info, err := file.Info()
		if err != nil {
			continue
		}

		// Try to read header and footer to get metadata
		metadata := LogMetadata{
			Filename:  file.Name(),
			SizeBytes: info.Size(),
			Active:    false,
		}

		// Attempt to read file metadata
		filePath := filepath.Join(LogDir, file.Name())
		if f, err := os.Open(filePath); err == nil {
			decoder := msgpack.NewDecoder(f)

			// Read header
			var header LogHeader
			if err := decoder.Decode(&header); err == nil {
				metadata.StartTime = header.StartTime
			}

			// Try to read last record (footer)
			// For now, we'll skip this as it requires reading the whole file
			// In production, you might want to store metadata in a separate index file

			f.Close()
		}

		logs = append(logs, metadata)
	}

	return logs, nil
}

// DeleteLog removes a log file
func DeleteLog(filename string) error {
	// Validate filename (prevent directory traversal)
	if filepath.Base(filename) != filename {
		return fmt.Errorf("invalid filename")
	}

	filePath := filepath.Join(LogDir, filename)

	// Check if file exists
	if _, err := os.Stat(filePath); os.IsNotExist(err) {
		return fmt.Errorf("log file not found")
	}

	// Delete file
	if err := os.Remove(filePath); err != nil {
		return fmt.Errorf("failed to delete log: %v", err)
	}

	fmt.Printf("[Logger] Deleted log file: %s\n", filename)
	return nil
}

// GetLogPath returns the full path to a log file (for serving)
func GetLogPath(filename string) (string, error) {
	// Validate filename (prevent directory traversal)
	if filepath.Base(filename) != filename {
		return "", fmt.Errorf("invalid filename")
	}

	filePath := filepath.Join(LogDir, filename)

	// Check if file exists
	if _, err := os.Stat(filePath); os.IsNotExist(err) {
		return "", fmt.Errorf("log file not found")
	}

	return filePath, nil
}
