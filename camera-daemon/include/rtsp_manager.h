#ifndef RTSP_MANAGER_H
#define RTSP_MANAGER_H

#ifdef __cplusplus
extern "C" {
#endif

#include "rtsp_demo.h"
#include <pthread.h>
#include <stdint.h>

#ifdef __cplusplus
}
#endif

namespace frodo {

// RTSP stream session
class RtspManager {
public:
    RtspManager();
    ~RtspManager();

    // Initialize RTSP server on specified port
    bool initialize(int port = 554);

    // Shutdown RTSP server
    void shutdown();

    // Transmit video frame for a specific stream
    // stream_id: 0-3 (0=front main, 1=front sub, 2=rear main, 3=rear sub)
    bool transmitVideo(int stream_id, const uint8_t* data, uint32_t len, uint64_t pts);

    // Process RTSP events (client requests)
    void processEvents();

    // Lock/unlock for thread-safe access
    void lock() { pthread_mutex_lock(&mutex_); }
    void unlock() { pthread_mutex_unlock(&mutex_); }

    // Check if initialized
    bool isInitialized() const { return initialized_; }

    // Get RTSP stream URL for a specific stream
    // stream_id: 0-3 (0=front main, 1=front sub, 2=rear main, 3=rear sub)
    const char* getStreamUrl(int stream_id) const;

    // Get RTSP server port
    int getPort() const { return port_; }

private:
    rtsp_demo_handle demo_handle_;
    rtsp_session_handle sessions_[4]; // 4 RTSP sessions for 4 streams
    pthread_mutex_t mutex_;
    bool initialized_;
    int port_;
};

} // namespace frodo

#endif // RTSP_MANAGER_H
