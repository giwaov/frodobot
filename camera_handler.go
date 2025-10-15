package main

import (
	"encoding/json"
	"log"
	"net/http"
	"os/exec"

	"frodobot-server/camera"
)

// CameraStatusSummary represents a summary of camera system status
type CameraStatusSummary struct {
	DaemonRunning bool                     `json:"daemon_running"`
	ActiveStreams int                      `json:"active_streams"`
	TotalClients  int                      `json:"total_clients"`
	Streams       []camera.StreamStatus    `json:"streams,omitempty"`
}

// Global camera manager instance
var cameraManager *camera.Manager

// initCameraManager initializes the global camera manager
func initCameraManager() error {
	cameraManager = camera.NewManager()

	// Note: We don't start the camera daemon automatically
	// It should already be running via the control script
	// We just connect to it via IPC

	log.Println("Camera manager initialized")
	return nil
}

// handleCameraStatus returns the current camera system status
// GET /api/camera/status
func handleCameraStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	client := cameraManager.GetClient()

	// Try to connect if not already connected
	if !client.IsConnected() {
		// Attempt to connect to existing daemon
		if err := client.Connect(); err != nil {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusServiceUnavailable)
			json.NewEncoder(w).Encode(map[string]interface{}{
				"status":  "error",
				"message": "Camera daemon not available",
				"error":   err.Error(),
			})
			return
		}
	}

	// Get status from camera daemon directly via client
	status, err := client.GetStatus()
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(map[string]interface{}{
			"status":  "error",
			"message": "Failed to get camera status",
			"error":   err.Error(),
		})
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"status": "ok",
		"data":   status,
	})
}

// handleCameraMetrics returns performance metrics
// GET /api/camera/metrics
func handleCameraMetrics(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	client := cameraManager.GetClient()

	// Try to connect if not already connected
	if !client.IsConnected() {
		if err := client.Connect(); err != nil {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusServiceUnavailable)
			json.NewEncoder(w).Encode(map[string]interface{}{
				"status":  "error",
				"message": "Camera daemon not available",
			})
			return
		}
	}

	// Get metrics from camera daemon directly via client
	metrics, err := client.GetMetrics()
	if err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(map[string]interface{}{
			"status":  "error",
			"message": "Failed to get camera metrics",
			"error":   err.Error(),
		})
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"status": "ok",
		"data":   metrics,
	})
}

// handleCameraControl handles camera control commands
// POST /api/camera/control
// Body: {"action": "restart"|"stop"|"start"}
func handleCameraControl(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req struct {
		Action string `json:"action"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]interface{}{
			"status":  "error",
			"message": "Invalid request body",
		})
		return
	}

	switch req.Action {
	case "restart":
		// Restart the camera daemon by executing the control script
		log.Println("Attempting to restart camera daemon...")

		// Execute restart command in background (async)
		cmd := exec.Command("/data/apps/camera-daemon-ctl.sh", "restart")
		if err := cmd.Start(); err != nil {
			log.Printf("Failed to start camera daemon restart: %v", err)
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(map[string]interface{}{
				"success": false,
				"error":   "Failed to execute restart command: " + err.Error(),
			})
			return
		}

		// Don't wait for command to complete, return immediately
		log.Println("Camera daemon restart initiated")
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"success": true,
			"message": "Camera daemon restart initiated",
		})

	case "shutdown":
		// Shutdown the camera daemon
		if err := cameraManager.GetClient().Shutdown(); err != nil {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(map[string]interface{}{
				"success": false,
				"error":   "Failed to shutdown camera daemon: " + err.Error(),
			})
			return
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"success": true,
			"message": "Camera daemon shutdown initiated",
		})

	default:
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]interface{}{
			"success": false,
			"error":   "Unknown action: " + req.Action,
		})
	}
}

// GetCameraStatusSummary returns a brief camera status summary for the main status endpoint
func GetCameraStatusSummary() CameraStatusSummary {
	// Default response when camera not available
	defaultResponse := CameraStatusSummary{
		DaemonRunning: false,
		ActiveStreams: 0,
		TotalClients:  0,
	}

	if cameraManager == nil {
		return defaultResponse
	}

	client := cameraManager.GetClient()

	// Try to connect if not connected
	if !client.IsConnected() {
		if err := client.Connect(); err != nil {
			return defaultResponse
		}
	}

	// Get status directly via client
	status, err := client.GetStatus()
	if err != nil {
		return defaultResponse
	}

	// Count active streams
	activeStreams := 0
	for _, stream := range status.Streams {
		if stream.Active {
			activeStreams++
		}
	}

	// Get total clients from first stream only
	// All streams share port 554, so getClientCount() returns the same total for all streams
	// We only need to use one stream's count to avoid duplicating the same clients
	totalClients := 0
	if len(status.Streams) > 0 {
		totalClients = status.Streams[0].Clients
	}

	return CameraStatusSummary{
		DaemonRunning: status.Running,
		ActiveStreams: activeStreams,
		TotalClients:  totalClients,
		Streams:       status.Streams,
	}
}
