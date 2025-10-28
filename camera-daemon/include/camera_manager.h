#ifndef CAMERA_MANAGER_H
#define CAMERA_MANAGER_H

#ifdef __cplusplus
extern "C" {
#endif

#include "sample_comm.h"
#include <pthread.h>
#include <stdbool.h>

#ifdef __cplusplus
}
#endif

namespace frodo {

// Configuration for a single camera sensor
struct CameraConfig {
    int sensor_id;          // 0=front, 1=rear
    int main_width;         // Main stream width (e.g., 1920)
    int main_height;        // Main stream height (e.g., 1080)
    int sub_width;          // Sub stream width (e.g., 720)
    int sub_height;         // Sub stream height (e.g., 576)
    int fps;                // Frames per second (e.g., 30)
    bool hdr_mode;          // Enable HDR mode
    int bitrate;            // Bitrate in kbps (e.g., 4096)
    int gop;                // GOP size (I-frame interval, e.g., 15 for low latency)
};

// Configuration for the entire camera system
struct SystemConfig {
    CameraConfig cameras[2]; // Front and rear cameras
    bool enable_npu;         // Enable NPU for AI processing
    bool enable_buf_share;   // Enable zero-copy buffer sharing
    const char* iq_file_dir; // IQ calibration file directory
};

// Context for MPI (Media Programming Interface)
typedef struct {
    SAMPLE_VI_CTX_S vi[4];    // VI channels: camera 0: [0,1], camera 1: [2,3]
    SAMPLE_VENC_CTX_S venc[4]; // VENC channels for encoding
} MpiContext;

// Forward declarations
class RtspManager;

// Main camera manager class
class CameraManager {
public:
    CameraManager();
    ~CameraManager();

    // Initialize the camera system with given configuration
    bool initialize(const SystemConfig& config, RtspManager* rtsp_mgr);

    // Start streaming
    bool start();

    // Stop streaming
    void stop();

    // Check if currently running
    bool isRunning() const { return running_; }

    // Get the MPI context (for internal use)
    MpiContext* getContext() { return ctx_; }

    // Change bitrate dynamically for a specific camera (0=front, 1=rear)
    // bitrate_kbps: new bitrate in kilobits per second
    // Returns true on success, false on failure
    bool setBitrate(int camera_id, int bitrate_kbps);

    // Get current bitrate for a stream channel (0-3)
    // Returns bitrate in kbps, or 0 if invalid channel
    int getBitrateForChannel(int channel_id) const;

private:
    // Initialize ISP for both cameras
    bool initISP();

    // Initialize MPP system
    bool initMPP();

    // Create VI (Video Input) channels
    bool createVIChannels();

    // Create VENC (Video Encoder) channels
    bool createVENCChannels();

    // Bind VI to VENC (zero-copy pipeline)
    bool bindChannels();

    // Unbind channels
    void unbindChannels();

    // Destroy VENC channels
    void destroyVENCChannels();

    // Destroy VI channels
    void destroyVIChannels();

    // Deinitialize ISP
    void deinitISP();

    // Deinitialize MPP
    void deinitMPP();

    // Stream thread functions (static, passed to pthread_create)
    static void* venc0StreamThread(void* arg);
    static void* venc1StreamThread(void* arg);
    static void* venc2StreamThread(void* arg);
    static void* venc3StreamThread(void* arg);

    // Common stream processing logic
    void processStream(int channel_id, SAMPLE_VENC_CTX_S* venc_ctx);

    SystemConfig config_;
    MpiContext* ctx_;
    RtspManager* rtsp_mgr_;
    bool running_;
    bool initialized_;

    // MPP channel structures
    MPP_CHN_S vi_chn_[4];
    MPP_CHN_S venc_chn_[4];

    // H.265 codec parameters (VPS/SPS/PPS) for each channel
    struct H265CodecData {
        uint8_t* data;           // Combined VPS+SPS+PPS data
        uint32_t length;         // Total length of codec data
        bool initialized;        // Flag to track if codec data has been set
    } h265_codec_data_[4];
};

} // namespace frodo

#endif // CAMERA_MANAGER_H
