#pragma once

#include "protocol.h"
#include <libsurvive/survive_api.h>
#include <memory>
#include <thread>
#include <atomic>
#include <mutex>
#include <map>
#include <functional>

namespace survive_server {

using ClientCallback = std::function<bool(const PoseMessage&)>;

class PoseHandler {
public:
    PoseHandler(int argc, char** argv);
    ~PoseHandler();

    // Initialize libsurvive and start tracking
    bool init();

    // Stop tracking
    void stop();

    // Check if tracking is active
    bool is_running() const { return running_; }

    // Get lighthouse configuration message
    ConfigMessage get_config_message();

    // Register a client callback for pose updates
    // Returns client ID
    int register_client(ClientCallback callback);

    // Unregister a client
    void unregister_client(int client_id);

private:
    // Libsurvive event loop (runs in separate thread)
    void event_loop();

    // Handle pose update from libsurvive
    void handle_pose_update(const SurviveSimpleObject* obj);

    // Logger callback for libsurvive
    static void logger_callback(SurviveSimpleContext* ctx, SurviveLogLevel level,
                               const char* msg);

    int argc_;
    char** argv_;
    SurviveSimpleContext* survive_ctx_;

    std::atomic<bool> running_;
    std::thread event_thread_;

    // Client management
    std::mutex clients_mutex_;
    std::map<int, ClientCallback> clients_;
    int next_client_id_;

    // Lighthouse configuration cache
    std::mutex config_mutex_;
    ConfigMessage cached_config_;
    bool config_ready_;
};

} // namespace survive_server
