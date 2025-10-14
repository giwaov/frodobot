package main

import (
	"bufio"
	"fmt"
	"log"
	"runtime"
	"strings"
	"sync"
	"time"

	"frodobot-server/estimation"
	"github.com/adrianmo/go-nmea"
	"github.com/tarm/serial"
)

// SatelliteSNR holds SNR data for a single satellite
type SatelliteSNR struct {
	SVPRNNumber int     `json:"prn"`       // Satellite PRN number
	SNR         int     `json:"snr"`       // Signal-to-Noise Ratio in dBHz
	Elevation   int     `json:"elevation"` // Elevation angle in degrees
	Azimuth     int     `json:"azimuth"`   // Azimuth angle in degrees
}

// GPS Data
type GPSData struct {
	Latitude   float64        // Latitude in decimal degrees
	Longitude  float64        // Longitude in decimal degrees
	Altitude   float64        // Altitude in meters
	Satellites int            // Number of satellites in use
	FixQuality int            // 0=Invalid, 1=GPS, 2=DGPS, 4=RTK Fixed, 5=RTK Float
	HDOP       float64        // Horizontal Dilution of Precision
	Signal     float64        // Signal strength 0-100% (based on avg SNR, max 50 dBHz)
	AvgSNR     float64        // Average SNR in dBHz
	SNRValues  []SatelliteSNR // Individual satellite SNR values
	Heading    float64        // GPS heading/Course Over Ground in degrees (0-360, only valid when moving)
	Speed      float64        // GPS speed in meters/second
	snrSum     float64        // Internal: sum of SNR values
	snrCount   int            // Internal: count of satellites with SNR
}

var (
	gpsSerialPort      *serial.Port
	gpsSerialPortMutex sync.Mutex
)

// Parse NMEA GGA sentence using go-nmea library
func parseGGA(sentence string) *GPSData {
	s, err := nmea.Parse(sentence)
	if err != nil {
		return nil
	}

	gga, ok := s.(nmea.GGA)
	if !ok {
		return nil
	}

	// Parse fix quality string to int
	// FixQuality values: "0"=Invalid, "1"=GPS fix, "2"=DGPS, "4"=RTK fixed, "5"=RTK float
	fixQuality := 0
	if gga.FixQuality != "" {
		fmt.Sscanf(gga.FixQuality, "%d", &fixQuality)
	}

	gps := &GPSData{
		Latitude:   gga.Latitude,
		Longitude:  gga.Longitude,
		Altitude:   gga.Altitude,
		Satellites: int(gga.NumSatellites),
		FixQuality: fixQuality,
		HDOP:       gga.HDOP,
	}

	return gps
}

// Parse NMEA GSV sentence for SNR values using go-nmea library
func parseGSV(sentence string, gpsData *GPSData) {
	s, err := nmea.Parse(sentence)
	if err != nil {
		return
	}

	gsv, ok := s.(nmea.GSV)
	if !ok {
		return
	}

	// Collect individual satellite SNR values
	for _, satInfo := range gsv.Info {
		if satInfo.SNR > 0 {
			gpsData.SNRValues = append(gpsData.SNRValues, SatelliteSNR{
				SVPRNNumber: int(satInfo.SVPRNNumber),
				SNR:         int(satInfo.SNR),
				Elevation:   int(satInfo.Elevation),
				Azimuth:     int(satInfo.Azimuth),
			})
			gpsData.snrSum += float64(satInfo.SNR)
			gpsData.snrCount++
		}
	}

	// Calculate average SNR and signal percentage
	if gpsData.snrCount > 0 {
		avgSNR := gpsData.snrSum / float64(gpsData.snrCount)
		gpsData.AvgSNR = avgSNR

		// Use 50 dBHz as max for realistic percentage (typical good signals are 30-50 dBHz)
		gpsData.Signal = (avgSNR / 50.0) * 100.0
		if gpsData.Signal > 100 {
			gpsData.Signal = 100
		}
	}
}

// Parse NMEA RMC sentence for heading and speed using go-nmea library
func parseRMC(sentence string, gpsData *GPSData) {
	s, err := nmea.Parse(sentence)
	if err != nil {
		return
	}

	rmc, ok := s.(nmea.RMC)
	if !ok {
		return
	}

	// Only update if we have valid data
	if rmc.Validity == "A" { // A = valid, V = invalid
		gpsData.Heading = rmc.Course   // Course Over Ground in degrees
		gpsData.Speed = rmc.Speed * 0.514444 // Convert knots to m/s
	}
}

// getGPSSerialPort returns the shared GPS serial port, opening it if needed
func getGPSSerialPort() (*serial.Port, error) {
	gpsSerialPortMutex.Lock()
	defer gpsSerialPortMutex.Unlock()

	if gpsSerialPort != nil {
		return gpsSerialPort, nil
	}

	config := &serial.Config{
		Name:        "/dev/ttyS2",
		Baud:        115200,
		ReadTimeout: time.Second * 1,
	}

	port, err := serial.OpenPort(config)
	if err != nil {
		return nil, err
	}

	gpsSerialPort = port
	log.Println("Opened GPS serial port /dev/ttyS2 (shared for NMEA read and RTCM write)")
	return gpsSerialPort, nil
}

// Start GPS reader (runs in background)
func startGPSReader(gpsData *GPSData, gpsMutex *sync.RWMutex) {
	port, err := getGPSSerialPort()
	if err != nil {
		log.Printf("Warning: Failed to open GPS port /dev/ttyS2: %v", err)
		return
	}

	log.Println("GPS reader started on /dev/ttyS2")

	go func() {
		// Catch and log any panics that would crash the GPS reader
		defer func() {
			if r := recover(); r != nil {
				log.Printf("GPS reader goroutine CRASHED: %v", r)
				// Log stack trace
				buf := make([]byte, 4096)
				n := runtime.Stack(buf, false)
				log.Printf("GPS reader stack trace:\n%s", buf[:n])
			}
		}()

		scanner := bufio.NewScanner(port)

		// Temporary GPS data to accumulate SNR from multiple GSV sentences
		var tempGPS GPSData

		// Track updates for diagnostics
		updateCount := 0
		lastLogTime := time.Now()
		lastFixQuality := -1

		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())

			// Skip empty lines
			if line == "" {
				continue
			}

			// Parse GGA for position (handles both GNGGA and GPGGA)
			if strings.Contains(line, "GGA") {
				if gps := parseGGA(line); gps != nil {
					gpsMutex.Lock()
					gpsData.Latitude = gps.Latitude
					gpsData.Longitude = gps.Longitude
					gpsData.Altitude = gps.Altitude
					gpsData.Satellites = gps.Satellites
					gpsData.FixQuality = gps.FixQuality
					gpsData.HDOP = gps.HDOP
					// Copy SNR data from tempGPS
					if tempGPS.snrCount > 0 {
						gpsData.Signal = tempGPS.Signal
						gpsData.AvgSNR = tempGPS.AvgSNR
						gpsData.SNRValues = make([]SatelliteSNR, len(tempGPS.SNRValues))
						copy(gpsData.SNRValues, tempGPS.SNRValues)
					}
					// Copy heading and speed from tempGPS
					gpsData.Heading = tempGPS.Heading
					gpsData.Speed = tempGPS.Speed
					gpsMutex.Unlock()

					updateCount++

					// Log fix quality changes or periodic updates
					if gps.FixQuality != lastFixQuality {
						log.Printf("GPS fix quality changed: %d → %d (sats=%d, lat=%.6f, lon=%.6f)",
							lastFixQuality, gps.FixQuality, gps.Satellites, gps.Latitude, gps.Longitude)
						lastFixQuality = gps.FixQuality
					} else if time.Since(lastLogTime) > 30*time.Second && gps.FixQuality > 0 {
						log.Printf("GPS update: fix=%d, sats=%d, lat=%.6f, lon=%.6f, HDOP=%.2f (%.0f updates/30s)",
							gps.FixQuality, gps.Satellites, gps.Latitude, gps.Longitude, gps.HDOP, float64(updateCount)*30.0/time.Since(lastLogTime).Seconds())
						lastLogTime = time.Now()
						updateCount = 0
					}

					// Update state estimator with GPS measurement
					// Calculate HPE (Horizontal Position Error) from HDOP
					// HPE = HDOP × UERE (User Equivalent Range Error)
					uere := getUERE(gps.FixQuality)
					hpe := gps.HDOP * uere

					if !stateEstimator.IsInitialized() {
						// Initialize with first GPS fix
						stateEstimator.InitializeWithGPS(estimation.GPSMeasurement{
							Lat:        gps.Latitude,
							Lon:        gps.Longitude,
							Alt:        gps.Altitude,
							HPE:        hpe,
							FixQuality: gps.FixQuality,
							Timestamp:  time.Now(),
						})
						log.Printf("State estimator initialized at lat=%.6f, lon=%.6f (fix quality %d)",
							gps.Latitude, gps.Longitude, gps.FixQuality)
					} else {
						// Correct with GPS measurement
						stateEstimator.CorrectWithGPS(estimation.GPSMeasurement{
							Lat:        gps.Latitude,
							Lon:        gps.Longitude,
							Alt:        gps.Altitude,
							HPE:        hpe,
							FixQuality: gps.FixQuality,
							Timestamp:  time.Now(),
						})
					}

					// Reset tempGPS for next GSV cycle
					tempGPS = GPSData{}
				}
			}

			// Parse RMC for heading and speed (handles both GNRMC and GPRMC)
			if strings.Contains(line, "RMC") {
				parseRMC(line, &tempGPS)
			}

			// Parse GSV for signal quality (SNR)
			if strings.Contains(line, "GSV") {
				parseGSV(line, &tempGPS)
			}
		}

		// Scanner exited - check for errors
		if err := scanner.Err(); err != nil {
			log.Printf("GPS reader error: %v", err)
		} else {
			log.Printf("GPS reader exited (EOF or port closed)")
		}
	}()
}
