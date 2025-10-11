package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/tarm/serial"
)

// SDK-compatible data structure
type SensorData struct {
	Battery     int         `json:"battery"`
	SignalLevel int         `json:"signal_level"`
	Orientation int         `json:"orientation"`
	Roll        float64     `json:"roll"`  // Roll angle in degrees
	Pitch       float64     `json:"pitch"` // Pitch angle in degrees
	Yaw         float64     `json:"yaw"`   // Yaw angle in degrees
	Lamp        int         `json:"lamp"`
	Speed       float64     `json:"speed"`
	GPSSignal   float64     `json:"gps_signal"`
	Latitude    float64     `json:"latitude"`
	Longitude   float64     `json:"longitude"`
	Vibration   float64     `json:"vibration"`
	Timestamp   float64     `json:"timestamp"`
	Accels      [][]float64 `json:"accels"`
	Gyros       [][]float64 `json:"gyros"`
	Mags        [][]float64 `json:"mags"`
	RPMs        [][]float64 `json:"rpms"`
}

// Stats tracking
type Stats struct {
	PacketsLast10s int
	ErrorsLast10s  int
	DataRateHz     float64
	Uptime         time.Duration
}

// Command structures for WebSocket control
type Command struct {
	Type string          `json:"type"` // "motor", "keepalive", "imu_start", "imu_end", "mag_start", "mag_end", "imu_write", "mag_write", "imu_read"
	Data json.RawMessage `json:"data"` // Command-specific data
}

type MotorCommand struct {
	Speed   int16 `json:"speed"`   // Linear speed (-100 to 100)
	Angular int16 `json:"angular"` // Angular velocity (-100 to 100)
}

type CalibrationCommand struct {
	Type string `json:"type"` // "mag" or "imu"
}

type IMUWriteCommand struct {
	AccBiasX  uint16 `json:"accBiasX"`
	AccBiasY  uint16 `json:"accBiasY"`
	AccBiasZ  uint16 `json:"accBiasZ"`
	GyroBiasX uint16 `json:"gyroBiasX"`
	GyroBiasY uint16 `json:"gyroBiasY"`
	GyroBiasZ uint16 `json:"gyroBiasZ"`
}

type MagWriteCommand struct {
	MagBiasX uint16 `json:"magBiasX"`
	MagBiasY uint16 `json:"magBiasY"`
	MagBiasZ uint16 `json:"magBiasZ"`
}

type CommandResponse struct {
	Success bool   `json:"success"`
	Message string `json:"message,omitempty"`
	Error   string `json:"error,omitempty"`
}

// Global state
var (
	debugMode       bool
	latestTelemetry *UCPTelemetry
	telemMutex      sync.RWMutex
	currentGPS      GPSData
	gpsMutex        sync.RWMutex
	ahrsFilter      *MadgwickFilter
	currentStats    Stats
	statsMutex      sync.RWMutex
	startTime       time.Time
	serialPort      io.Writer // Serial port for sending commands
	serialPortMutex sync.Mutex
	upgrader        = websocket.Upgrader{
		CheckOrigin: func(r *http.Request) bool {
			return true // Allow all origins for now
		},
	}
)

// Start hardware reader (runs in background)
func startHardwareReader() {
	log.Println("Starting direct hardware reader for /dev/ttyS0...")

	// Initialize AHRS filter (10Hz update rate, beta=0.1)
	ahrsFilter = NewMadgwickFilter(10.0, 0.1)

	config := &serial.Config{
		Name:        "/dev/ttyS0",
		Baud:        115200,
		ReadTimeout: time.Millisecond * 100, // Shorter timeout for faster response
	}

	port, err := serial.OpenPort(config)
	if err != nil {
		log.Fatalf("Failed to open serial port: %v", err)
	}

	// Store serial port for command sending
	serialPortMutex.Lock()
	serialPort = port
	serialPortMutex.Unlock()

	log.Println("Serial port /dev/ttyS0 opened successfully")

	// Start UCP telemetry reader
	go func() {
		defer port.Close()
		packetCount := 0
		errorCount := 0
		lastLogTime := time.Now()
		lastPacketTime := time.Now()
		consecutiveErrors := 0
		loopCount := 0

		for {
			loopCount++
			if debugMode && loopCount%100 == 0 {
				log.Printf("[LOOP] Iteration %d - calling ReadUCPPacket...", loopCount)
			}
			telem, err := ReadUCPPacket(port)
			if debugMode && loopCount%100 == 0 {
				log.Printf("[LOOP] Iteration %d - ReadUCPPacket returned (err=%v)", loopCount, err)
			}
			if err != nil {
				errorCount++
				consecutiveErrors++

				// Log if we haven't received data for a while
				timeSinceLastPacket := time.Since(lastPacketTime)
				if timeSinceLastPacket > 2*time.Second {
					log.Printf("[ERROR] No data for %.1fs - Last error: %v", timeSinceLastPacket.Seconds(), err)
					lastPacketTime = time.Now() // Reset to avoid spam
				}

				// Log if too many consecutive errors
				if consecutiveErrors == 20 && debugMode {
					log.Printf("[ERROR] %d consecutive read errors. Last error: %v", consecutiveErrors, err)
				}

				// Log stats every 10 seconds
				if time.Since(lastLogTime) > 10*time.Second {
					log.Printf("UCP Stats: %d packets, %d errors in last 10s", packetCount, errorCount)
					packetCount = 0
					errorCount = 0
					lastLogTime = time.Now()
				}
				continue
			}

			// Successfully received packet
			lastPacketTime = time.Now()
			if consecutiveErrors > 0 && debugMode {
				log.Printf("[DEBUG] Recovered after %d errors", consecutiveErrors)
			}
			consecutiveErrors = 0
			packetCount++

			// Update latest telemetry
			telemMutex.Lock()
			latestTelemetry = telem
			telemMutex.Unlock()

			// Update AHRS filter with new IMU data
			ax, ay, az := telem.GetAccelG()
			gx, gy, gz := telem.GetGyroDPS()
			mx, my, mz := telem.GetMagUT()

			// Convert gyro from deg/s to rad/s
			gxRad := gx * 0.0174533
			gyRad := gy * 0.0174533
			gzRad := gz * 0.0174533

			ahrsFilter.Update(gxRad, gyRad, gzRad, ax, ay, az, mx, my, mz)

			// Debug logging
			if debugMode {
				roll, pitch, yaw := ahrsFilter.GetEulerAngles()
				log.Printf("[DEBUG] Accel: [%.2f, %.2f, %.2f]g | Gyro: [%.1f, %.1f, %.1f]°/s | Mag: [%.0f, %.0f, %.0f]µT | Orient: R=%.1f° P=%.1f° Y=%.1f° | Batt: %d%%",
					ax, ay, az, gx, gy, gz, mx, my, mz, roll, pitch, yaw, telem.GetBatteryPercent())
			}

			// Log and update stats periodically
			if time.Since(lastLogTime) > 10*time.Second {
				dataRate := float64(packetCount) / 10.0
				log.Printf("UCP Stats: %d packets, %d errors in last 10s (%.1f Hz)", packetCount, errorCount, dataRate)

				// Update global stats
				statsMutex.Lock()
				currentStats.PacketsLast10s = packetCount
				currentStats.ErrorsLast10s = errorCount
				currentStats.DataRateHz = dataRate
				currentStats.Uptime = time.Since(startTime)
				statsMutex.Unlock()

				packetCount = 0
				errorCount = 0
				lastLogTime = time.Now()
			}
		}
	}()

	// Start GPS reader
	startGPSReader(&currentGPS, &gpsMutex)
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

	// Get orientation from AHRS filter
	roll, pitch, yaw := ahrsFilter.GetEulerAngles()

	data := &SensorData{
		Battery:     telem.GetBatteryPercent(),
		SignalLevel: gps.Satellites / 10,
		Orientation: int(yaw), // Legacy field
		Roll:        roll,
		Pitch:       pitch,
		Yaw:         yaw,
		Lamp:        0,
		Speed:       0,
		GPSSignal:   gps.Signal,
		Latitude:    gps.Latitude,
		Longitude:   gps.Longitude,
		Vibration:   0.0,
		Timestamp:   float64(time.Now().Unix()) + float64(time.Now().Nanosecond())/1e9,
		Accels:      [][]float64{{ax, ay, az, float64(time.Now().Unix())}},
		Gyros:       [][]float64{{gx, gy, gz, float64(time.Now().Unix())}},
		Mags:        [][]float64{{mx, my, mz, float64(time.Now().Unix())}},
		RPMs:        [][]float64{{float64(telem.RPM[0]), float64(telem.RPM[1]), float64(telem.RPM[2]), float64(telem.RPM[3]), float64(time.Now().Unix())}},
	}
	return data, nil
}

// Process incoming commands from WebSocket
func processCommand(cmd *Command) CommandResponse {
	// Check if serial port is available
	serialPortMutex.Lock()
	port := serialPort
	serialPortMutex.Unlock()

	if port == nil {
		return CommandResponse{
			Success: false,
			Error:   "Serial port not available",
		}
	}

	var err error

	switch cmd.Type {
	case "motor":
		var motorCmd MotorCommand
		if err := json.Unmarshal(cmd.Data, &motorCmd); err != nil {
			return CommandResponse{Success: false, Error: fmt.Sprintf("Invalid motor command data: %v", err)}
		}
		serialPortMutex.Lock()
		err = WriteMotorControl(port, motorCmd.Speed, motorCmd.Angular)
		serialPortMutex.Unlock()
		if err != nil {
			return CommandResponse{Success: false, Error: fmt.Sprintf("Failed to send motor command: %v", err)}
		}
		return CommandResponse{Success: true, Message: fmt.Sprintf("Motor command sent: speed=%d, angular=%d", motorCmd.Speed, motorCmd.Angular)}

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
		if err := json.Unmarshal(cmd.Data, &imuWrite); err != nil {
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
		if err := json.Unmarshal(cmd.Data, &magWrite); err != nil {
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
		return CommandResponse{Success: true, Message: "Magnetometer calibration written"}

	case "imu_read":
		serialPortMutex.Lock()
		err = WriteIMUMagRead(port)
		serialPortMutex.Unlock()
		if err != nil {
			return CommandResponse{Success: false, Error: fmt.Sprintf("Failed to request IMU/mag read: %v", err)}
		}
		return CommandResponse{Success: true, Message: "IMU/mag read request sent"}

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

	// Channel to signal when to close
	done := make(chan struct{})

	// Start goroutine to read incoming commands
	go func() {
		defer close(done)
		for {
			var cmd Command
			err := conn.ReadJSON(&cmd)
			if err != nil {
				if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseAbnormalClosure) {
					log.Printf("WebSocket read error: %v", err)
				}
				return
			}

			// Process the command
			response := processCommand(&cmd)

			// Send response back to client
			conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if err := conn.WriteJSON(response); err != nil {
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

			// Set write deadline
			conn.SetWriteDeadline(time.Now().Add(10 * time.Second))

			// Send JSON data over WebSocket
			if err := conn.WriteJSON(data); err != nil {
				log.Printf("WebSocket write error: %v", err)
				return
			}

		case <-pingTicker.C:
			// Send periodic ping to keep connection alive
			conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if err := conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				log.Printf("WebSocket ping error: %v", err)
				return
			}
		}
	}
}

func main() {
	// Parse command line flags
	debug := flag.Bool("debug", false, "Enable debug logging (print orientation data in real-time)")
	flag.Parse()

	debugMode = *debug
	startTime = time.Now()

	log.Println("=== FRODOBOT WEB SERVER ===")
	log.Println("Reading sensor data directly from /dev/ttyS0")
	log.Println("NOTE: This requires frodobot services to be stopped")
	if debugMode {
		log.Println("DEBUG MODE: Real-time orientation data will be printed to console")
	}

	startHardwareReader()
	time.Sleep(time.Second * 2) // Wait for initial data

	// Dashboard endpoint
	http.HandleFunc("/dashboard", func(w http.ResponseWriter, r *http.Request) {
		// Try local path first, then deployed path
		if _, err := http.Dir(".").Open("dashboard.html"); err == nil {
			http.ServeFile(w, r, "dashboard.html")
		} else {
			http.ServeFile(w, r, "/data/apps/dashboard.html")
		}
	})

	// Data endpoint - SDK compatible (register first for priority)
	http.HandleFunc("/data", handleDataEndpoint)

	// WebSocket endpoint for streaming data
	http.HandleFunc("/ws", handleWebSocket)

	// API endpoint
	http.HandleFunc("/api/status", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"status":"ok","time":"%s"}`, time.Now().Format(time.RFC3339))
	})

	// Stats endpoint
	http.HandleFunc("/api/stats", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")

		statsMutex.RLock()
		stats := currentStats
		statsMutex.RUnlock()

		json.NewEncoder(w).Encode(map[string]interface{}{
			"packets_last_10s": stats.PacketsLast10s,
			"errors_last_10s":  stats.ErrorsLast10s,
			"data_rate_hz":     stats.DataRateHz,
			"uptime_seconds":   stats.Uptime.Seconds(),
		})
	})

	// Root handler - only for home page
	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		// Only serve the home page for exact "/" path
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}

		html := `<!DOCTYPE html>
<html>
<head>
    <title>Frodobot Web Server</title>
    <style>
        body { font-family: Arial, sans-serif; max-width: 800px; margin: 50px auto; padding: 20px; }
        h1 { color: #333; }
        .info { background: #f0f0f0; padding: 15px; border-radius: 5px; }
    </style>
</head>
<body>
    <h1>Frodobot Web Server</h1>
    <div class="info">
        <p><strong>Time:</strong> %s</p>
        <p><strong>Path:</strong> %s</p>
        <p><strong>Method:</strong> %s</p>
    </div>
    <p><a href="/dashboard">Open Dashboard</a></p>
    <p><a href="/data">View sensor data (JSON)</a></p>
    <p><a href="/api/status">View server status</a></p>
</body>
</html>`
		fmt.Fprintf(w, html, time.Now().Format(time.RFC1123), r.URL.Path, r.Method)
	})

	log.Println("Starting web server on :3000")
	log.Println("Endpoints available:")
	log.Println("  - http://localhost:3000/")
	log.Println("  - http://localhost:3000/api/status")
	log.Println("  - http://localhost:3000/data")
	if err := http.ListenAndServe(":3000", nil); err != nil {
		log.Fatal(err)
	}
}
