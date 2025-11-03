#pragma once

#include <string>
#include <functional>
#include <memory>
#include <atomic>
#include <thread>
#include <mutex>
#include <nlohmann/json.hpp>

namespace frodo {

/**
 * @brief Robot state data structure matching the Go webserver SensorData
 */
struct RobotState {
    // Battery
    int battery{0};
    double voltage{0.0};
    double current{0.0};
    double power{0.0};

    // Orientation (AHRS)
    double roll{0.0};
    double pitch{0.0};
    double yaw{0.0};

    // GPS
    double latitude{0.0};
    double longitude{0.0};
    double altitude{0.0};
    int satellites{0};
    int fix_quality{0};
    double gps_heading{0.0};
    double gps_speed{0.0};

    // Motor RPMs [FL, FR, BL, BR]
    double rpm_fl{0.0};
    double rpm_fr{0.0};
    double rpm_bl{0.0};
    double rpm_br{0.0};

    // Odometry (raw dead reckoning)
    double odom_x{0.0};
    double odom_y{0.0};
    double odom_theta{0.0};
    double odom_linear_vel{0.0};
    double odom_angular_vel{0.0};

    // State estimation (EKF fused)
    double est_x{0.0};
    double est_y{0.0};
    double est_vx{0.0};
    double est_vy{0.0};
    double est_theta{0.0};
    double est_lat{0.0};
    double est_lon{0.0};
    double est_uncertainty{0.0};
    bool est_initialized{false};

    // LibSurvive VR tracking
    bool survive_has_data{false};
    double survive_x{0.0};
    double survive_y{0.0};
    double survive_z{0.0};
    double survive_qw{1.0};
    double survive_qx{0.0};
    double survive_qy{0.0};
    double survive_qz{0.0};

    // Timestamp
    double timestamp{0.0};
};

/**
 * @brief Motor command to send to the webserver
 */
struct MotorCommand {
    int16_t speed{0};      // -100 to 100
    int16_t angular{0};    // -100 to 100
    int16_t front_led{0};  // 0 to 100
    int16_t back_led{0};   // 0 to 100
};

/**
 * @brief Client for communicating with the frodobot Go webserver
 *
 * Connects to the webserver WebSocket endpoint to receive real-time
 * telemetry and send motor commands.
 */
class WebServerClient {
public:
    /**
     * @brief Construct a WebSocket client
     * @param host Webserver host (e.g., "localhost" or "192.168.11.1")
     * @param port Webserver port (default: 3000)
     */
    WebServerClient(const std::string& host = "localhost", int port = 3000);
    ~WebServerClient();

    /**
     * @brief Connect to the webserver
     * @return true if connected successfully
     */
    bool Connect();

    /**
     * @brief Disconnect from the webserver
     */
    void Disconnect();

    /**
     * @brief Check if connected
     */
    bool IsConnected() const { return connected_.load(); }

    /**
     * @brief Get the latest robot state
     * @return Current robot state (thread-safe copy)
     */
    RobotState GetState() const;

    /**
     * @brief Send motor command to the robot
     * @param command Motor command to send
     * @return true if sent successfully
     */
    bool SendMotorCommand(const MotorCommand& command);

    /**
     * @brief Set callback for state updates (called at ~50Hz)
     * @param callback Function to call when new state arrives
     */
    void SetStateCallback(std::function<void(const RobotState&)> callback);

private:
    void RunEventLoop();
    void HandleMessage(const std::string& message, bool is_binary);
    RobotState ParseSensorData(const nlohmann::json& json);

    std::string host_;
    int port_;
    std::string ws_url_;

    std::atomic<bool> connected_{false};
    std::atomic<bool> running_{false};

    // State data (protected by mutex in actual implementation)
    RobotState current_state_;
    mutable std::mutex state_mutex_;

    // State update callback
    std::function<void(const RobotState&)> state_callback_;
    std::mutex callback_mutex_;

    // Event loop thread
    std::unique_ptr<std::thread> event_thread_;

    // WebSocket context (opaque - will be implemented with websocketpp)
    class Impl;
    std::unique_ptr<Impl> impl_;
};

} // namespace frodo
