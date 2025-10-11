package main

import (
	"bufio"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/adrianmo/go-nmea"
	"github.com/tarm/serial"
)

// GPS Data
type GPSData struct {
	Latitude   float64
	Longitude  float64
	Satellites int
	Signal     float64 // 0-100% (average SNR)
	snrSum     float64 // Internal: sum of SNR values
	snrCount   int     // Internal: count of satellites with SNR
}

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

	gps := &GPSData{
		Latitude:   gga.Latitude,
		Longitude:  gga.Longitude,
		Satellites: int(gga.NumSatellites),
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

	// Accumulate SNR from all visible satellites in this sentence
	for _, satInfo := range gsv.Info {
		if satInfo.SNR > 0 {
			gpsData.snrSum += float64(satInfo.SNR)
			gpsData.snrCount++
		}
	}

	// Calculate average SNR as percentage (SNR ranges 0-99 dBHz)
	if gpsData.snrCount > 0 {
		avgSNR := gpsData.snrSum / float64(gpsData.snrCount)
		gpsData.Signal = (avgSNR / 99.0) * 100.0
		if gpsData.Signal > 100 {
			gpsData.Signal = 100
		}
	}
}

// Start GPS reader (runs in background)
func startGPSReader(gpsData *GPSData, gpsMutex *sync.RWMutex) {
	config := &serial.Config{
		Name:        "/dev/ttyS2",
		Baud:        115200,
		ReadTimeout: time.Second * 1,
	}

	port, err := serial.OpenPort(config)
	if err != nil {
		log.Printf("Warning: Failed to open GPS port /dev/ttyS2: %v", err)
		return
	}

	log.Println("GPS reader started on /dev/ttyS2")

	go func() {
		defer port.Close()
		scanner := bufio.NewScanner(port)

		// Temporary GPS data to accumulate SNR from multiple GSV sentences
		var tempGPS GPSData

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
					gpsData.Satellites = gps.Satellites
					// Copy SNR data from tempGPS
					if tempGPS.snrCount > 0 {
						gpsData.Signal = tempGPS.Signal
					}
					gpsMutex.Unlock()
				}
			}

			// Parse GSV for signal quality (SNR)
			if strings.Contains(line, "GSV") {
				parseGSV(line, &tempGPS)
			}
		}
	}()
}
