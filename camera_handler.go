package main

import (
	"encoding/json"
	"log"
	"net/http"

	"frodobot-server/camera"
)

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
	case "shutdown":
		// Shutdown the camera daemon
		if err := cameraManager.GetClient().Shutdown(); err != nil {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(map[string]interface{}{
				"status":  "error",
				"message": "Failed to shutdown camera daemon",
				"error":   err.Error(),
			})
			return
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"status":  "ok",
			"message": "Camera daemon shutdown initiated",
		})

	default:
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]interface{}{
			"status":  "error",
			"message": "Unknown action: " + req.Action,
		})
	}
}

// GetCameraStatusSummary returns a brief camera status summary for the main status endpoint
func GetCameraStatusSummary() map[string]interface{}{
	if cameraManager == nil {
		return map[string]interface{}{
			"status":  "not_initialized",
			"message": "Camera manager not initialized",
		}
	}

	client := cameraManager.GetClient()

	// Try to connect if not connected
	if !client.IsConnected() {
		if err := client.Connect(); err != nil {
			return map[string]interface{}{
				"status":  "disconnected",
				"message": "Cannot connect to camera daemon",
			}
		}
	}

	// Get status directly via client
	status, err := client.GetStatus()
	if err != nil {
		return map[string]interface{}{
			"status":  "error",
			"message": err.Error(),
		}
	}

	// Calculate total data rate across all streams
	totalDataRate := 0.0
	activeStreams := 0
	totalFrames := uint64(0)
	totalBytes := uint64(0)

	for _, stream := range status.Streams {
		if stream.Active {
			activeStreams++
			totalDataRate += stream.DataRateKbps
			totalFrames += stream.FramesSent
			totalBytes += stream.BytesSent
		}
	}

	return map[string]interface{}{
		"status":               "ok",
		"running":              status.Running,
		"active_streams":       activeStreams,
		"total_streams":        len(status.Streams),
		"total_data_rate_kbps": totalDataRate,
		"total_frames_sent":    totalFrames,
		"total_bytes_sent":     totalBytes,
	}
}
