package camera

import (
	"encoding/json"
	"fmt"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// JSONRPCRequest represents a JSON-RPC 2.0 request
type JSONRPCRequest struct {
	JSONRPC string      `json:"jsonrpc"`
	Method  string      `json:"method"`
	Params  interface{} `json:"params,omitempty"`
	ID      int64       `json:"id"`
}

// JSONRPCResponse represents a JSON-RPC 2.0 response
type JSONRPCResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *JSONRPCError   `json:"error,omitempty"`
	ID      int64           `json:"id"`
}

// JSONRPCError represents a JSON-RPC 2.0 error
type JSONRPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    interface{} `json:"data,omitempty"`
}

// IPCClient handles communication with the camera daemon via Unix socket
type IPCClient struct {
	socketPath string
	conn       net.Conn
	mu         sync.Mutex
	nextID     int64
	timeout    time.Duration
}

// NewIPCClient creates a new IPC client
func NewIPCClient(socketPath string) *IPCClient {
	return &IPCClient{
		socketPath: socketPath,
		timeout:    5 * time.Second,
		nextID:     1,
	}
}

// Connect establishes a connection to the camera daemon
func (c *IPCClient) Connect() error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.conn != nil {
		return nil // Already connected
	}

	conn, err := net.DialTimeout("unix", c.socketPath, c.timeout)
	if err != nil {
		return fmt.Errorf("failed to connect to camera daemon: %w", err)
	}

	c.conn = conn
	return nil
}

// Close closes the connection to the camera daemon
func (c *IPCClient) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.conn == nil {
		return nil
	}

	err := c.conn.Close()
	c.conn = nil
	return err
}

// IsConnected returns whether the client is connected
func (c *IPCClient) IsConnected() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.conn != nil
}

// callInternal sends a JSON-RPC request and waits for the response (caller must hold lock)
func (c *IPCClient) callInternal(method string, params interface{}) (json.RawMessage, error) {
	if c.conn == nil {
		return nil, fmt.Errorf("not connected to camera daemon")
	}

	// Generate request ID
	id := atomic.AddInt64(&c.nextID, 1)

	// Build JSON-RPC request
	req := JSONRPCRequest{
		JSONRPC: "2.0",
		Method:  method,
		Params:  params,
		ID:      id,
	}

	// Encode request
	reqBytes, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	// Set write deadline
	if err := c.conn.SetWriteDeadline(time.Now().Add(c.timeout)); err != nil {
		return nil, fmt.Errorf("failed to set write deadline: %w", err)
	}

	// Send request
	if _, err := c.conn.Write(reqBytes); err != nil {
		// Connection broken, close it
		c.conn.Close()
		c.conn = nil
		return nil, fmt.Errorf("failed to send request: %w", err)
	}

	// Set read deadline
	if err := c.conn.SetReadDeadline(time.Now().Add(c.timeout)); err != nil {
		return nil, fmt.Errorf("failed to set read deadline: %w", err)
	}

	// Read response
	respBuf := make([]byte, 16384) // 16KB buffer
	n, err := c.conn.Read(respBuf)
	if err != nil {
		// Connection broken, close it
		c.conn.Close()
		c.conn = nil
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	// Parse response
	var resp JSONRPCResponse
	if err := json.Unmarshal(respBuf[:n], &resp); err != nil {
		return nil, fmt.Errorf("failed to unmarshal response: %w", err)
	}

	// Check for errors
	if resp.Error != nil {
		return nil, fmt.Errorf("JSON-RPC error %d: %s", resp.Error.Code, resp.Error.Message)
	}

	// Verify response ID matches request ID
	if resp.ID != id {
		return nil, fmt.Errorf("response ID mismatch: expected %d, got %d", id, resp.ID)
	}

	return resp.Result, nil
}

// Call sends a JSON-RPC request with automatic retry on connection errors
func (c *IPCClient) Call(method string, params interface{}) (json.RawMessage, error) {
	const maxRetries = 2
	var lastErr error

	for attempt := 0; attempt < maxRetries; attempt++ {
		c.mu.Lock()

		// If connection is broken, try to reconnect
		if c.conn == nil && attempt > 0 {
			conn, err := net.DialTimeout("unix", c.socketPath, c.timeout)
			if err != nil {
				c.mu.Unlock()
				lastErr = fmt.Errorf("failed to reconnect: %w", err)
				time.Sleep(100 * time.Millisecond) // Brief pause before retry
				continue
			}
			c.conn = conn
		}

		result, err := c.callInternal(method, params)
		c.mu.Unlock()

		if err == nil {
			return result, nil
		}

		lastErr = err

		// If it's a connection error (broken pipe, EOF, etc), retry
		// Otherwise, return immediately
		if !isConnectionError(err) {
			return nil, err
		}

		// Brief pause before retry
		if attempt < maxRetries-1 {
			time.Sleep(100 * time.Millisecond)
		}
	}

	return nil, fmt.Errorf("call failed after %d attempts: %w", maxRetries, lastErr)
}

// isConnectionError checks if an error is a connection-related error that should trigger a retry
func isConnectionError(err error) bool {
	if err == nil {
		return false
	}
	errStr := err.Error()
	return (errStr == "not connected to camera daemon" ||
		strings.Contains(errStr, "broken pipe") ||
		strings.Contains(errStr, "EOF") ||
		strings.Contains(errStr, "connection reset") ||
		strings.Contains(errStr, "failed to send request") ||
		strings.Contains(errStr, "failed to read response"))
}

// GetStatus retrieves the current camera status
func (c *IPCClient) GetStatus() (*Status, error) {
	result, err := c.Call("camera.get_status", nil)
	if err != nil {
		return nil, err
	}

	var response struct {
		Status  string         `json:"status"`
		Running bool           `json:"running"`
		Streams []StreamStatus `json:"streams"`
	}

	if err := json.Unmarshal(result, &response); err != nil {
		return nil, fmt.Errorf("failed to parse status response: %w", err)
	}

	if response.Status != "ok" {
		return nil, fmt.Errorf("status request failed: %s", response.Status)
	}

	return &Status{
		Running: response.Running,
		Streams: response.Streams,
	}, nil
}

// GetMetrics retrieves performance metrics from the camera daemon
func (c *IPCClient) GetMetrics() (*Metrics, error) {
	result, err := c.Call("camera.get_metrics", nil)
	if err != nil {
		return nil, err
	}

	var response struct {
		Status  string          `json:"status"`
		Streams []StreamMetrics `json:"streams"`
	}

	if err := json.Unmarshal(result, &response); err != nil {
		return nil, fmt.Errorf("failed to parse metrics response: %w", err)
	}

	if response.Status != "ok" {
		return nil, fmt.Errorf("metrics request failed: %s", response.Status)
	}

	return &Metrics{
		Streams: response.Streams,
	}, nil
}

// Shutdown requests a graceful shutdown of the camera daemon
func (c *IPCClient) Shutdown() error {
	result, err := c.Call("server.shutdown", nil)
	if err != nil {
		return err
	}

	var response struct {
		Status  string `json:"status"`
		Message string `json:"message"`
	}

	if err := json.Unmarshal(result, &response); err != nil {
		return fmt.Errorf("failed to parse shutdown response: %w", err)
	}

	if response.Status != "ok" {
		return fmt.Errorf("shutdown request failed: %s - %s", response.Status, response.Message)
	}

	return nil
}

// SetBitrate changes the bitrate for a specific camera dynamically
// camera_id: 0 for front camera, 1 for rear camera
// bitrate_kbps: new bitrate in kilobits per second (100-20000)
func (c *IPCClient) SetBitrate(cameraID int, bitrateKbps int) error {
	params := map[string]int{
		"camera_id":    cameraID,
		"bitrate_kbps": bitrateKbps,
	}

	result, err := c.Call("camera.set_bitrate", params)
	if err != nil {
		return err
	}

	var response struct {
		Status      string `json:"status"`
		CameraID    int    `json:"camera_id"`
		BitrateKbps int    `json:"bitrate_kbps"`
	}

	if err := json.Unmarshal(result, &response); err != nil {
		return fmt.Errorf("failed to parse set_bitrate response: %w", err)
	}

	if response.Status != "ok" {
		return fmt.Errorf("set_bitrate request failed: %s", response.Status)
	}

	return nil
}
