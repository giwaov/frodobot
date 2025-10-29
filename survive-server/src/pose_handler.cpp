#include "pose_handler.h"
#include <iostream>
#include <sys/time.h>
#include <cstring>

namespace survive_server {

static uint64_t get_timestamp_us() {
    struct timeval tv;
    gettimeofday(&tv, nullptr);
    return (uint64_t)tv.tv_sec * 1000000ULL + tv.tv_usec;
}

PoseHandler::PoseHandler(int argc, char** argv)
    : argc_(argc)
    , argv_(argv)
    , survive_ctx_(nullptr)
    , running_(false)
    , next_client_id_(1)
    , config_ready_(false) {
}

PoseHandler::~PoseHandler() {
    stop();
}

void PoseHandler::logger_callback(SurviveSimpleContext* ctx, SurviveLogLevel level,
                                  const char* msg) {
    (void)ctx; // Unused parameter
    const char* level_str = "INFO";
    switch (level) {
        case SURVIVE_LOG_LEVEL_ERROR:
            level_str = "ERROR";
            break;
        case SURVIVE_LOG_LEVEL_WARNING:
            level_str = "WARN";
            break;
        case SURVIVE_LOG_LEVEL_INFO:
            level_str = "INFO";
            break;
        default:
            break;
    }

    std::cout << "[libsurvive:" << level_str << "] " << msg;
    if (msg[strlen(msg) - 1] != '\n') {
        std::cout << std::endl;
    }
}

bool PoseHandler::init() {
    if (running_) {
        std::cerr << "PoseHandler already running" << std::endl;
        return false;
    }

    std::cout << "Initializing libsurvive..." << std::endl;

    // Initialize libsurvive with custom logger
    survive_ctx_ = survive_simple_init_with_logger(argc_, argv_, logger_callback);
    if (!survive_ctx_) {
        std::cerr << "Failed to initialize libsurvive" << std::endl;
        return false;
    }

    // Start libsurvive thread
    survive_simple_start_thread(survive_ctx_);

    running_ = true;
    event_thread_ = std::thread(&PoseHandler::event_loop, this);

    std::cout << "LibSurvive initialized and tracking started" << std::endl;
    return true;
}

void PoseHandler::stop() {
    if (!running_) {
        return;
    }

    running_ = false;

    // Wait for event thread
    if (event_thread_.joinable()) {
        event_thread_.join();
    }

    // Close libsurvive
    if (survive_ctx_) {
        survive_simple_close(survive_ctx_);
        survive_ctx_ = nullptr;
    }

    std::cout << "PoseHandler stopped" << std::endl;
}

void PoseHandler::event_loop() {
    struct SurviveSimpleEvent event = {};

    while (running_ && survive_simple_wait_for_event(survive_ctx_, &event) != SurviveSimpleEventType_Shutdown) {
        switch (event.event_type) {
            case SurviveSimpleEventType_PoseUpdateEvent: {
                const struct SurviveSimplePoseUpdatedEvent* pose_event =
                    survive_simple_get_pose_updated_event(&event);
                handle_pose_update(pose_event->object);
                break;
            }

            case SurviveSimpleEventType_ConfigEvent: {
                std::lock_guard<std::mutex> lock(config_mutex_);

                // Extract lighthouse configuration by iterating through all objects
                cached_config_.timestamp = get_timestamp_us();
                cached_config_.lighthouses.clear();

                int lh_id = 0;
                for (const SurviveSimpleObject* obj = survive_simple_get_first_object(survive_ctx_);
                     obj != nullptr;
                     obj = survive_simple_get_next_object(survive_ctx_, obj)) {

                    // Check if this object is a lighthouse
                    if (survive_simple_object_get_type(obj) == SurviveSimpleObject_LIGHTHOUSE) {
                        SurvivePose pose;
                        survive_simple_object_get_latest_pose(obj, &pose);

                        LighthouseInfo lh;
                        lh.id = lh_id++;
                        lh.position = {pose.Pos[0], pose.Pos[1], pose.Pos[2]};
                        lh.orientation = {pose.Rot[0], pose.Rot[1], pose.Rot[2], pose.Rot[3]};
                        cached_config_.lighthouses.push_back(lh);
                    }
                }

                config_ready_ = true;
                std::cout << "Lighthouse configuration updated: "
                         << cached_config_.lighthouses.size() << " base stations" << std::endl;
                break;
            }

            case SurviveSimpleEventType_DeviceAdded: {
                const struct SurviveSimpleObjectEvent* obj_event =
                    survive_simple_get_object_event(&event);
                std::cout << "Device added: " << survive_simple_object_name(obj_event->object)
                         << " (" << survive_simple_serial_number(obj_event->object) << ")" << std::endl;
                break;
            }

            default:
                break;
        }
    }
}

void PoseHandler::handle_pose_update(const SurviveSimpleObject* obj) {
    // Get pose data
    SurvivePose pose;
    SurviveVelocity velocity;
    uint32_t timecode = survive_simple_object_get_latest_pose(obj, &pose);
    survive_simple_object_get_latest_velocity(obj, &velocity);

    // Create object pose data
    ObjectPose obj_pose;
    obj_pose.name = survive_simple_object_name(obj);
    obj_pose.serial = survive_simple_serial_number(obj);
    obj_pose.position = {pose.Pos[0], pose.Pos[1], pose.Pos[2]};
    obj_pose.rotation = {pose.Rot[0], pose.Rot[1], pose.Rot[2], pose.Rot[3]};
    obj_pose.velocity = {velocity.Pos[0], velocity.Pos[1], velocity.Pos[2]};
    obj_pose.angular_velocity = {velocity.AxisAngleRot[0], velocity.AxisAngleRot[1], velocity.AxisAngleRot[2]};

    // Create pose message
    PoseMessage msg;
    msg.timestamp = get_timestamp_us();
    msg.tracker_time = timecode;
    msg.objects.push_back(obj_pose);

    // Send to all registered clients
    std::lock_guard<std::mutex> lock(clients_mutex_);
    for (auto it = clients_.begin(); it != clients_.end(); ) {
        if (!it->second(msg)) {
            // Client callback returned false, remove client
            std::cout << "Client " << it->first << " callback failed, removing" << std::endl;
            it = clients_.erase(it);
        } else {
            ++it;
        }
    }
}

ConfigMessage PoseHandler::get_config_message() {
    std::lock_guard<std::mutex> lock(config_mutex_);

    if (!config_ready_) {
        // If config not ready yet, wait a bit
        // In production, might want to wait on a condition variable
        std::cerr << "Warning: Lighthouse config not ready yet, returning empty config" << std::endl;
        ConfigMessage empty_config;
        empty_config.timestamp = get_timestamp_us();
        return empty_config;
    }

    // Update timestamp and return cached config
    cached_config_.timestamp = get_timestamp_us();
    return cached_config_;
}

int PoseHandler::register_client(ClientCallback callback) {
    std::lock_guard<std::mutex> lock(clients_mutex_);
    int client_id = next_client_id_++;
    clients_[client_id] = callback;
    std::cout << "Registered client " << client_id << " (total clients: " << clients_.size() << ")" << std::endl;
    return client_id;
}

void PoseHandler::unregister_client(int client_id) {
    std::lock_guard<std::mutex> lock(clients_mutex_);
    clients_.erase(client_id);
    std::cout << "Unregistered client " << client_id << " (remaining clients: " << clients_.size() << ")" << std::endl;
}

} // namespace survive_server
