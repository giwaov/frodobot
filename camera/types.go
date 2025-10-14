package camera

// StreamConfig holds the configuration for a camera stream
type StreamConfig struct {
	SensorID    int  `json:"sensor_id"`     // 0=front, 1=rear
	MainWidth   int  `json:"main_width"`    // Main stream width (e.g., 1920)
	MainHeight  int  `json:"main_height"`   // Main stream height (e.g., 1080)
	SubWidth    int  `json:"sub_width"`     // Sub stream width (e.g., 720)
	SubHeight   int  `json:"sub_height"`    // Sub stream height (e.g., 576)
	FPS         int  `json:"fps"`           // Frames per second (e.g., 30)
	HDRMode     bool `json:"hdr_mode"`      // Enable HDR mode
	BitrateMain int  `json:"bitrate_main"`  // Main stream bitrate in kbps (e.g., 4096)
	BitrateSub  int  `json:"bitrate_sub"`   // Sub stream bitrate in kbps (e.g., 1536)
}

// StreamStatus represents the status of a single stream
type StreamStatus struct {
	ID           int     `json:"id"`
	URL          string  `json:"url"`
	Active       bool    `json:"active"`
	Width        int     `json:"width"`                   // Video width in pixels
	Height       int     `json:"height"`                  // Video height in pixels
	FPS          int     `json:"fps"`                     // Target frames per second
	BitrateKbps  int     `json:"bitrate_kbps"`            // Target bitrate in kbps
	DataRateKbps float64 `json:"data_rate_kbps,omitempty"` // Actual measured data rate in kbps
	FramesSent   uint64  `json:"frames_sent,omitempty"`
	BytesSent    uint64  `json:"bytes_sent,omitempty"`
	Clients      int     `json:"clients,omitempty"`
}

// Status represents the overall camera daemon status
type Status struct {
	Running bool           `json:"running"`
	Streams []StreamStatus `json:"streams"`
}

// Metrics represents performance metrics from the camera daemon
type Metrics struct {
	Streams []StreamMetrics `json:"streams"`
}

// StreamMetrics represents metrics for a single stream
type StreamMetrics struct {
	ID            int     `json:"id"`
	FPS           float64 `json:"fps"`
	DataRateKbps  float64 `json:"data_rate_kbps"`  // Actual measured data rate in kbps
	FramesSent    uint64  `json:"frames_sent"`
	BytesSent     uint64  `json:"bytes_sent"`
	DroppedFrames int64   `json:"dropped_frames"`
}
