package main

import (
	"encoding/json"
	"io"
	"log"
	"os"
	"time"

	"frodobot-server/estimation"
	"github.com/tarm/serial"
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

	// Retry opening serial port with exponential backoff
	// This handles race conditions with frodobot.bin at boot
	var port *serial.Port
	var err error
	maxRetries := 10
	retryDelay := 500 * time.Millisecond

	for attempt := 1; attempt <= maxRetries; attempt++ {
		port, err = serial.OpenPort(config)
		if err == nil {
			break // Success!
		}

		if attempt < maxRetries {
			log.Printf("Failed to open /dev/ttyS0 (attempt %d/%d): %v - retrying in %v...",
				attempt, maxRetries, err, retryDelay)
			time.Sleep(retryDelay)
			retryDelay = retryDelay * 2 // Exponential backoff (500ms, 1s, 2s, 4s, 8s...)
			if retryDelay > 5*time.Second {
				retryDelay = 5 * time.Second // Cap at 5 seconds
			}
		} else {
			log.Fatalf("Failed to open serial port after %d attempts: %v", maxRetries, err)
		}
	}

	// Store serial port for command sending
	serialPortMutex.Lock()
	serialPort = port
	serialPortMutex.Unlock()

	log.Println("Serial port /dev/ttyS0 opened successfully")

	// Start UCP telemetry reader with supervision
	SupervisedGoroutine("UCP telemetry reader", func() {
		ucpTelemetryReaderLoop(port)
	}, 30*time.Second)

	// Start GPS reader
	startGPSReader(&currentGPS, &gpsMutex)
}

// UCP telemetry reader loop (runs continuously, supervised)
func ucpTelemetryReaderLoop(port *serial.Port) {
	defer port.Close()

	log.Println("UCP telemetry reader started on /dev/ttyS0")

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
			handleCalibrationRequest(port)
		} else if packet.Telemetry != nil {
			handleTelemetryPacket(packet.Telemetry, packetCount)
		} else if packet.Calibration != nil {
			handleCalibrationData(port, packet)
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

	// Should never reach here unless port is closed
	log.Println("UCP telemetry reader exited (port closed)")
}

// Handle calibration request from STM32
func handleCalibrationRequest(port io.Writer) {
	log.Printf("Received calibration request from STM32, reading /data/imu.json...")

	// Read calibration file
	calData, err := os.ReadFile("/data/imu.json")
	if err != nil {
		log.Printf("Failed to read calibration file: %v", err)
		return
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
		return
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
}

// Handle telemetry packet from STM32
func handleTelemetryPacket(telem *UCPTelemetry, packetCount int) {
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

	// Update wheel odometry with motor RPM
	// RPM array: [FL, FR, BL, BR] - we use FL and FR for differential drive
	rpmFL := float64(telem.RPM[0])
	rpmFR := float64(telem.RPM[1])
	wheelOdometry.Update(rpmFL, rpmFR)

	// Update state estimator with odometry prediction
	if stateEstimator.IsInitialized() {
		odom := wheelOdometry.GetOdometry()
		_, _, yaw := ahrsFilter.GetEulerAngles()
		heading := yaw * 0.0174533 // Convert to radians

		stateEstimator.PredictWithOdometry(
			estimation.OdometryMeasurement{
				LinearVel:  odom.LinearVel,
				AngularVel: odom.AngularVel,
				Timestamp:  odom.Timestamp,
			},
			heading,
		)
	}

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
}

// Handle calibration data from STM32
func handleCalibrationData(port io.Writer, packet *UCPPacket) {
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
	persistCalibration(packet)
}
