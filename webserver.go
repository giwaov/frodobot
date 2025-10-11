package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/tarm/serial"
)

// Version information (set via build flags)
var (
	Version   = "dev"
	BuildTime = "unknown"
	GitHash   = "unknown"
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
	debugMode            bool
	latestTelemetry      *UCPTelemetry
	telemMutex           sync.RWMutex
	latestCalibration    *UCPCalibrationData
	calibrationMutex     sync.RWMutex
	wsConnections        map[*websocket.Conn]bool // Track all active WebSocket connections
	wsConnectionsMutex   sync.RWMutex
	currentGPS           GPSData
	gpsMutex             sync.RWMutex
	ahrsFilter           *MadgwickFilter
	currentStats         Stats
	statsMutex           sync.RWMutex
	yawOffset            int     // Yaw offset in degrees
	yawOffsetMutex       sync.RWMutex
	startTime            time.Time
	serialPort           io.Writer // Serial port for sending commands
	serialPortMutex      sync.Mutex
	upgrader             = websocket.Upgrader{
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
			packet, err := ReadUCPPacket(port)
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

			// Handle different packet types
			if packet.CalibrationRequest {
				// STM32 is requesting calibration data from us
				log.Printf("Received calibration request from STM32, reading /data/imu.json...")

				// Read calibration file
				calData, err := os.ReadFile("/data/imu.json")
				if err != nil {
					log.Printf("Failed to read calibration file: %v", err)
					continue
				}

				// Parse JSON
				var imuCal struct {
					AX int16 `json:"ax"`
					AY int16 `json:"ay"`
					AZ int16 `json:"az"`
					GX int16 `json:"gx"`
					GY int16 `json:"gy"`
					GZ int16 `json:"gz"`
					MX int16 `json:"mx"`
					MY int16 `json:"my"`
					MZ int16 `json:"mz"`
				}
				if err := json.Unmarshal(calData, &imuCal); err != nil {
					log.Printf("Failed to parse calibration file: %v", err)
					continue
				}

				// Send IMU calibration (0x06)
				serialPortMutex.Lock()
				imuCmd := &UCPIMUWrite{
					AccBiasX:  uint16(imuCal.AX),
					AccBiasY:  uint16(imuCal.AY),
					AccBiasZ:  uint16(imuCal.AZ),
					GyroBiasX: uint16(imuCal.GX),
					GyroBiasY: uint16(imuCal.GY),
					GyroBiasZ: uint16(imuCal.GZ),
				}
				if err := WriteIMUCalibration(port, imuCmd); err != nil {
					log.Printf("Failed to send IMU calibration: %v", err)
				} else {
					log.Printf("Sent IMU calibration to STM32: acc=[%d,%d,%d] gyro=[%d,%d,%d]",
						imuCal.AX, imuCal.AY, imuCal.AZ, imuCal.GX, imuCal.GY, imuCal.GZ)
				}

				// Send magnetometer calibration (0x07)
				magCmd := &UCPMagWrite{
					MagBiasX: uint16(imuCal.MX),
					MagBiasY: uint16(imuCal.MY),
					MagBiasZ: uint16(imuCal.MZ),
				}
				if err := WriteMagCalibration(port, magCmd); err != nil {
					log.Printf("Failed to send mag calibration: %v", err)
				} else {
					log.Printf("Sent mag calibration to STM32: mag=[%d,%d,%d]",
						imuCal.MX, imuCal.MY, imuCal.MZ)
				}
				serialPortMutex.Unlock()

			} else if packet.Telemetry != nil {
				telem := packet.Telemetry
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

				// Log firmware version on first packet
				if packetCount == 1 {
					log.Printf("STM32 Firmware Version: %d (0x%04X)", telem.Version, telem.Version)
				}

				// Debug logging
				if debugMode {
					roll, pitch, yaw := ahrsFilter.GetEulerAngles()
					log.Printf("[DEBUG] Accel: [%.2f, %.2f, %.2f]g | Gyro: [%.1f, %.1f, %.1f]°/s | Mag: [%.0f, %.0f, %.0f]µT | STM32_Heading: %d° | AHRS: R=%.1f° P=%.1f° Y=%.1f° | Batt: %d%%",
						ax, ay, az, gx, gy, gz, mx, my, mz, telem.Heading, roll, pitch, yaw, telem.GetBatteryPercent())
				}
			} else if packet.Calibration != nil {
				log.Printf("Received calibration data (ID 0x%02X): AccBias=[%d,%d,%d] GyroBias=[%d,%d,%d] MagBias=[%d,%d,%d]",
					packet.Header.ID,
					packet.Calibration.AccBiasX, packet.Calibration.AccBiasY, packet.Calibration.AccBiasZ,
					packet.Calibration.GyroBiasX, packet.Calibration.GyroBiasY, packet.Calibration.GyroBiasZ,
					packet.Calibration.MagBiasX, packet.Calibration.MagBiasY, packet.Calibration.MagBiasZ)

				// Send proper ACK packet with error code 0 (success)
				serialPortMutex.Lock()
				if packet.Header.ID == UCP_IMU_WRITE {
					if err := WriteIMUCalibrationAck(port, 0); err != nil {
						log.Printf("Failed to send IMU ACK: %v", err)
					} else {
						log.Printf("Sent IMU ACK (0x06 + error=0)")
					}
				} else if packet.Header.ID == UCP_MAG_WRITE {
					if err := WriteMagCalibrationAck(port, 0); err != nil {
						log.Printf("Failed to send mag ACK: %v", err)
					} else {
						log.Printf("Sent mag ACK (0x07 + error=0)")
					}
				}
				serialPortMutex.Unlock()

				// Store calibration response
				calibrationMutex.Lock()
				latestCalibration = packet.Calibration
				calibrationMutex.Unlock()

				// Broadcast to all WebSocket connections immediately
				broadcastCalibration(packet.Calibration)

				// Persist calibration data to /data/imu.json
				// Read existing calibration file
				existingData, err := os.ReadFile("/data/imu.json")
				if err != nil {
					log.Printf("Failed to read /data/imu.json for update: %v", err)
				} else {
					// Parse existing calibration
					var calData struct {
						AX int16 `json:"ax"`
						AY int16 `json:"ay"`
						AZ int16 `json:"az"`
						GX int16 `json:"gx"`
						GY int16 `json:"gy"`
						GZ int16 `json:"gz"`
						MX int16 `json:"mx"`
						MY int16 `json:"my"`
						MZ int16 `json:"mz"`
					}
					if err := json.Unmarshal(existingData, &calData); err != nil {
						log.Printf("Failed to parse /data/imu.json: %v", err)
					} else {
						// Update appropriate fields based on packet type
						if packet.Header.ID == UCP_IMU_WRITE {
							// Update accelerometer and gyroscope calibration
							calData.AX = int16(packet.Calibration.AccBiasX)
							calData.AY = int16(packet.Calibration.AccBiasY)
							calData.AZ = int16(packet.Calibration.AccBiasZ)
							calData.GX = int16(packet.Calibration.GyroBiasX)
							calData.GY = int16(packet.Calibration.GyroBiasY)
							calData.GZ = int16(packet.Calibration.GyroBiasZ)
							log.Printf("Updating IMU calibration in /data/imu.json")
						} else if packet.Header.ID == UCP_MAG_WRITE {
							// Update magnetometer calibration
							calData.MX = int16(packet.Calibration.MagBiasX)
							calData.MY = int16(packet.Calibration.MagBiasY)
							calData.MZ = int16(packet.Calibration.MagBiasZ)
							log.Printf("Updating mag calibration in /data/imu.json")
						}

						// Write back to file with proper formatting
						updatedData, err := json.MarshalIndent(calData, "", "\t")
						if err != nil {
							log.Printf("Failed to marshal updated calibration: %v", err)
						} else {
							if err := os.WriteFile("/data/imu.json", updatedData, 0644); err != nil {
								log.Printf("Failed to write updated calibration to /data/imu.json: %v", err)
							} else {
								log.Printf("Successfully saved calibration to /data/imu.json")
							}
						}
					}
				}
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

	// Get orientation from AHRS filter (calculates heading from raw magnetometer)
	roll, pitch, yaw := ahrsFilter.GetEulerAngles()

	// Use our AHRS-calculated heading instead of STM32's
	// (STM32 heading is available in telem.Heading for debugging if needed)
	heading := yaw

	data := &SensorData{
		Battery:     telem.GetBatteryPercent(),
		SignalLevel: gps.Satellites / 10,
		Orientation: int(heading), // Legacy field - use AHRS heading
		Roll:        roll,
		Pitch:       pitch,
		Yaw:         heading, // Use AHRS-calculated heading from magnetometer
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

		// Persist calibration to /data/imu.json
		// Read existing calibration file to preserve acc/gyro values
		existingData, err := os.ReadFile("/data/imu.json")
		if err != nil {
			return CommandResponse{Success: false, Error: fmt.Sprintf("Failed to read existing calibration: %v", err)}
		}

		// Parse existing calibration
		var calData struct {
			AX int16 `json:"ax"`
			AY int16 `json:"ay"`
			AZ int16 `json:"az"`
			GX int16 `json:"gx"`
			GY int16 `json:"gy"`
			GZ int16 `json:"gz"`
			MX int16 `json:"mx"`
			MY int16 `json:"my"`
			MZ int16 `json:"mz"`
		}
		if err := json.Unmarshal(existingData, &calData); err != nil {
			return CommandResponse{Success: false, Error: fmt.Sprintf("Failed to parse existing calibration: %v", err)}
		}

		// Update only magnetometer values
		calData.MX = int16(magWrite.MagBiasX)
		calData.MY = int16(magWrite.MagBiasY)
		calData.MZ = int16(magWrite.MagBiasZ)

		// Write back to file with proper formatting
		updatedData, err := json.MarshalIndent(calData, "", "\t")
		if err != nil {
			return CommandResponse{Success: false, Error: fmt.Sprintf("Failed to marshal calibration: %v", err)}
		}

		if err := os.WriteFile("/data/imu.json", updatedData, 0644); err != nil {
			return CommandResponse{Success: false, Error: fmt.Sprintf("Failed to write calibration file: %v", err)}
		}

		log.Printf("Magnetometer calibration persisted to /data/imu.json: [%d, %d, %d]", calData.MX, calData.MY, calData.MZ)
		return CommandResponse{Success: true, Message: "Magnetometer calibration written and persisted"}

	case "imu_read":
		// Read calibration from /data/imu.json instead of from STM32
		// (STM32 firmware doesn't respond to incoming 0x08 commands)
		data, err := os.ReadFile("/data/imu.json")
		if err != nil {
			return CommandResponse{Success: false, Error: fmt.Sprintf("Failed to read calibration file: %v", err)}
		}

		// Parse the JSON file
		var calData struct {
			AX int16 `json:"ax"`
			AY int16 `json:"ay"`
			AZ int16 `json:"az"`
			GX int16 `json:"gx"`
			GY int16 `json:"gy"`
			GZ int16 `json:"gz"`
			MX int16 `json:"mx"`
			MY int16 `json:"my"`
			MZ int16 `json:"mz"`
		}
		if err := json.Unmarshal(data, &calData); err != nil {
			return CommandResponse{Success: false, Error: fmt.Sprintf("Failed to parse calibration file: %v", err)}
		}

		// Store calibration data for WebSocket to send
		calibrationMutex.Lock()
		latestCalibration = &UCPCalibrationData{
			ErrorCode: 0,
			AccBiasX:  uint16(calData.AX),
			AccBiasY:  uint16(calData.AY),
			AccBiasZ:  uint16(calData.AZ),
			GyroBiasX: uint16(calData.GX),
			GyroBiasY: uint16(calData.GY),
			GyroBiasZ: uint16(calData.GZ),
			MagBiasX:  uint16(calData.MX),
			MagBiasY:  uint16(calData.MY),
			MagBiasZ:  uint16(calData.MZ),
		}
		calibrationMutex.Unlock()

		// Broadcast to all WebSocket connections immediately
		broadcastCalibration(latestCalibration)

		return CommandResponse{Success: true, Message: "Calibration data read from /data/imu.json"}

	default:
		return CommandResponse{
			Success: false,
			Error:   fmt.Sprintf("Unknown command type: %s", cmd.Type),
		}
	}
}

// Load yaw offset from /data/yaw_offset.json
func loadYawOffset() {
	data, err := os.ReadFile("/data/yaw_offset.json")
	if err != nil {
		log.Printf("No yaw offset file found, using default 0°")
		return
	}

	var config struct {
		YawOffset int `json:"yaw_offset"`
	}
	if err := json.Unmarshal(data, &config); err != nil {
		log.Printf("Failed to parse yaw offset file: %v", err)
		return
	}

	yawOffsetMutex.Lock()
	yawOffset = config.YawOffset
	yawOffsetMutex.Unlock()

	log.Printf("Loaded yaw offset: %d°", config.YawOffset)
}

// Save yaw offset to /data/yaw_offset.json
func saveYawOffset(offset int) error {
	config := map[string]int{
		"yaw_offset": offset,
	}

	data, err := json.MarshalIndent(config, "", "\t")
	if err != nil {
		return fmt.Errorf("failed to marshal yaw offset: %v", err)
	}

	if err := os.WriteFile("/data/yaw_offset.json", data, 0644); err != nil {
		return fmt.Errorf("failed to write yaw offset file: %v", err)
	}

	log.Printf("Saved yaw offset: %d°", offset)
	return nil
}

// Broadcast calibration data to all connected WebSocket clients
func broadcastCalibration(cal *UCPCalibrationData) {
	if cal == nil {
		return
	}

	calData := map[string]interface{}{
		"type":      "calibration",
		"errorCode": cal.ErrorCode,
		"accBiasX":  cal.AccBiasX,
		"accBiasY":  cal.AccBiasY,
		"accBiasZ":  cal.AccBiasZ,
		"gyroBiasX": cal.GyroBiasX,
		"gyroBiasY": cal.GyroBiasY,
		"gyroBiasZ": cal.GyroBiasZ,
		"magBiasX":  cal.MagBiasX,
		"magBiasY":  cal.MagBiasY,
		"magBiasZ":  cal.MagBiasZ,
	}

	wsConnectionsMutex.RLock()
	defer wsConnectionsMutex.RUnlock()

	log.Printf("Broadcasting calibration data to %d WebSocket clients", len(wsConnections))
	for conn := range wsConnections {
		conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
		if err := conn.WriteJSON(calData); err != nil {
			log.Printf("Failed to send calibration to WebSocket client: %v", err)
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

	// Initialize WebSocket connection tracking
	wsConnections = make(map[*websocket.Conn]bool)

	// Load yaw offset from file
	loadYawOffset()

	log.Println("=== FRODOBOT WEB SERVER ===")
	log.Printf("Version: %s | Build: %s | Git: %s", Version, BuildTime, GitHash)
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

	// Calibration tool endpoint
	http.HandleFunc("/calibration", func(w http.ResponseWriter, r *http.Request) {
		// Try local path first, then deployed path
		if _, err := http.Dir(".").Open("calibration.html"); err == nil {
			http.ServeFile(w, r, "calibration.html")
		} else {
			http.ServeFile(w, r, "/data/apps/calibration.html")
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

	// Version endpoint
	http.HandleFunc("/api/version", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"version":    Version,
			"build_time": BuildTime,
			"git_hash":   GitHash,
		})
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

	// Calibration data endpoint - read from /data/imu.json
	http.HandleFunc("/api/calibration", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")

		// Read the calibration file
		data, err := os.ReadFile("/data/imu.json")
		if err != nil {
			http.Error(w, fmt.Sprintf(`{"error":"Failed to read calibration file: %v"}`, err), http.StatusInternalServerError)
			return
		}

		// Serve the raw JSON
		w.Write(data)
	})

	// Yaw offset endpoint - GET to retrieve, POST to update
	http.HandleFunc("/api/yaw-offset", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")

		switch r.Method {
		case "GET":
			// Return current yaw offset
			yawOffsetMutex.RLock()
			offset := yawOffset
			yawOffsetMutex.RUnlock()

			json.NewEncoder(w).Encode(map[string]int{
				"yaw_offset": offset,
			})

		case "POST":
			// Update yaw offset
			var req struct {
				YawOffset int `json:"yaw_offset"`
			}
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				http.Error(w, fmt.Sprintf(`{"error":"Invalid request: %v"}`, err), http.StatusBadRequest)
				return
			}

			// Validate range
			if req.YawOffset < -180 || req.YawOffset > 180 {
				http.Error(w, `{"error":"Yaw offset must be between -180 and 180"}`, http.StatusBadRequest)
				return
			}

			// Update and save
			yawOffsetMutex.Lock()
			yawOffset = req.YawOffset
			yawOffsetMutex.Unlock()

			if err := saveYawOffset(req.YawOffset); err != nil {
				http.Error(w, fmt.Sprintf(`{"error":"Failed to save yaw offset: %v"}`, err), http.StatusInternalServerError)
				return
			}

			json.NewEncoder(w).Encode(map[string]interface{}{
				"success":    true,
				"yaw_offset": req.YawOffset,
			})

		default:
			http.Error(w, `{"error":"Method not allowed"}`, http.StatusMethodNotAllowed)
		}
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
    <p><a href="/calibration">Open Calibration Tool</a></p>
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
