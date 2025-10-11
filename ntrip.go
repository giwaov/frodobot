package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"log"
	"math"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/go-gnss/rtcm/rtcm3"
)

// NTRIPClient manages the NTRIP connection and RTCM injection
type NTRIPClient struct {
	config      *RTKConfig
	configMutex sync.RWMutex
	httpClient  *http.Client
	cancel      context.CancelFunc
	status      *NTRIPStatus
	statusMutex sync.RWMutex
	lastGGASent time.Time
}

// NTRIPStatus tracks the current state of the NTRIP connection
type NTRIPStatus struct {
	Connected         bool      `json:"connected"`
	Enabled           bool      `json:"enabled"`
	Host              string    `json:"host"`
	Port              int       `json:"port"`
	Mountpoint        string    `json:"mountpoint"`
	LastConnected     time.Time `json:"last_connected"`
	LastError         string    `json:"last_error"`
	BytesReceived     int64     `json:"bytes_received"`
	LastDataTime      time.Time `json:"last_data_time"`
	RTCMMessageRate   float64   `json:"rtcm_message_rate"` // messages per second
	BaseStationLat    float64   `json:"base_station_lat"`  // Base station latitude
	BaseStationLon    float64   `json:"base_station_lon"`  // Base station longitude
	BaseStationAlt    float64   `json:"base_station_alt"`  // Base station altitude (meters)
	BaseStationDist   float64   `json:"base_station_dist"` // Distance to base station (km)
	BaseStationID     string    `json:"base_station_id"`   // Base station identifier
	BaseStationFound  bool      `json:"base_station_found"` // Whether we've found the base station
}

var (
	ntripClient      *NTRIPClient
	ntripClientMutex sync.Mutex
)

// NewNTRIPClient creates a new NTRIP client
func NewNTRIPClient(config *RTKConfig) (*NTRIPClient, error) {
	client := &NTRIPClient{
		config: config,
		httpClient: &http.Client{
			// No timeout for NTRIP - it's a long-lived streaming connection
			Timeout: 0,
		},
		status: &NTRIPStatus{
			Enabled:    config.Enabled,
			Host:       config.Host,
			Port:       config.Port,
			Mountpoint: config.Mountpoint,
		},
	}

	return client, nil
}

// Start begins the NTRIP client connection
func (c *NTRIPClient) Start() {
	c.configMutex.RLock()
	if !c.config.Enabled {
		c.configMutex.RUnlock()
		log.Println("NTRIP client disabled in configuration")
		return
	}
	c.configMutex.RUnlock()

	ctx, cancel := context.WithCancel(context.Background())
	c.cancel = cancel

	go c.run(ctx)
	log.Println("NTRIP client started")
}

// Stop stops the NTRIP client
func (c *NTRIPClient) Stop() {
	if c.cancel != nil {
		c.cancel()
	}
	log.Println("NTRIP client stopped")
}

// run is the main NTRIP client loop
func (c *NTRIPClient) run(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		default:
			if err := c.connect(ctx); err != nil {
				c.updateStatus(func(s *NTRIPStatus) {
					s.Connected = false
					s.LastError = err.Error()
				})
				log.Printf("NTRIP connection error: %v", err)

				// Wait before reconnecting
				c.configMutex.RLock()
				reconnectInterval := time.Duration(c.config.ReconnectIntervalSeconds) * time.Second
				c.configMutex.RUnlock()

				select {
				case <-ctx.Done():
					return
				case <-time.After(reconnectInterval):
					continue
				}
			}
		}
	}
}

// connect establishes connection to NTRIP caster and streams RTCM data
func (c *NTRIPClient) connect(ctx context.Context) error {
	c.configMutex.RLock()
	host := c.config.Host
	port := c.config.Port
	mountpoint := c.config.Mountpoint
	username := c.config.Username
	password := c.config.Password
	ggaInterval := time.Duration(c.config.GGAIntervalSeconds) * time.Second
	c.configMutex.RUnlock()

	log.Printf("Connecting to NTRIP caster: %s:%d/%s", host, port, mountpoint)

	// Use raw TCP connection for bidirectional communication
	addr := fmt.Sprintf("%s:%d", host, port)
	conn, err := net.DialTimeout("tcp", addr, 10*time.Second)
	if err != nil {
		return fmt.Errorf("failed to connect to NTRIP caster: %v", err)
	}
	defer conn.Close()

	// Build HTTP GET request manually
	authHeader := ""
	if username != "" {
		auth := base64.StdEncoding.EncodeToString([]byte(username + ":" + password))
		authHeader = fmt.Sprintf("Authorization: Basic %s\r\n", auth)
	}

	request := fmt.Sprintf(
		"GET /%s HTTP/1.1\r\n"+
			"Host: %s\r\n"+
			"User-Agent: NTRIP frodobot/1.0\r\n"+
			"Ntrip-Version: Ntrip/2.0\r\n"+
			"%s"+
			"Accept: */*\r\n"+
			"Connection: close\r\n"+
			"\r\n",
		mountpoint, host, authHeader)

	// Send request
	if _, err := conn.Write([]byte(request)); err != nil {
		return fmt.Errorf("failed to send NTRIP request: %v", err)
	}

	// Read HTTP response header
	reader := bufio.NewReader(conn)
	statusLine, err := reader.ReadString('\n')
	if err != nil {
		return fmt.Errorf("failed to read response: %v", err)
	}

	// Check HTTP status
	if !strings.Contains(statusLine, "200") {
		return fmt.Errorf("NTRIP caster returned: %s", strings.TrimSpace(statusLine))
	}

	// Skip remaining headers until blank line
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			return fmt.Errorf("failed to read headers: %v", err)
		}
		if line == "\r\n" || line == "\n" {
			break
		}
	}

	log.Printf("Connected to NTRIP caster: %s:%d/%s", host, port, mountpoint)
	c.updateStatus(func(s *NTRIPStatus) {
		s.Connected = true
		s.LastConnected = time.Now()
		s.LastError = ""
	})

	// Start GGA sender in background (with access to the connection)
	ggaCtx, ggaCancel := context.WithCancel(ctx)
	defer ggaCancel()
	go c.sendGGAPeriodicallyToConn(ggaCtx, conn, ggaInterval)

	// Read RTCM data and inject into GPS
	return c.readAndInjectRTCM(ctx, reader)
}

// readAndInjectRTCM reads RTCM data from NTRIP stream and injects into GPS
func (c *NTRIPClient) readAndInjectRTCM(ctx context.Context, rtcmStream io.Reader) error {
	reader := bufio.NewReader(rtcmStream)
	buffer := make([]byte, 4096)
	messageCount := int64(0)
	startTime := time.Now()

	// RTCM parsing buffer
	rtcmBuffer := make([]byte, 0, 8192)

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
			n, err := reader.Read(buffer)
			if err != nil {
				if err == io.EOF {
					return fmt.Errorf("NTRIP stream closed by server")
				}
				return fmt.Errorf("error reading RTCM data: %v", err)
			}

			if n > 0 {
				// Add to RTCM buffer for parsing
				rtcmBuffer = append(rtcmBuffer, buffer[:n]...)

				// Try to parse RTCM messages from buffer
				c.parseRTCMMessages(&rtcmBuffer)

				// Write RTCM data to GPS serial port (using shared port)
				port, err := getGPSSerialPort()
				if err != nil {
					log.Printf("Warning: Failed to get GPS port for RTCM injection: %v", err)
					continue
				}

				gpsSerialPortMutex.Lock()
				if _, err := port.Write(buffer[:n]); err != nil {
					log.Printf("Warning: Failed to inject RTCM data to GPS: %v", err)
				}
				gpsSerialPortMutex.Unlock()

				// Update statistics
				messageCount++
				c.updateStatus(func(s *NTRIPStatus) {
					s.BytesReceived += int64(n)
					s.LastDataTime = time.Now()

					// Calculate message rate
					elapsed := time.Since(startTime).Seconds()
					if elapsed > 0 {
						s.RTCMMessageRate = float64(messageCount) / elapsed
					}
				})

				// Log every 100 messages
				if messageCount%100 == 0 {
					log.Printf("NTRIP: Received and injected %d RTCM messages (%.1f msg/s)",
						messageCount, float64(messageCount)/time.Since(startTime).Seconds())
				}

				// Prevent buffer from growing indefinitely
				if len(rtcmBuffer) > 4096 {
					rtcmBuffer = rtcmBuffer[len(rtcmBuffer)-2048:]
				}
			}
		}
	}
}

// sendGGAPeriodicallyToConn sends GGA position updates to NTRIP caster via TCP connection
func (c *NTRIPClient) sendGGAPeriodicallyToConn(ctx context.Context, conn net.Conn, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			// Get current GPS position
			gpsMutex.RLock()
			lat := currentGPS.Latitude
			lon := currentGPS.Longitude
			alt := currentGPS.Altitude
			sats := currentGPS.Satellites
			gpsMutex.RUnlock()

			// Only send GGA if we have a valid position
			if lat != 0 || lon != 0 {
				gga := generateGGA(lat, lon, alt, sats)

				// Send GGA to NTRIP caster
				_, err := conn.Write([]byte(gga + "\r\n"))
				if err != nil {
					log.Printf("Warning: Failed to send GGA to NTRIP caster: %v", err)
					return
				}

				c.lastGGASent = time.Now()
				log.Printf("GGA sent to caster: %s", gga)
			}
		}
	}
}

// generateGGA creates a GGA NMEA sentence from position data
func generateGGA(lat, lon, alt float64, numSats int) string {
	now := time.Now().UTC()

	// Convert decimal degrees to NMEA format (DDMM.MMMM)
	latDeg := int(math.Abs(lat))
	latMin := (math.Abs(lat) - float64(latDeg)) * 60.0
	latDir := "N"
	if lat < 0 {
		latDir = "S"
	}

	lonDeg := int(math.Abs(lon))
	lonMin := (math.Abs(lon) - float64(lonDeg)) * 60.0
	lonDir := "E"
	if lon < 0 {
		lonDir = "W"
	}

	// Format: $GNGGA,HHMMSS.ss,LLLL.LLLL,N,YYYYY.YYYY,W,Q,NN,H.H,AAA.A,M,GGG.G,M,S.S,RRRR*CC
	sentence := fmt.Sprintf("$GNGGA,%02d%02d%06.2f,%02d%08.5f,%s,%03d%08.5f,%s,1,%02d,1.0,%.1f,M,0.0,M,,",
		now.Hour(), now.Minute(), float64(now.Second())+float64(now.Nanosecond())/1e9,
		latDeg, latMin, latDir,
		lonDeg, lonMin, lonDir,
		numSats, alt)

	// Calculate checksum
	checksum := byte(0)
	for i := 1; i < len(sentence); i++ {
		checksum ^= sentence[i]
	}

	return fmt.Sprintf("%s*%02X", sentence, checksum)
}

// updateStatus safely updates the NTRIP status
func (c *NTRIPClient) updateStatus(fn func(*NTRIPStatus)) {
	c.statusMutex.Lock()
	defer c.statusMutex.Unlock()
	fn(c.status)
}

// GetStatus returns a copy of the current NTRIP status
func (c *NTRIPClient) GetStatus() NTRIPStatus {
	c.statusMutex.RLock()
	defer c.statusMutex.RUnlock()
	return *c.status
}

// UpdateConfig updates the NTRIP configuration and restarts if needed
func (c *NTRIPClient) UpdateConfig(newConfig *RTKConfig) error {
	c.configMutex.Lock()
	defer c.configMutex.Unlock()

	oldEnabled := c.config.Enabled
	c.config = newConfig

	c.updateStatus(func(s *NTRIPStatus) {
		s.Enabled = newConfig.Enabled
		s.Host = newConfig.Host
		s.Port = newConfig.Port
		s.Mountpoint = newConfig.Mountpoint
	})

	// Restart if enabling or if configuration changed while enabled
	if newConfig.Enabled && !oldEnabled {
		// Starting for the first time
		go c.Start()
		log.Println("NTRIP client enabled and starting")
	} else if !newConfig.Enabled && oldEnabled {
		// Stopping
		c.Stop()
		log.Println("NTRIP client disabled and stopped")
	} else if newConfig.Enabled {
		// Restart with new config
		c.Stop()
		time.Sleep(500 * time.Millisecond)
		go c.Start()
		log.Println("NTRIP client restarting with new configuration")
	}

	return nil
}

// initNTRIPClient initializes the global NTRIP client
func initNTRIPClient(config *RTKConfig) error {
	ntripClientMutex.Lock()
	defer ntripClientMutex.Unlock()

	if ntripClient != nil {
		ntripClient.Stop()
	}

	client, err := NewNTRIPClient(config)
	if err != nil {
		return fmt.Errorf("failed to create NTRIP client: %v", err)
	}

	ntripClient = client

	if config.Enabled {
		client.Start()
	}

	return nil
}

// parseRTCMMessages scans buffer for RTCM3 messages and processes them using go-gnss/rtcm library
func (c *NTRIPClient) parseRTCMMessages(buffer *[]byte) {
	// Create a reader from the buffer
	reader := bufio.NewReader(bytes.NewReader(*buffer))

	for {
		// Try to deserialize a frame
		frame, err := rtcm3.DeserializeFrame(reader)
		if err != nil {
			// No more complete frames in buffer
			break
		}

		// Check message type
		msgNum := frame.MessageNumber()

		// Process base station position messages
		if msgNum == 1005 {
			msg := rtcm3.DeserializeMessage1005(frame.Payload)
			c.handleMessage1005(&msg)
		} else if msgNum == 1006 {
			msg := rtcm3.DeserializeMessage1006(frame.Payload)
			c.handleMessage1006(&msg)
		}
	}

	// Clear the buffer since we processed all complete frames
	*buffer = (*buffer)[:0]
}

// handleMessage1005 processes RTCM Message 1005 (base station position without antenna height)
func (c *NTRIPClient) handleMessage1005(msg *rtcm3.Message1005) {
	// Extract ECEF coordinates (in units of 0.0001m, convert to meters)
	x := float64(msg.ReferencePointX) * 0.0001
	y := float64(msg.ReferencePointY) * 0.0001
	z := float64(msg.ReferencePointZ) * 0.0001

	// Convert ECEF to Lat/Lon/Alt
	lat, lon, alt := ecefToLatLonAlt(x, y, z)

	// Calculate distance from current rover position
	gpsMutex.RLock()
	roverLat := currentGPS.Latitude
	roverLon := currentGPS.Longitude
	gpsMutex.RUnlock()

	distance := 0.0
	if roverLat != 0 || roverLon != 0 {
		distance = haversine_distance(roverLat, roverLon, lat, lon)
	}

	// Update status
	c.updateStatus(func(s *NTRIPStatus) {
		if !s.BaseStationFound {
			log.Printf("Base station found! ID=%d, Location: %.6f°N, %.6f°W, Altitude: %.1fm, Distance: %.1f km",
				msg.ReferenceStationId, lat, lon, alt, distance)
		}
		s.BaseStationLat = lat
		s.BaseStationLon = lon
		s.BaseStationAlt = alt
		s.BaseStationDist = distance
		s.BaseStationID = fmt.Sprintf("%d", msg.ReferenceStationId)
		s.BaseStationFound = true
	})
}

// handleMessage1006 processes RTCM Message 1006 (base station position with antenna height)
func (c *NTRIPClient) handleMessage1006(msg *rtcm3.Message1006) {
	// Extract ECEF coordinates (in units of 0.0001m, convert to meters)
	x := float64(msg.ReferencePointX) * 0.0001
	y := float64(msg.ReferencePointY) * 0.0001
	z := float64(msg.ReferencePointZ) * 0.0001

	// Convert ECEF to Lat/Lon/Alt
	lat, lon, alt := ecefToLatLonAlt(x, y, z)

	// Calculate distance from current rover position
	gpsMutex.RLock()
	roverLat := currentGPS.Latitude
	roverLon := currentGPS.Longitude
	gpsMutex.RUnlock()

	distance := 0.0
	if roverLat != 0 || roverLon != 0 {
		distance = haversine_distance(roverLat, roverLon, lat, lon)
	}

	// Antenna height in units of 0.0001m
	antennaHeight := float64(msg.AntennaHeight) * 0.0001

	// Update status
	c.updateStatus(func(s *NTRIPStatus) {
		if !s.BaseStationFound {
			log.Printf("Base station found! ID=%d, Location: %.6f°N, %.6f°W, Altitude: %.1fm (Antenna: %.3fm), Distance: %.1f km",
				msg.ReferenceStationId, lat, lon, alt, antennaHeight, distance)
		}
		s.BaseStationLat = lat
		s.BaseStationLon = lon
		s.BaseStationAlt = alt
		s.BaseStationDist = distance
		s.BaseStationID = fmt.Sprintf("%d", msg.ReferenceStationId)
		s.BaseStationFound = true
	})
}

// ecefToLatLonAlt converts ECEF coordinates to geodetic coordinates (WGS84)
func ecefToLatLonAlt(x, y, z float64) (lat, lon, alt float64) {
	// WGS84 ellipsoid parameters
	const (
		a  = 6378137.0      // Semi-major axis (meters)
		f  = 1.0 / 298.257223563 // Flattening
		e2 = 2*f - f*f      // First eccentricity squared
	)

	// Longitude (simple)
	lon = math.Atan2(y, x) * 180.0 / math.Pi

	// Iterative latitude calculation
	p := math.Sqrt(x*x + y*y)
	lat = math.Atan2(z, p*(1-e2))

	for i := 0; i < 10; i++ {
		sinLat := math.Sin(lat)
		N := a / math.Sqrt(1-e2*sinLat*sinLat)
		newLat := math.Atan2(z+e2*N*sinLat, p)
		if math.Abs(newLat-lat) < 1e-12 {
			lat = newLat
			break
		}
		lat = newLat
	}

	// Altitude
	sinLat := math.Sin(lat)
	N := a / math.Sqrt(1-e2*sinLat*sinLat)
	alt = p/math.Cos(lat) - N

	// Convert latitude to degrees
	lat = lat * 180.0 / math.Pi

	return lat, lon, alt
}

// haversine_distance calculates great circle distance between two points (in kilometers)
func haversine_distance(lat1, lon1, lat2, lon2 float64) float64 {
	const R = 6371.0 // Earth radius in km

	lat1Rad := lat1 * math.Pi / 180.0
	lat2Rad := lat2 * math.Pi / 180.0
	dLat := (lat2 - lat1) * math.Pi / 180.0
	dLon := (lon2 - lon1) * math.Pi / 180.0

	a := math.Sin(dLat/2)*math.Sin(dLat/2) +
		math.Cos(lat1Rad)*math.Cos(lat2Rad)*
			math.Sin(dLon/2)*math.Sin(dLon/2)
	c := 2 * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))

	return R * c
}
