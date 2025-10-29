package main

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"sync"
	"time"

	"github.com/vmihailenco/msgpack/v5"
)

// SurviveConfig holds the configuration for libsurvive server connection
type SurviveConfig struct {
	Enabled bool   `json:"enabled"`
	Host    string `json:"host"`
	Port    int    `json:"port"`
}

// SurviveClient manages the connection to the libsurvive server
type SurviveClient struct {
	config      *SurviveConfig
	conn        net.Conn
	cancel      context.CancelFunc
	status      *SurviveStatus
	latestPose  *SurvivePoseData
	statusMutex sync.RWMutex
	configMutex sync.RWMutex
	poseMutex   sync.RWMutex
}

// SurviveStatus tracks the current state of the libsurvive connection
type SurviveStatus struct {
	Connected       bool      `json:"connected"`
	Enabled         bool      `json:"enabled"`
	Host            string    `json:"host"`
	Port            int       `json:"port"`
	LastConnected   time.Time `json:"last_connected"`
	LastError       string    `json:"last_error"`
	BytesReceived   int64     `json:"bytes_received"`
	LastDataTime    time.Time `json:"last_data_time"`
	MessageRate     float64   `json:"message_rate"` // messages per second
	ConfigReceived  bool      `json:"config_received"`
	NumLighthouses  int       `json:"num_lighthouses"`
	TrackedObjects  int       `json:"tracked_objects"`
}

// SurviveMessage represents a message from the survive-server
type SurviveMessage struct {
	Type        string                   `msgpack:"type"`
	Timestamp   uint64                   `msgpack:"timestamp"`    // Wall clock time in microseconds
	TrackerTime uint32                   `msgpack:"tracker_time"` // LibSurvive hardware timecode (48MHz ticks)
	Lighthouses []SurviveLighthouse      `msgpack:"lighthouses,omitempty"`
	Objects     []SurviveTrackedObject   `msgpack:"objects,omitempty"`
}

// SurviveLighthouse represents a lighthouse base station
type SurviveLighthouse struct {
	ID          int        `msgpack:"id"`
	Position    [3]float64 `msgpack:"position"`
	Orientation [4]float64 `msgpack:"orientation"` // quaternion [w, x, y, z]
}

// SurviveTrackedObject represents a tracked VR object
type SurviveTrackedObject struct {
	Name            string     `msgpack:"name"`
	Serial          string     `msgpack:"serial"`
	Position        [3]float64 `msgpack:"position"`
	Rotation        [4]float64 `msgpack:"rotation"`         // quaternion [w, x, y, z]
	Velocity        [3]float64 `msgpack:"velocity"`         // m/s
	AngularVelocity [3]float64 `msgpack:"angular_velocity"` // rad/s (axis-angle representation)
}

// SurvivePoseData holds the latest pose update with timestamps
type SurvivePoseData struct {
	Timestamp     uint64                 `json:"timestamp"`      // Wall clock time in microseconds
	TrackerTime   uint32                 `json:"tracker_time"`   // Hardware timecode (48MHz ticks)
	ReceivedAt    time.Time              `json:"received_at"`    // When we received this data
	TrackerTimeMicros float64            `json:"tracker_time_us"` // Tracker time converted to microseconds
	Object        SurviveTrackedObject   `json:"object"`         // Primary tracked object
	HasData       bool                   `json:"has_data"`       // Whether we have received any pose data
}

var (
	surviveClient      *SurviveClient
	surviveClientMutex sync.Mutex
)

// NewSurviveClient creates a new libsurvive client
func NewSurviveClient(config *SurviveConfig) (*SurviveClient, error) {
	client := &SurviveClient{
		config: config,
		status: &SurviveStatus{
			Enabled: config.Enabled,
			Host:    config.Host,
			Port:    config.Port,
		},
	}

	return client, nil
}

// Start begins the libsurvive client connection
func (c *SurviveClient) Start() {
	c.configMutex.RLock()
	if !c.config.Enabled {
		c.configMutex.RUnlock()
		log.Println("LibSurvive client disabled in configuration")
		return
	}
	c.configMutex.RUnlock()

	ctx, cancel := context.WithCancel(context.Background())
	c.cancel = cancel

	go c.run(ctx)

	c.configMutex.RLock()
	log.Printf("LibSurvive client started (connecting to %s:%d)", c.config.Host, c.config.Port)
	c.configMutex.RUnlock()
}

// Stop stops the libsurvive client
func (c *SurviveClient) Stop() {
	if c.cancel != nil {
		c.cancel()
	}
	if c.conn != nil {
		c.conn.Close()
		c.conn = nil
	}
	c.updateStatus(func(s *SurviveStatus) {
		s.Connected = false
	})
	log.Println("LibSurvive client stopped")
}

// run is the main libsurvive client loop
func (c *SurviveClient) run(ctx context.Context) {
	reconnectInterval := 30 * time.Second

	for {
		select {
		case <-ctx.Done():
			return
		default:
			if err := c.connect(ctx); err != nil {
				c.updateStatus(func(s *SurviveStatus) {
					s.Connected = false
					s.LastError = err.Error()
				})
				log.Printf("LibSurvive connection error: %v", err)

				// Wait before reconnecting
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

// connect establishes connection to survive-server and receives data
func (c *SurviveClient) connect(ctx context.Context) error {
	c.configMutex.RLock()
	host := c.config.Host
	port := c.config.Port
	c.configMutex.RUnlock()

	log.Printf("Connecting to libsurvive server: %s:%d", host, port)

	// Dial with timeout
	addr := fmt.Sprintf("%s:%d", host, port)
	dialer := net.Dialer{Timeout: 10 * time.Second}
	conn, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		return fmt.Errorf("failed to connect to libsurvive server: %v", err)
	}
	defer conn.Close()

	c.conn = conn
	c.updateStatus(func(s *SurviveStatus) {
		s.Connected = true
		s.LastConnected = time.Now()
		s.LastError = ""
	})

	log.Printf("Connected to libsurvive server at %s:%d", host, port)

	// Message rate tracking
	messageCount := 0
	lastRateUpdate := time.Now()

	// Read messages
	for {
		select {
		case <-ctx.Done():
			return nil
		default:
			// Set read timeout
			conn.SetReadDeadline(time.Now().Add(30 * time.Second))

			msg, bytesRead, err := c.receiveMessage(conn)
			if err != nil {
				if netErr, ok := err.(net.Error); ok && netErr.Timeout() {
					// Timeout is normal if no data is being sent
					continue
				}
				return fmt.Errorf("error receiving message: %v", err)
			}

			if msg != nil {
				c.handleMessage(msg)
				messageCount++

				// Update bytes received
				c.updateStatus(func(s *SurviveStatus) {
					s.BytesReceived += int64(bytesRead)
					s.LastDataTime = time.Now()
				})

				// Update message rate every second
				if time.Since(lastRateUpdate) >= time.Second {
					rate := float64(messageCount) / time.Since(lastRateUpdate).Seconds()
					c.updateStatus(func(s *SurviveStatus) {
						s.MessageRate = rate
					})
					messageCount = 0
					lastRateUpdate = time.Now()
				}
			}
		}
	}
}

// receiveMessage reads a length-prefixed MessagePack message
func (c *SurviveClient) receiveMessage(conn net.Conn) (*SurviveMessage, int, error) {
	// Read 4-byte length prefix (big-endian)
	var lengthBuf [4]byte
	if _, err := io.ReadFull(conn, lengthBuf[:]); err != nil {
		return nil, 0, err
	}

	length := binary.BigEndian.Uint32(lengthBuf[:])

	// Sanity check: max 1MB message size
	if length == 0 || length > 1024*1024 {
		return nil, 0, fmt.Errorf("invalid message length: %d", length)
	}

	// Read message data
	msgData := make([]byte, length)
	if _, err := io.ReadFull(conn, msgData); err != nil {
		return nil, 0, err
	}

	// Unmarshal MessagePack data
	var msg SurviveMessage
	if err := msgpack.Unmarshal(msgData, &msg); err != nil {
		return nil, 0, fmt.Errorf("failed to unmarshal message: %v", err)
	}

	totalBytes := 4 + int(length)
	return &msg, totalBytes, nil
}

// handleMessage processes received messages
func (c *SurviveClient) handleMessage(msg *SurviveMessage) {
	switch msg.Type {
	case "config":
		c.handleConfigMessage(msg)
	case "pose":
		c.handlePoseMessage(msg)
	default:
		log.Printf("LibSurvive: Unknown message type: %s", msg.Type)
	}
}

// handleConfigMessage processes lighthouse configuration messages
func (c *SurviveClient) handleConfigMessage(msg *SurviveMessage) {
	numLighthouses := len(msg.Lighthouses)
	log.Printf("LibSurvive: Received configuration with %d lighthouse(s)", numLighthouses)

	for _, lh := range msg.Lighthouses {
		log.Printf("  Lighthouse %d: pos=[%.4f, %.4f, %.4f] rot=[%.4f, %.4f, %.4f, %.4f]",
			lh.ID,
			lh.Position[0], lh.Position[1], lh.Position[2],
			lh.Orientation[0], lh.Orientation[1], lh.Orientation[2], lh.Orientation[3])
	}

	c.updateStatus(func(s *SurviveStatus) {
		s.ConfigReceived = true
		s.NumLighthouses = numLighthouses
	})
}

// handlePoseMessage processes pose update messages
func (c *SurviveClient) handlePoseMessage(msg *SurviveMessage) {
	numObjects := len(msg.Objects)

	// Update tracked objects count
	c.updateStatus(func(s *SurviveStatus) {
		s.TrackedObjects = numObjects
	})

	// Store latest pose data (use first object if available)
	if numObjects > 0 {
		// Convert tracker time from 48MHz ticks to microseconds
		trackerTimeMicros := float64(msg.TrackerTime) / 48.0

		poseData := &SurvivePoseData{
			Timestamp:         msg.Timestamp,
			TrackerTime:       msg.TrackerTime,
			ReceivedAt:        time.Now(),
			TrackerTimeMicros: trackerTimeMicros,
			Object:            msg.Objects[0], // Use first tracked object
			HasData:           true,
		}

		c.poseMutex.Lock()
		c.latestPose = poseData
		c.poseMutex.Unlock()

		// Log pose updates (only in debug mode to avoid spam)
		if debugMode {
			for _, obj := range msg.Objects {
				log.Printf("LibSurvive: %s (%s) tracker_time=%.2fµs pos=[%.3f, %.3f, %.3f] rot=[%.3f, %.3f, %.3f, %.3f] vel=[%.3f, %.3f, %.3f]",
					obj.Name, obj.Serial,
					trackerTimeMicros,
					obj.Position[0], obj.Position[1], obj.Position[2],
					obj.Rotation[0], obj.Rotation[1], obj.Rotation[2], obj.Rotation[3],
					obj.Velocity[0], obj.Velocity[1], obj.Velocity[2])
			}
		}
	}
}

// updateStatus safely updates the client status
func (c *SurviveClient) updateStatus(update func(*SurviveStatus)) {
	c.statusMutex.Lock()
	defer c.statusMutex.Unlock()
	update(c.status)
}

// GetStatus returns a copy of the current status
func (c *SurviveClient) GetStatus() SurviveStatus {
	c.statusMutex.RLock()
	defer c.statusMutex.RUnlock()
	return *c.status
}

// GetLatestPose returns a copy of the latest pose data (thread-safe)
func (c *SurviveClient) GetLatestPose() *SurvivePoseData {
	c.poseMutex.RLock()
	defer c.poseMutex.RUnlock()

	if c.latestPose == nil {
		return &SurvivePoseData{
			HasData: false,
		}
	}

	// Return a copy to prevent external modification
	poseCopy := *c.latestPose
	return &poseCopy
}

// Connect initiates a connection (for manual control)
func (c *SurviveClient) Connect() error {
	if c.cancel != nil {
		// Already running
		return fmt.Errorf("client already running")
	}
	c.Start()
	return nil
}

// Disconnect terminates the connection (for manual control)
func (c *SurviveClient) Disconnect() {
	c.Stop()
}

// initSurviveClient initializes the libsurvive client
func initSurviveClient(config *SurviveConfig) error {
	surviveClientMutex.Lock()
	defer surviveClientMutex.Unlock()

	client, err := NewSurviveClient(config)
	if err != nil {
		return fmt.Errorf("failed to create libsurvive client: %v", err)
	}

	surviveClient = client
	surviveClient.Start()

	return nil
}

// loadSurviveConfig loads libsurvive configuration from /data/survive_config.json
func loadSurviveConfig() *SurviveConfig {
	data, err := os.ReadFile("/data/survive_config.json")
	if err != nil {
		log.Printf("No libsurvive config file found, libsurvive disabled by default")
		return &SurviveConfig{
			Enabled: false,
			Host:    "localhost",
			Port:    9000,
		}
	}

	var config SurviveConfig
	if err := json.Unmarshal(data, &config); err != nil {
		log.Printf("Failed to parse libsurvive config file: %v", err)
		return &SurviveConfig{
			Enabled: false,
			Host:    "localhost",
			Port:    9000,
		}
	}

	log.Printf("Loaded libsurvive config: enabled=%v, host=%s:%d",
		config.Enabled, config.Host, config.Port)
	return &config
}

// saveSurviveConfig saves libsurvive configuration to /data/survive_config.json
func saveSurviveConfig(config *SurviveConfig) error {
	data, err := json.MarshalIndent(config, "", "\t")
	if err != nil {
		return fmt.Errorf("failed to marshal libsurvive config: %v", err)
	}

	if err := os.WriteFile("/data/survive_config.json", data, 0644); err != nil {
		return fmt.Errorf("failed to write libsurvive config file: %v", err)
	}

	log.Printf("Saved libsurvive config: enabled=%v, host=%s:%d",
		config.Enabled, config.Host, config.Port)
	return nil
}

// UpdateConfig updates the libsurvive client configuration and restarts if necessary
func (c *SurviveClient) UpdateConfig(newConfig *SurviveConfig) error {
	c.configMutex.Lock()
	oldEnabled := c.config.Enabled
	c.config = newConfig
	c.configMutex.Unlock()

	c.updateStatus(func(s *SurviveStatus) {
		s.Enabled = newConfig.Enabled
		s.Host = newConfig.Host
		s.Port = newConfig.Port
	})

	// If enabling or changing settings, restart
	if newConfig.Enabled {
		if !oldEnabled {
			// Was disabled, now enabled - start
			c.Start()
		} else {
			// Already enabled - restart with new settings
			c.Stop()
			time.Sleep(500 * time.Millisecond)
			c.Start()
		}
	} else if oldEnabled {
		// Was enabled, now disabled - stop
		c.Stop()
	}

	return nil
}
