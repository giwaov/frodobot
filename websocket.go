package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/vmihailenco/msgpack/v5"
)

// marshalMsgpackWithJSONTags marshals data using JSON struct tags instead of Go field names
// This allows msgpack to use lowercase field names like "battery" instead of "Battery"
func marshalMsgpackWithJSONTags(v interface{}) ([]byte, error) {
	var buf bytes.Buffer
	enc := msgpack.NewEncoder(&buf)
	enc.SetCustomStructTag("json") // Use JSON tags instead of msgpack tags

	if err := enc.Encode(v); err != nil {
		return nil, err
	}

	return buf.Bytes(), nil
}

// unmarshalMsgpackWithJSONTags unmarshals data using JSON struct tags instead of Go field names
// This allows msgpack to decode lowercase field names like "type" into Go field "Type"
func unmarshalMsgpackWithJSONTags(data []byte, v interface{}) error {
	dec := msgpack.NewDecoder(bytes.NewReader(data))
	dec.SetCustomStructTag("json") // Use JSON tags instead of msgpack tags

	return dec.Decode(v)
}

// decodeCommandData decodes cmd.Data (interface{}) into a specific struct
// This handles the case where cmd.Data was decoded from msgpack as a map[string]interface{}
func decodeCommandData(data interface{}, target interface{}) error {
	// If data is nil, just return nil (for commands with no data)
	if data == nil {
		return nil
	}

	// Marshal the data back to msgpack bytes
	msgpackBytes, err := msgpack.Marshal(data)
	if err != nil {
		return fmt.Errorf("failed to marshal command data: %v", err)
	}

	// Unmarshal into target struct using JSON tags
	// This ensures lowercase field names in the map match capitalized Go struct fields
	return unmarshalMsgpackWithJSONTags(msgpackBytes, target)
}

// getUERE returns User Equivalent Range Error based on fix quality
// Used to convert HDOP (dimensionless) to horizontal position error in meters
func getUERE(fixQuality int) float64 {
	switch fixQuality {
	case 0: // Invalid
		return 0.0
	case 1: // GPS fix (autonomous)
		return 5.0 // ~5m typical UERE for GPS
	case 2: // DGPS fix
		return 2.0 // ~2m typical UERE for DGPS
	case 4: // RTK Fixed
		return 0.02 // ~2cm typical UERE for RTK fixed
	case 5: // RTK Float
		return 0.3 // ~30cm typical UERE for RTK float
	default:
		return 5.0 // Default to GPS UERE
	}
}

// Get current sensor data (shared between HTTP and WebSocket)
func getSensorData() (*SensorData, error) {
	// Get latest telemetry from hardware
	telemMutex.RLock()
	telem := latestTelemetry
	telemMutex.RUnlock()

	if telem == nil {
		// Wait briefly for first telemetry packet
		time.Sleep(50 * time.Millisecond)
		telemMutex.RLock()
		telem = latestTelemetry
		telemMutex.RUnlock()

		if telem == nil {
			return nil, fmt.Errorf("no telemetry data available yet")
		}
	}

	// Get GPS data
	gpsMutex.RLock()
	gps := currentGPS
	gpsMutex.RUnlock()

	// Convert UCP telemetry to SDK format
	ax, ay, az := telem.GetAccelG()
	gx, gy, gz := telem.GetGyroDPS()
	mx, my, mz := telem.GetMagUT()

	// Get orientation from AHRS filter (calculates heading from raw magnetometer)
	roll, pitch, yaw := ahrsFilter.GetEulerAngles()

	// Use our AHRS-calculated heading instead of STM32's
	// (STM32 heading is available in telem.Heading for debugging if needed)
	heading := yaw

	// Calculate Horizontal Position Error (HPE) in meters
	// HPE = HDOP × UERE (User Equivalent Range Error)
	uere := getUERE(gps.FixQuality)
	hpe := gps.HDOP * uere

	// Get odometry data
	odom := wheelOdometry.GetOdometry()

	// Apply orientation offsets to compensate for IMU mounting angle
	orientationOffsetMutex.RLock()
	offsets := orientationOffset
	orientationOffsetMutex.RUnlock()

	correctedRoll := roll + offsets.Roll
	correctedPitch := pitch + offsets.Pitch
	correctedYaw := heading + offsets.Yaw

	// Normalize yaw to -180 to 180 range
	for correctedYaw > 180 {
		correctedYaw -= 360
	}
	for correctedYaw < -180 {
		correctedYaw += 360
	}

	data := &SensorData{
		Battery:     telem.GetBatteryPercent(),
		Voltage:     telem.GetVoltage(),
		Current:     telem.GetCurrent(),
		Power:       telem.GetPower(),
		SignalLevel: gps.Satellites / 10,
		Orientation: int(correctedYaw), // Legacy field - use corrected AHRS heading
		Roll:        correctedRoll,
		Pitch:       correctedPitch,
		Yaw:         correctedYaw, // Use corrected AHRS-calculated heading from magnetometer
		Lamp:        0,
		Speed:       0,
		GPSSignal:   gps.Signal,   // Signal strength 0-100% (based on avg SNR, max 50 dBHz)
		AvgSNR:      gps.AvgSNR,    // Average SNR in dBHz
		SNRValues:   gps.SNRValues, // Individual satellite SNR values
		Latitude:    gps.Latitude,
		Longitude:   gps.Longitude,
		Altitude:    gps.Altitude,
		Satellites:  gps.Satellites,
		FixQuality:  gps.FixQuality, // 0=Invalid, 1=GPS, 2=DGPS, 4=RTK Fixed, 5=RTK Float
		HDOP:        gps.HDOP,       // Horizontal Dilution of Precision (dimensionless)
		HPE:         hpe,            // Horizontal Position Error in meters
		GPSHeading:  gps.Heading,    // GPS Course Over Ground in degrees (0-360, only valid when moving)
		GPSSpeed:    gps.Speed,      // GPS ground speed in meters/second
		Vibration:   0.0,
		Timestamp:   float64(time.Now().Unix()) + float64(time.Now().Nanosecond())/1e9,
		Accels:         [][]float64{{ax, ay, az, float64(time.Now().Unix())}},
		Gyros:          [][]float64{{gx, gy, gz, float64(time.Now().Unix())}},
		Mags:           [][]float64{{mx, my, mz, float64(time.Now().Unix())}},
		RPMs:           [][]float64{{float64(telem.RPM[0]), float64(telem.RPM[1]), float64(telem.RPM[2]), float64(telem.RPM[3]), float64(time.Now().Unix())}},
		OdomX:          odom.X,
		OdomY:          odom.Y,
		OdomTheta:      odom.Theta,
		OdomThetaDeg:   odom.ThetaDeg,
		OdomLinearVel:  odom.LinearVel,
		OdomAngularVel: odom.AngularVel,
	}

	// Add state estimation data (fused sensor data)
	if stateEstimator.IsInitialized() {
		state := stateEstimator.GetState()
		data.EstX = state.X
		data.EstY = state.Y
		data.EstVx = state.Vx
		data.EstVy = state.Vy
		data.EstTheta = state.Theta
		data.EstThetaDeg = state.Theta * 180.0 / 3.14159265359
		data.EstLat = state.Lat
		data.EstLon = state.Lon
		data.EstUncertainty = state.PositionStdDev
		data.EstInitialized = true
	} else {
		data.EstInitialized = false
	}

	// Add network interface statistics
	networkStats := GetNetworkStats()
	data.Network = networkStats.Interfaces

	// Add WiFi client status
	data.WiFi = GetCurrentWiFiStatus()

	// Add LTE modem status
	data.LTE = GetCurrentLTEStatus()

	// Add camera system status
	data.Camera = GetCameraStatusSummary()

	// Add RTK/NTRIP status
	ntripClientMutex.Lock()
	if ntripClient != nil {
		data.RTK = ntripClient.GetStatus()
	} else {
		data.RTK = NTRIPStatus{
			Enabled:   false,
			Connected: false,
		}
	}
	ntripClientMutex.Unlock()

	// Add LibSurvive status and pose data
	surviveClientMutex.Lock()
	if surviveClient != nil {
		data.Survive = surviveClient.GetStatus()
		data.SurvivePose = surviveClient.GetLatestPose()
	} else {
		data.Survive = SurviveStatus{
			Enabled:   false,
			Connected: false,
		}
		data.SurvivePose = &SurvivePoseData{
			HasData: false,
		}
	}
	surviveClientMutex.Unlock()

	// Add logging status
	logger := GetLogger()
	statusMap := logger.GetStatus()
	data.Log = LogStatus{
		Active:      statusMap["active"].(bool),
		Paused:      statusMap["paused"].(bool),
		RecordCount: statusMap["record_count"].(int),
	}
	if data.Log.Active {
		if currentFile, ok := statusMap["current_file"].(string); ok {
			data.Log.CurrentFile = currentFile
		}
		if startTime, ok := statusMap["start_time"].(time.Time); ok {
			data.Log.StartTime = startTime.Format(time.RFC3339)
		}
		if duration, ok := statusMap["duration_seconds"].(float64); ok {
			data.Log.DurationSecs = duration
		}
	}

	return data, nil
}

// Process incoming commands from WebSocket
func processCommand(cmd *Command) CommandResponse {
	var err error

	switch cmd.Type {
	case "ping":
		// Echo back the ping ID for client-side latency measurement
		// cmd.Data is already decoded as interface{}, just type assert it
		if pingData, ok := cmd.Data.(map[string]interface{}); ok {
			// Echo back the ID if provided
			if id, ok := pingData["id"]; ok {
				return CommandResponse{
					Success: true,
					Message: "pong",
					Data:    map[string]interface{}{"id": id},
				}
			}
		}
		// Fallback response if no ID provided
		return CommandResponse{
			Success: true,
			Message: "pong",
		}
	}

	// Check if serial port is available (for commands that need it)
	serialPortMutex.Lock()
	port := serialPort
	serialPortMutex.Unlock()

	if port == nil {
		return CommandResponse{
			Success: false,
			Error:   "Serial port not available",
		}
	}

	switch cmd.Type {
	case "motor":
		var motorCmd MotorCommand
		if err := decodeCommandData(cmd.Data, &motorCmd); err != nil {
			return CommandResponse{Success: false, Error: fmt.Sprintf("Invalid motor command data: %v", err)}
		}
		serialPortMutex.Lock()
		err = WriteMotorControl(port, motorCmd.Speed, motorCmd.Angular, motorCmd.FrontLED, motorCmd.BackLED)
		serialPortMutex.Unlock()
		if err != nil {
			return CommandResponse{Success: false, Error: fmt.Sprintf("Failed to send motor command: %v", err)}
		}
		return CommandResponse{Success: true, Message: fmt.Sprintf("Motor command sent: speed=%d, angular=%d, front_led=%d, back_led=%d", motorCmd.Speed, motorCmd.Angular, motorCmd.FrontLED, motorCmd.BackLED)}

	case "lights":
		var lightsCmd LightsCommand
		if err := decodeCommandData(cmd.Data, &lightsCmd); err != nil {
			return CommandResponse{Success: false, Error: fmt.Sprintf("Invalid lights command data: %v", err)}
		}
		var brightness int16
		if lightsCmd.State == "on" {
			brightness = 100
		} else if lightsCmd.State == "off" {
			brightness = 0
		} else {
			return CommandResponse{Success: false, Error: fmt.Sprintf("Invalid lights state: %s (must be 'on' or 'off')", lightsCmd.State)}
		}
		// Send motor command with speed=0, angular=0, but with LED brightness
		serialPortMutex.Lock()
		err = WriteMotorControl(port, 0, 0, brightness, brightness)
		serialPortMutex.Unlock()
		if err != nil {
			return CommandResponse{Success: false, Error: fmt.Sprintf("Failed to send lights command: %v", err)}
		}
		return CommandResponse{Success: true, Message: fmt.Sprintf("Lights turned %s", lightsCmd.State)}

	case "test_mic":
		// Run microphone test and return URL to recording
		audioURL, err := runMicTest()
		if err != nil {
			return CommandResponse{Success: false, Error: fmt.Sprintf("Microphone test failed: %v", err)}
		}
		return CommandResponse{
			Success: true,
			Message: "Microphone test completed",
			Data:    map[string]interface{}{"audioURL": audioURL},
		}

	case "test_speaker":
		// Run speaker test
		err := runSpeakerTest()
		if err != nil {
			return CommandResponse{Success: false, Error: fmt.Sprintf("Speaker test failed: %v", err)}
		}
		return CommandResponse{Success: true, Message: "Speaker test completed - you should have heard a 1000 Hz beep"}

	case "keepalive":
		serialPortMutex.Lock()
		err = WriteKeepAlive(port)
		serialPortMutex.Unlock()
		if err != nil {
			return CommandResponse{Success: false, Error: fmt.Sprintf("Failed to send keepalive: %v", err)}
		}
		return CommandResponse{Success: true, Message: "Keepalive sent"}

	case "imu_start":
		serialPortMutex.Lock()
		err = WriteIMUCorrectionStart(port, UICT_IMU)
		serialPortMutex.Unlock()
		if err != nil {
			return CommandResponse{Success: false, Error: fmt.Sprintf("Failed to start IMU calibration: %v", err)}
		}
		return CommandResponse{Success: true, Message: "IMU calibration started"}

	case "imu_end":
		serialPortMutex.Lock()
		err = WriteIMUCorrectionEnd(port, UICT_IMU)
		serialPortMutex.Unlock()
		if err != nil {
			return CommandResponse{Success: false, Error: fmt.Sprintf("Failed to end IMU calibration: %v", err)}
		}
		return CommandResponse{Success: true, Message: "IMU calibration ended"}

	case "mag_start":
		serialPortMutex.Lock()
		err = WriteIMUCorrectionStart(port, UICT_MAG)
		serialPortMutex.Unlock()
		if err != nil {
			return CommandResponse{Success: false, Error: fmt.Sprintf("Failed to start mag calibration: %v", err)}
		}
		return CommandResponse{Success: true, Message: "Magnetometer calibration started"}

	case "mag_end":
		serialPortMutex.Lock()
		err = WriteIMUCorrectionEnd(port, UICT_MAG)
		serialPortMutex.Unlock()
		if err != nil {
			return CommandResponse{Success: false, Error: fmt.Sprintf("Failed to end mag calibration: %v", err)}
		}
		return CommandResponse{Success: true, Message: "Magnetometer calibration ended"}

	case "imu_write":
		var imuWrite IMUWriteCommand
		if err := decodeCommandData(cmd.Data, &imuWrite); err != nil {
			return CommandResponse{Success: false, Error: fmt.Sprintf("Invalid IMU write data: %v", err)}
		}
		ucpCmd := &UCPIMUWrite{
			AccBiasX:  imuWrite.AccBiasX,
			AccBiasY:  imuWrite.AccBiasY,
			AccBiasZ:  imuWrite.AccBiasZ,
			GyroBiasX: imuWrite.GyroBiasX,
			GyroBiasY: imuWrite.GyroBiasY,
			GyroBiasZ: imuWrite.GyroBiasZ,
		}
		serialPortMutex.Lock()
		err = WriteIMUCalibration(port, ucpCmd)
		serialPortMutex.Unlock()
		if err != nil {
			return CommandResponse{Success: false, Error: fmt.Sprintf("Failed to write IMU calibration: %v", err)}
		}
		return CommandResponse{Success: true, Message: "IMU calibration written"}

	case "mag_write":
		var magWrite MagWriteCommand
		if err := decodeCommandData(cmd.Data, &magWrite); err != nil {
			return CommandResponse{Success: false, Error: fmt.Sprintf("Invalid mag write data: %v", err)}
		}
		ucpCmd := &UCPMagWrite{
			MagBiasX: magWrite.MagBiasX,
			MagBiasY: magWrite.MagBiasY,
			MagBiasZ: magWrite.MagBiasZ,
		}
		serialPortMutex.Lock()
		err = WriteMagCalibration(port, ucpCmd)
		serialPortMutex.Unlock()
		if err != nil {
			return CommandResponse{Success: false, Error: fmt.Sprintf("Failed to write mag calibration: %v", err)}
		}

		// Persist calibration to file
		if err := saveMagCalibration(magWrite.MagBiasX, magWrite.MagBiasY, magWrite.MagBiasZ); err != nil {
			return CommandResponse{Success: false, Error: fmt.Sprintf("Failed to save mag calibration: %v", err)}
		}

		return CommandResponse{Success: true, Message: "Magnetometer calibration written and persisted"}

	case "imu_read":
		// Read calibration from /data/imu.json instead of from STM32
		// (STM32 firmware doesn't respond to incoming 0x08 commands)
		cal, err := readCalibration()
		if err != nil {
			return CommandResponse{Success: false, Error: fmt.Sprintf("Failed to read calibration file: %v", err)}
		}

		// Store calibration data for WebSocket to send
		calibrationMutex.Lock()
		latestCalibration = cal
		calibrationMutex.Unlock()

		// Broadcast to all WebSocket connections immediately
		broadcastCalibration(latestCalibration)

		return CommandResponse{Success: true, Message: "Calibration data read from /data/imu.json"}

	case "set_bitrate":
		var bitrateCmd SetBitrateCommand
		if err := decodeCommandData(cmd.Data, &bitrateCmd); err != nil {
			return CommandResponse{Success: false, Error: fmt.Sprintf("Invalid set_bitrate command data: %v", err)}
		}

		// Validate camera ID
		if bitrateCmd.CameraID < 0 || bitrateCmd.CameraID > 1 {
			return CommandResponse{Success: false, Error: fmt.Sprintf("Invalid camera_id: %d (must be 0 or 1)", bitrateCmd.CameraID)}
		}

		// Validate bitrate range
		if bitrateCmd.BitrateKbps < 100 || bitrateCmd.BitrateKbps > 20000 {
			return CommandResponse{Success: false, Error: fmt.Sprintf("Invalid bitrate_kbps: %d (must be 100-20000)", bitrateCmd.BitrateKbps)}
		}

		// Get camera client
		if cameraManager == nil {
			return CommandResponse{Success: false, Error: "Camera manager not initialized"}
		}

		client := cameraManager.GetClient()

		// Try to connect if not already connected
		if !client.IsConnected() {
			if err := client.Connect(); err != nil {
				return CommandResponse{Success: false, Error: fmt.Sprintf("Camera daemon not available: %v", err)}
			}
		}

		// Send bitrate change command to camera daemon
		if err := client.SetBitrate(bitrateCmd.CameraID, bitrateCmd.BitrateKbps); err != nil {
			return CommandResponse{Success: false, Error: fmt.Sprintf("Failed to set bitrate: %v", err)}
		}

		cameraName := "front"
		if bitrateCmd.CameraID == 1 {
			cameraName = "rear"
		}

		return CommandResponse{
			Success: true,
			Message: fmt.Sprintf("Set %s camera bitrate to %d kbps", cameraName, bitrateCmd.BitrateKbps),
			Data: map[string]interface{}{
				"camera_id":    bitrateCmd.CameraID,
				"bitrate_kbps": bitrateCmd.BitrateKbps,
			},
		}

	default:
		return CommandResponse{
			Success: false,
			Error:   fmt.Sprintf("Unknown command type: %s", cmd.Type),
		}
	}
}

// Data endpoint handler - aggregates sensor data
func handleDataEndpoint(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	data, err := getSensorData()
	if err != nil {
		http.Error(w, fmt.Sprintf(`{"error":"%s"}`, err.Error()), http.StatusServiceUnavailable)
		return
	}

	json.NewEncoder(w).Encode(data)
}

// WebSocket handler for streaming sensor data
func handleWebSocket(w http.ResponseWriter, r *http.Request) {
	// Upgrade HTTP connection to WebSocket
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("WebSocket upgrade error: %v", err)
		return
	}
	defer conn.Close()

	// Set TCP_NODELAY to minimize latency for telemetry data
	// This prioritizes low latency over throughput (perfect for telemetry)
	if tcpConn, ok := conn.UnderlyingConn().(*net.TCPConn); ok {
		if err := tcpConn.SetNoDelay(true); err != nil {
			log.Printf("Warning: Failed to set TCP_NODELAY: %v", err)
		}
		// Set smaller send buffer to reduce queuing delay
		if err := tcpConn.SetWriteBuffer(8192); err != nil {
			log.Printf("Warning: Failed to set write buffer: %v", err)
		}
	}

	// Register this connection
	wsConnectionsMutex.Lock()
	wsConnections[conn] = true
	connCount := len(wsConnections)
	wsConnectionsMutex.Unlock()
	log.Printf("WebSocket client connected (total: %d)", connCount)

	// Unregister when function exits
	defer func() {
		wsConnectionsMutex.Lock()
		delete(wsConnections, conn)
		remaining := len(wsConnections)
		wsConnectionsMutex.Unlock()
		log.Printf("WebSocket client disconnected (remaining: %d)", remaining)
	}()

	// Get sample rate from query parameter (default 10Hz)
	rateStr := r.URL.Query().Get("hz")
	hz := 10.0
	if rateStr != "" {
		if parsed, err := fmt.Sscanf(rateStr, "%f", &hz); err == nil && parsed == 1 {
			if hz < 0.1 {
				hz = 0.1
			}
			if hz > 100 {
				hz = 100
			}
		}
	}

	interval := time.Duration(1000.0/hz) * time.Millisecond
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	log.Printf("WebSocket client connected, streaming at %.1f Hz", hz)

	// Set write deadline to prevent hanging
	pingTicker := time.NewTicker(30 * time.Second)
	defer pingTicker.Stop()

	// Mutex to protect concurrent writes to WebSocket
	var writeMutex sync.Mutex

	// Channel to signal when to close
	done := make(chan struct{})

	// Start goroutine to read incoming commands
	go func() {
		defer close(done)
		for {
			// Read binary message from WebSocket
			messageType, message, err := conn.ReadMessage()
			if err != nil {
				if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseAbnormalClosure) {
					log.Printf("WebSocket read error: %v", err)
				}
				return
			}

			// Only process binary messages (msgpack)
			if messageType != websocket.BinaryMessage {
				log.Printf("Ignoring non-binary message type: %d", messageType)
				continue
			}

			// Decode msgpack command using JSON tags (client sends lowercase fields)
			var cmd Command
			err = unmarshalMsgpackWithJSONTags(message, &cmd)
			if err != nil {
				log.Printf("Failed to decode msgpack command: %v", err)
				continue
			}

			// Process the command
			response := processCommand(&cmd)

			// Encode response with msgpack using JSON tags
			msgpackResponse, err := marshalMsgpackWithJSONTags(response)
			if err != nil {
				log.Printf("Failed to encode command response: %v", err)
				continue
			}

			// Send response back to client (protected by mutex)
			writeMutex.Lock()
			conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			err = conn.WriteMessage(websocket.BinaryMessage, msgpackResponse)
			writeMutex.Unlock()

			if err != nil {
				log.Printf("Failed to send command response: %v", err)
				return
			}

			// Log command execution
			if response.Success {
				log.Printf("Command executed: type=%s, message=%s", cmd.Type, response.Message)
			} else {
				log.Printf("Command failed: type=%s, error=%s", cmd.Type, response.Error)
			}
		}
	}()

	for {
		select {
		case <-done:
			// Command reader goroutine exited, close connection
			return

		case <-ticker.C:
			data, err := getSensorData()
			if err != nil {
				// Don't spam logs, just skip this cycle
				continue
			}

			// Encode data with msgpack using JSON tags
			msgpackData, err := marshalMsgpackWithJSONTags(data)
			if err != nil {
				log.Printf("Failed to encode msgpack: %v", err)
				continue
			}

			// Send msgpack binary data over WebSocket (protected by mutex)
			writeMutex.Lock()
			conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			err = conn.WriteMessage(websocket.BinaryMessage, msgpackData)
			writeMutex.Unlock()

			if err != nil {
				log.Printf("WebSocket write error: %v", err)
				return
			}

		case <-pingTicker.C:
			// Send periodic ping to keep connection alive (protected by mutex)
			writeMutex.Lock()
			conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			err = conn.WriteMessage(websocket.PingMessage, nil)
			writeMutex.Unlock()

			if err != nil {
				log.Printf("WebSocket ping error: %v", err)
				return
			}
		}
	}
}

// runMicTest executes the microphone test utility and returns a URL to the recording
func runMicTest() (string, error) {
	// Create recordings directory if it doesn't exist
	recordingsDir := "/data/recordings"
	if err := os.MkdirAll(recordingsDir, 0755); err != nil {
		return "", fmt.Errorf("failed to create recordings directory: %v", err)
	}

	// Generate filename with timestamp
	timestamp := time.Now().Format("20060102_150405")
	outputPath := fmt.Sprintf("%s/mic_test_%s.wav", recordingsDir, timestamp)

	// Run test_mic binary with custom output path
	cmd := exec.Command("/tmp/test_mic", "-o", outputPath)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("test_mic failed: %v, output: %s", err, string(output))
	}

	log.Printf("Microphone test output: %s", string(output))

	// Return URL path (relative to web server)
	filename := fmt.Sprintf("mic_test_%s.wav", timestamp)
	return fmt.Sprintf("/recordings/%s", filename), nil
}

// runSpeakerTest executes the speaker test utility
func runSpeakerTest() error {
	// Run test_speaker binary
	cmd := exec.Command("/tmp/test_speaker")
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("test_speaker failed: %v, output: %s", err, string(output))
	}

	log.Printf("Speaker test output: %s", string(output))
	return nil
}

// handleLogWebSocket streams web server log file to WebSocket clients
func handleLogWebSocket(w http.ResponseWriter, r *http.Request) {
	// Upgrade HTTP connection to WebSocket
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("Log WebSocket upgrade error: %v", err)
		return
	}
	defer conn.Close()

	log.Printf("Log WebSocket client connected")
	defer log.Printf("Log WebSocket client disconnected")

	// Log file path
	logFilePath := "/data/webserver.log"

	// Send recent log lines first (last 100 lines)
	if err := sendRecentLogs(conn, logFilePath, 100); err != nil {
		log.Printf("Failed to send recent logs: %v", err)
		return
	}

	// Start tailing the log file
	cmd := exec.Command("tail", "-f", "-n", "0", logFilePath)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		log.Printf("Failed to create stdout pipe: %v", err)
		return
	}

	if err := cmd.Start(); err != nil {
		log.Printf("Failed to start tail command: %v", err)
		return
	}

	// Clean up tail process on exit
	defer func() {
		if cmd.Process != nil {
			cmd.Process.Kill()
		}
	}()

	// Channel to signal when to close
	done := make(chan struct{})

	// Start goroutine to read incoming messages (to detect client disconnect)
	go func() {
		defer close(done)
		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				return
			}
		}
	}()

	// Read from tail and send to WebSocket
	scanner := bufio.NewScanner(stdout)
	for scanner.Scan() {
		select {
		case <-done:
			return
		default:
			line := scanner.Text()

			// Send log line as JSON
			conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if err := conn.WriteJSON(map[string]string{"log": line}); err != nil {
				log.Printf("Log WebSocket write error: %v", err)
				return
			}
		}
	}

	if err := scanner.Err(); err != nil {
		log.Printf("Log scanner error: %v", err)
	}
}

// sendRecentLogs sends the last N lines of the log file to the WebSocket client
func sendRecentLogs(conn *websocket.Conn, logPath string, numLines int) error {
	// Use tail to get recent lines
	cmd := exec.Command("tail", "-n", fmt.Sprintf("%d", numLines), logPath)
	output, err := cmd.Output()
	if err != nil {
		// If file doesn't exist yet, that's okay
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("failed to read recent logs: %v", err)
	}

	// Split output into lines and send each one
	lines := string(output)
	for _, line := range splitLines(lines) {
		if line == "" {
			continue
		}

		conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
		if err := conn.WriteJSON(map[string]string{"log": line}); err != nil {
			return err
		}
	}

	return nil
}

// splitLines splits a string into lines, handling different line ending styles
func splitLines(s string) []string {
	var lines []string
	var line string

	for _, ch := range s {
		if ch == '\n' {
			lines = append(lines, line)
			line = ""
		} else if ch != '\r' {
			line += string(ch)
		}
	}

	if line != "" {
		lines = append(lines, line)
	}

	return lines
}
