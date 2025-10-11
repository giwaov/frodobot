package main

import (
	"encoding/json"
	"log"
	"os"
	"time"
)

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

// Persist calibration data to /data/imu.json
func persistCalibration(packet *UCPPacket) {
	// Read existing calibration file
	existingData, err := os.ReadFile("/data/imu.json")
	if err != nil {
		log.Printf("Failed to read /data/imu.json for update: %v", err)
		return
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
		log.Printf("Failed to parse /data/imu.json: %v", err)
		return
	}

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
		return
	}

	if err := os.WriteFile("/data/imu.json", updatedData, 0644); err != nil {
		log.Printf("Failed to write updated calibration to /data/imu.json: %v", err)
		return
	}

	log.Printf("Successfully saved calibration to /data/imu.json")
}

// Save magnetometer calibration to file (called from WebSocket command)
func saveMagCalibration(magBiasX, magBiasY, magBiasZ uint16) error {
	// Read existing calibration file to preserve acc/gyro values
	existingData, err := os.ReadFile("/data/imu.json")
	if err != nil {
		return err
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
		return err
	}

	// Update only magnetometer values
	calData.MX = int16(magBiasX)
	calData.MY = int16(magBiasY)
	calData.MZ = int16(magBiasZ)

	// Write back to file with proper formatting
	updatedData, err := json.MarshalIndent(calData, "", "\t")
	if err != nil {
		return err
	}

	if err := os.WriteFile("/data/imu.json", updatedData, 0644); err != nil {
		return err
	}

	log.Printf("Magnetometer calibration persisted to /data/imu.json: [%d, %d, %d]", calData.MX, calData.MY, calData.MZ)
	return nil
}

// Read calibration data from file
func readCalibration() (*UCPCalibrationData, error) {
	data, err := os.ReadFile("/data/imu.json")
	if err != nil {
		return nil, err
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
		return nil, err
	}

	return &UCPCalibrationData{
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
	}, nil
}
