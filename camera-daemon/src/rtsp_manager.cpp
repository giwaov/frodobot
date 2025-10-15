#include "rtsp_manager.h"
#include <stdio.h>
#include <string.h>
#include <time.h>

namespace frodo {

RtspManager::RtspManager()
    : demo_handle_(nullptr), initialized_(false), port_(0) {
    memset(sessions_, 0, sizeof(sessions_));
    memset(bytes_sent_, 0, sizeof(bytes_sent_));
    memset(frames_sent_, 0, sizeof(frames_sent_));
    memset(last_rate_calc_time_, 0, sizeof(last_rate_calc_time_));
    memset(last_bytes_sent_, 0, sizeof(last_bytes_sent_));
    memset(last_data_rate_, 0, sizeof(last_data_rate_));
    pthread_mutex_init(&mutex_, nullptr);
}

RtspManager::~RtspManager() {
    shutdown();
    pthread_mutex_destroy(&mutex_);
}

bool RtspManager::initialize(int port) {
    if (initialized_) {
        fprintf(stderr, "RTSP manager already initialized\n");
        return false;
    }

    port_ = port;

    // Create RTSP server
    demo_handle_ = create_rtsp_demo(port);
    if (!demo_handle_) {
        fprintf(stderr, "Failed to create RTSP demo on port %d\n", port);
        return false;
    }

    // Create 4 RTSP sessions (2 cameras × 2 resolutions)
    sessions_[0] = rtsp_new_session(demo_handle_, "/live/0");
    sessions_[1] = rtsp_new_session(demo_handle_, "/live/1");
    sessions_[2] = rtsp_new_session(demo_handle_, "/live/2");
    sessions_[3] = rtsp_new_session(demo_handle_, "/live/3");

    // Check if all sessions were created
    for (int i = 0; i < 4; i++) {
        if (!sessions_[i]) {
            fprintf(stderr, "Failed to create RTSP session %d\n", i);
            shutdown();
            return false;
        }
    }

    // Configure H.265 codec for all sessions
    for (int i = 0; i < 4; i++) {
        if (rtsp_set_video(sessions_[i], RTSP_CODEC_ID_VIDEO_H265, nullptr, 0) != 0) {
            fprintf(stderr, "Failed to set H.265 codec for session %d\n", i);
            shutdown();
            return false;
        }
    }

    // Synchronize video timestamps for all sessions
    uint64_t reltime = rtsp_get_reltime();
    uint64_t ntptime = rtsp_get_ntptime();
    for (int i = 0; i < 4; i++) {
        rtsp_sync_video_ts(sessions_[i], reltime, ntptime);
    }

    initialized_ = true;
    printf("RTSP server initialized on port %d\n", port);
    printf("  Stream URLs:\n");
    printf("    rtsp://<ip>:%d/live/0 - Front camera main stream (1920x1080)\n", port);
    printf("    rtsp://<ip>:%d/live/1 - Front camera sub stream (720x576)\n", port);
    printf("    rtsp://<ip>:%d/live/2 - Rear camera main stream (1920x1080)\n", port);
    printf("    rtsp://<ip>:%d/live/3 - Rear camera sub stream (720x576)\n", port);

    return true;
}

void RtspManager::shutdown() {
    if (!initialized_) {
        return;
    }

    if (demo_handle_) {
        rtsp_del_demo(demo_handle_);
        demo_handle_ = nullptr;
    }

    memset(sessions_, 0, sizeof(sessions_));
    initialized_ = false;
    printf("RTSP server shutdown\n");
}

bool RtspManager::transmitVideo(int stream_id, const uint8_t* data, uint32_t len, uint64_t pts) {
    if (!initialized_ || stream_id < 0 || stream_id >= 4) {
        return false;
    }

    if (!sessions_[stream_id]) {
        return false;
    }

    int ret = rtsp_tx_video(sessions_[stream_id], data, len, pts);

    // Always update statistics when transmitVideo is called (regardless of rtsp_tx_video return)
    // The RTSP library may queue frames internally and return non-zero
    bytes_sent_[stream_id] += len;
    frames_sent_[stream_id]++;

    // Debug: Print stats every 300 frames (10 seconds at 30fps)
    if (frames_sent_[stream_id] == 1) {
        printf("[Stream %d] First frame transmitted\n", stream_id);
    }
    if (frames_sent_[stream_id] % 300 == 0) {
        printf("[Stream %d] Frames: %llu, Bytes: %llu (%.2f MB), ret=%d\n",
               stream_id, (unsigned long long)frames_sent_[stream_id],
               (unsigned long long)bytes_sent_[stream_id],
               bytes_sent_[stream_id] / (1024.0 * 1024.0), ret);
    }

    return ret == 0;
}

void RtspManager::processEvents() {
    if (initialized_ && demo_handle_) {
        rtsp_do_event(demo_handle_);
    }
}

const char* RtspManager::getStreamUrl(int stream_id) const {
    // Static buffer for URL - returns rtsp://localhost:port/live/X
    // Note: In production, this should use the actual device IP
    static char url_buffer[4][64];

    if (stream_id < 0 || stream_id >= 4) {
        return "invalid";
    }

    snprintf(url_buffer[stream_id], sizeof(url_buffer[stream_id]),
             "rtsp://localhost:%d/live/%d", port_, stream_id);
    return url_buffer[stream_id];
}

uint64_t RtspManager::getBytesSent(int stream_id) const {
    if (stream_id < 0 || stream_id >= 4) {
        return 0;
    }
    return bytes_sent_[stream_id];
}

uint64_t RtspManager::getFramesSent(int stream_id) const {
    if (stream_id < 0 || stream_id >= 4) {
        return 0;
    }
    return frames_sent_[stream_id];
}

double RtspManager::getDataRate(int stream_id) const {
    if (stream_id < 0 || stream_id >= 4) {
        return 0.0;
    }

    // If no clients are connected, return 0 data rate
    // (The encoder is still running, but we only report rate when actually streaming)
    int clients = getClientCount(stream_id);
    if (clients == 0) {
        return 0.0;
    }

    // Get current time in milliseconds
    struct timespec ts;
    clock_gettime(CLOCK_MONOTONIC, &ts);
    uint64_t current_time = ts.tv_sec * 1000 + ts.tv_nsec / 1000000;

    // Calculate rate over the last second
    if (last_rate_calc_time_[stream_id] == 0) {
        // First call, initialize
        last_rate_calc_time_[stream_id] = current_time;
        last_bytes_sent_[stream_id] = bytes_sent_[stream_id];
        last_data_rate_[stream_id] = 0.0;
        return 0.0;
    }

    uint64_t time_diff = current_time - last_rate_calc_time_[stream_id];
    if (time_diff < 1000) {
        // Less than 1 second since last calculation, return cached rate
        return last_data_rate_[stream_id];
    }

    // Calculate rate in kbps based on last update
    uint64_t bytes_diff = bytes_sent_[stream_id] - last_bytes_sent_[stream_id];
    // Rate = (bytes * 8 bits/byte) / (time_diff ms / 1000 ms/s) / 1000 bits/kbit
    // Simplifies to: (bytes * 8) / time_diff
    double rate_kbps = (bytes_diff * 8.0) / time_diff;

    // Update last values
    last_rate_calc_time_[stream_id] = current_time;
    last_bytes_sent_[stream_id] = bytes_sent_[stream_id];
    last_data_rate_[stream_id] = rate_kbps;

    return rate_kbps;
}

int RtspManager::getClientCount(int stream_id) const {
    if (!initialized_ || stream_id < 0 || stream_id >= 4) {
        return 0;
    }

    // Count ESTABLISHED TCP connections on the RTSP port by reading /proc/net/tcp
    // Port 554 in hex is 0x022A
    FILE* fp = fopen("/proc/net/tcp", "r");
    if (!fp) {
        return 0;
    }

    int count = 0;
    char line[512];

    // Skip header line
    if (fgets(line, sizeof(line), fp)) {
        // Read each connection line
        while (fgets(line, sizeof(line), fp)) {
            unsigned int local_addr, local_port;
            unsigned int rem_addr, rem_port;
            unsigned int state;

            // Parse the line: local_address rem_address st
            // Format: "sl local_address rem_address st tx_queue rx_queue..."
            if (sscanf(line, "%*d: %x:%x %x:%x %x",
                      &local_addr, &local_port, &rem_addr, &rem_port, &state) == 5) {
                // Check if this is our RTSP port (554 = 0x022A) and connection is ESTABLISHED (state = 01)
                if (local_port == 0x022A && state == 0x01) {
                    count++;
                }
            }
        }
    }

    fclose(fp);

    // Note: We can't distinguish which stream each client is connected to
    // since all streams share the same TCP port. Return total client count.
    return count;
}

rtsp_session_handle RtspManager::getSession(int stream_id) const {
    if (!initialized_ || stream_id < 0 || stream_id >= 4) {
        return nullptr;
    }
    return sessions_[stream_id];
}

} // namespace frodo
