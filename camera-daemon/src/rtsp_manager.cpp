#include "rtsp_manager.h"
#include <stdio.h>
#include <string.h>

namespace frodo {

RtspManager::RtspManager()
    : demo_handle_(nullptr), initialized_(false), port_(0) {
    memset(sessions_, 0, sizeof(sessions_));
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

} // namespace frodo
