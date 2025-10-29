package main

import (
	"bufio"
	"fmt"
	"log"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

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
	GPSTime    time.Time      // UTC time from GPS
	TimeValid  bool           // Whether GPS time is valid
	snrSum     float64        // Internal: sum of SNR values
	snrCount   int            // Internal: count of satellites with SNR
}

var (
	gpsSerialPort      *serial.Port
	gpsSerialPortMutex sync.Mutex

	// Time sync state (process-level)
	timeSyncStartTime    time.Time
	timeSyncDone         bool
	lastSyncedFixQuality int
	timeSyncMutex        sync.Mutex

	// Chrony NTP shared memory
	chronySHM     *chronySHMSegment
	chronySHMAddr uintptr
)

// chronySHMSegment represents the Chrony shared memory structure for GPS time reference
// This matches the layout expected by Chrony's SHM refclock driver (struct shmTime)
type chronySHMSegment struct {
	mode                  int32 // 0 = invalid, 1 = valid
	count                 int32 // incremented on each update
	clockTimeStampSec     int32 // GPS time seconds since Unix epoch (time_t on ARM32)
	clockTimeStampUSec    int32 // GPS time microseconds
	receiveTimeStampSec   int32 // System time seconds when GPS time was received
	receiveTimeStampUSec  int32 // System time microseconds
	leap                  int32 // leap second indicator (0 = none)
	precision             int32 // time precision in nanoseconds
	nsamples              int32 // number of samples
	valid                 int32 // 0 = invalid, 1 = valid (volatile in C)
	clockTimeStampNSec    int32 // GPS time nanoseconds
	receiveTimeStampNSec  int32 // System time nanoseconds
	dummy                 [8]int32 // padding to match Chrony's structure (80 bytes total)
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

		// Extract UTC time from GPS
		if rmc.Time.Valid && rmc.Date.Valid {
			// Use current year as reference for nmea.DateTime
			gpsData.GPSTime = nmea.DateTime(time.Now().Year(), rmc.Date, rmc.Time)
			gpsData.TimeValid = true
		}
	}
}

// setSystemTime sets the system clock using the date command
func setSystemTime(gpsTime time.Time) error {
	// Format time as "YYYY-MM-DD HH:MM:SS"
	timeStr := gpsTime.UTC().Format("2006-01-02 15:04:05")
	cmd := exec.Command("date", "-s", timeStr)
	return cmd.Run()
}

// syncSystemTimeFromGPS synchronizes system time from GPS with intelligent logic:
// - Waits up to 5 minutes from process start for best fix quality
// - Syncs exactly once per process (never syncs again after first sync)
func syncSystemTimeFromGPS(gpsTime time.Time, fixQuality int) {
	timeSyncMutex.Lock()
	defer timeSyncMutex.Unlock()

	// If already synced, do nothing
	if timeSyncDone {
		return
	}

	// Initialize start time on first call
	if timeSyncStartTime.IsZero() {
		timeSyncStartTime = time.Now()
		log.Println("GPS time sync: Waiting up to 5 minutes for best fix quality...")
	}

	// Check if GPS has valid fix
	if fixQuality == 0 {
		return // No GPS fix yet
	}

	// Track the best fix quality we've seen
	if fixQuality > lastSyncedFixQuality {
		lastSyncedFixQuality = fixQuality
	}

	// Calculate time since sync started
	elapsed := time.Since(timeSyncStartTime)

	// Sync once the 5-minute window has elapsed
	if elapsed >= 5*time.Minute {
		if err := setSystemTime(gpsTime); err != nil {
			log.Printf("GPS time sync: Failed to set system time: %v", err)
		} else {
			log.Printf("GPS time sync: System time synchronized to %s UTC (fix quality %d)",
				gpsTime.UTC().Format("2006-01-02 15:04:05"), lastSyncedFixQuality)
			timeSyncDone = true
		}
	}
}

// initChronySHM initializes shared memory segment for Chrony NTP server
// Creates System V shared memory that Chrony can read to use GPS as time reference
func initChronySHM() error {
	// System V shared memory key for Chrony SHM unit 0
	// 'NTP0' = 0x4e545030
	const shmKey = 0x4e545030

	// Get or create shared memory segment
	// IPC_CREAT = 01000 (octal) = 0x200 (create if doesn't exist)
	const IPC_CREAT = 0x200
	shmid, _, errno := syscall.Syscall(
		syscall.SYS_SHMGET,
		uintptr(shmKey),
		unsafe.Sizeof(chronySHMSegment{}),
		0600|IPC_CREAT, // 0600 to match Chrony's default permissions
	)

	if int(shmid) == -1 {
		return fmt.Errorf("shmget failed: %v", errno)
	}

	// Attach to shared memory
	addr, _, errno := syscall.Syscall(
		syscall.SYS_SHMAT,
		shmid,
		0,
		0,
	)

	if int(addr) == -1 {
		return fmt.Errorf("shmat failed: %v", errno)
	}

	// Store pointer and address
	chronySHMAddr = addr
	chronySHM = (*chronySHMSegment)(unsafe.Pointer(addr))

	// Initialize to invalid state
	chronySHM.mode = 0
	chronySHM.count = 0
	chronySHM.valid = 0

	log.Println("Chrony shared memory initialized (SHM segment 0 for NTP)")
	return nil
}

// updateChronySHM updates the shared memory with current GPS time
// This is called each time we receive a valid GPS time from RMC sentences
func updateChronySHM(gpsTime time.Time, fixQuality int) {
	if chronySHM == nil {
		return // Shared memory not initialized
	}

	// Only update if GPS has valid fix
	if fixQuality == 0 {
		chronySHM.mode = 0  // Mark as invalid
		chronySHM.valid = 0 // Mark invalid
		return
	}

	systemTime := time.Now()

	// Atomic update sequence (mark invalid during update)
	chronySHM.count++
	chronySHM.mode = 0   // Invalid during update
	chronySHM.valid = 0  // Mark invalid

	// Set GPS clock timestamp (seconds + microseconds + nanoseconds)
	chronySHM.clockTimeStampSec = int32(gpsTime.Unix())
	chronySHM.clockTimeStampUSec = int32(gpsTime.Nanosecond() / 1000)
	chronySHM.clockTimeStampNSec = int32(gpsTime.Nanosecond() % 1000)

	// Set system receive timestamp (seconds + microseconds + nanoseconds)
	chronySHM.receiveTimeStampSec = int32(systemTime.Unix())
	chronySHM.receiveTimeStampUSec = int32(systemTime.Nanosecond() / 1000)
	chronySHM.receiveTimeStampNSec = int32(systemTime.Nanosecond() % 1000)

	// Set leap second indicator
	chronySHM.leap = 0 // No leap second

	// Set precision based on fix quality (in nanoseconds)
	// RTK Fixed: 50ns, RTK Float: 100ns, DGPS: 500ns, GPS: 1ms
	switch fixQuality {
	case 4: // RTK Fixed
		chronySHM.precision = 50 // 50 nanoseconds
	case 5: // RTK Float
		chronySHM.precision = 100 // 100 nanoseconds
	case 2: // DGPS
		chronySHM.precision = 500 // 500 nanoseconds
	default: // Standard GPS
		chronySHM.precision = 1000000 // 1 millisecond
	}

	// Set nsamples (always 1 for GPS)
	chronySHM.nsamples = 1

	// Mark valid
	chronySHM.mode = 1
	chronySHM.valid = 1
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

// GPS reader function (runs continuously, supervised)
func gpsReaderLoop(gpsData *GPSData, gpsMutex *sync.RWMutex) {
	port, err := getGPSSerialPort()
	if err != nil {
		log.Printf("Warning: Failed to open GPS port /dev/ttyS2: %v", err)
		time.Sleep(5 * time.Second) // Wait before supervisor retries
		return
	}

	log.Println("GPS reader started on /dev/ttyS2")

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

					// Synchronize system time from GPS if we have valid time
					if tempGPS.TimeValid && gps.FixQuality > 0 {
						syncSystemTimeFromGPS(tempGPS.GPSTime, gps.FixQuality)

						// Update Chrony shared memory for NTP server
						updateChronySHM(tempGPS.GPSTime, gps.FixQuality)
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
}

// Start GPS reader with supervision
func startGPSReader(gpsData *GPSData, gpsMutex *sync.RWMutex) {
	SupervisedGoroutine("GPS reader", func() {
		gpsReaderLoop(gpsData, gpsMutex)
	}, 30*time.Second)
}
