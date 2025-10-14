package camera

import (
	"fmt"
	"log"
	"os/exec"
	"sync"
	"time"
)

const (
	DefaultSocketPath = "/tmp/frodo-camera.sock"
	DefaultDaemonPath = "/data/apps/camera-daemon"
)

// Manager handles the camera daemon lifecycle and communication
type Manager struct {
	daemonPath    string
	socketPath    string
	client        *IPCClient
	cmd           *exec.Cmd
	mu            sync.Mutex
	running       bool
	autoRestart   bool
	healthTicker  *time.Ticker
	stopHealthMon chan struct{}
}

// NewManager creates a new camera manager
func NewManager() *Manager {
	return &Manager{
		daemonPath:    DefaultDaemonPath,
		socketPath:    DefaultSocketPath,
		client:        NewIPCClient(DefaultSocketPath),
		autoRestart:   true,
		stopHealthMon: make(chan struct{}),
	}
}

// NewManagerWithPaths creates a new camera manager with custom paths
func NewManagerWithPaths(daemonPath, socketPath string) *Manager {
	return &Manager{
		daemonPath:    daemonPath,
		socketPath:    socketPath,
		client:        NewIPCClient(socketPath),
		autoRestart:   true,
		stopHealthMon: make(chan struct{}),
	}
}

// Start starts the camera daemon and establishes IPC connection
func (m *Manager) Start() error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.running {
		return fmt.Errorf("camera daemon already running")
	}

	// Start the camera daemon process
	if err := m.startDaemon(); err != nil {
		return fmt.Errorf("failed to start camera daemon: %w", err)
	}

	// Wait a bit for the daemon to initialize
	time.Sleep(500 * time.Millisecond)

	// Connect to the daemon via IPC
	if err := m.client.Connect(); err != nil {
		m.stopDaemon()
		return fmt.Errorf("failed to connect to camera daemon: %w", err)
	}

	m.running = true

	// Start health monitoring if auto-restart is enabled
	if m.autoRestart {
		m.startHealthMonitoring()
	}

	log.Println("Camera daemon started successfully")
	return nil
}

// Stop stops the camera daemon gracefully
func (m *Manager) Stop() error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if !m.running {
		return nil
	}

	// Stop health monitoring
	if m.autoRestart {
		m.stopHealthMonitoring()
	}

	// Try graceful shutdown via IPC first
	if m.client.IsConnected() {
		log.Println("Requesting camera daemon shutdown...")
		if err := m.client.Shutdown(); err != nil {
			log.Printf("Warning: failed to shutdown gracefully: %v", err)
		}

		// Wait for daemon to exit
		time.Sleep(1 * time.Second)
	}

	// Close IPC connection
	m.client.Close()

	// Force stop if still running
	if m.cmd != nil && m.cmd.Process != nil {
		if err := m.cmd.Process.Kill(); err != nil {
			log.Printf("Warning: failed to kill camera daemon: %v", err)
		}
		m.cmd.Wait()
	}

	m.running = false
	m.cmd = nil

	log.Println("Camera daemon stopped")
	return nil
}

// IsRunning returns whether the camera daemon is running
func (m *Manager) IsRunning() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.running
}

// GetStatus retrieves the current camera status
func (m *Manager) GetStatus() (*Status, error) {
	if !m.running {
		return nil, fmt.Errorf("camera daemon not running")
	}

	return m.client.GetStatus()
}

// GetMetrics retrieves performance metrics
func (m *Manager) GetMetrics() (*Metrics, error) {
	if !m.running {
		return nil, fmt.Errorf("camera daemon not running")
	}

	return m.client.GetMetrics()
}

// SetAutoRestart enables or disables automatic restart on failure
func (m *Manager) SetAutoRestart(enabled bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.autoRestart = enabled
}

// GetClient returns the IPC client for direct access
func (m *Manager) GetClient() *IPCClient {
	return m.client
}

// startDaemon starts the camera daemon process (must be called with lock held)
func (m *Manager) startDaemon() error {
	// Build command to start daemon
	// Default arguments for dual camera setup
	args := []string{
		"-s", "0", "-W", "1920", "-H", "1080", "-w", "720", "-h", "576", "-f", "30", "-r", "0",
		"-s", "1", "-W", "1920", "-H", "1080", "-w", "720", "-h", "576", "-f", "30", "-r", "0",
		"-n", "0", "-B", "1",
		"-I", m.socketPath,
	}

	cmd := exec.Command(m.daemonPath, args...)
	// Don't capture stdout/stderr - let it log to wherever the parent process logs
	// cmd.Stdout = os.Stdout
	// cmd.Stderr = os.Stderr

	if err := cmd.Start(); err != nil {
		return fmt.Errorf("failed to start daemon process: %w", err)
	}

	m.cmd = cmd
	log.Printf("Camera daemon process started (PID: %d)", cmd.Process.Pid)
	return nil
}

// stopDaemon stops the camera daemon process (must be called with lock held)
func (m *Manager) stopDaemon() {
	if m.cmd != nil && m.cmd.Process != nil {
		m.cmd.Process.Kill()
		m.cmd.Wait()
		m.cmd = nil
	}
}

// startHealthMonitoring starts the health monitoring goroutine
func (m *Manager) startHealthMonitoring() {
	m.healthTicker = time.NewTicker(5 * time.Second)

	go func() {
		for {
			select {
			case <-m.healthTicker.C:
				m.checkHealth()
			case <-m.stopHealthMon:
				return
			}
		}
	}()

	log.Println("Camera daemon health monitoring started")
}

// stopHealthMonitoring stops the health monitoring goroutine
func (m *Manager) stopHealthMonitoring() {
	if m.healthTicker != nil {
		m.healthTicker.Stop()
		close(m.stopHealthMon)
		m.stopHealthMon = make(chan struct{}) // Reset for next use
		m.healthTicker = nil
	}
}

// checkHealth checks if the daemon is healthy and restarts if needed
func (m *Manager) checkHealth() {
	// Try to get status
	_, err := m.client.GetStatus()
	if err != nil {
		log.Printf("Camera daemon health check failed: %v", err)

		// Try to reconnect
		if !m.client.IsConnected() {
			log.Println("Attempting to reconnect to camera daemon...")
			if err := m.client.Connect(); err != nil {
				log.Printf("Failed to reconnect: %v", err)

				// Process might have died, restart it
				if m.autoRestart {
					log.Println("Restarting camera daemon...")
					m.restart()
				}
			}
		}
	}
}

// restart restarts the camera daemon (internal use)
func (m *Manager) restart() {
	m.mu.Lock()
	defer m.mu.Unlock()

	if !m.autoRestart {
		return
	}

	log.Println("Restarting camera daemon...")

	// Stop the daemon
	m.client.Close()
	m.stopDaemon()
	m.running = false

	// Wait a bit before restarting
	time.Sleep(1 * time.Second)

	// Start again
	if err := m.startDaemon(); err != nil {
		log.Printf("Failed to restart camera daemon: %v", err)
		return
	}

	// Wait for initialization
	time.Sleep(500 * time.Millisecond)

	// Reconnect
	if err := m.client.Connect(); err != nil {
		log.Printf("Failed to connect after restart: %v", err)
		m.stopDaemon()
		return
	}

	m.running = true
	log.Println("Camera daemon restarted successfully")
}
