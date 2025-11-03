#include "webserver_client.h"
#include <iostream>
#include <chrono>
#include <thread>
#include <sstream>
#include <cstring>
#include <sys/socket.h>
#include <netinet/in.h>
#include <arpa/inet.h>
#include <unistd.h>
#include <netdb.h>

#include <ixwebsocket/IXWebSocket.h>

using json = nlohmann::json;

namespace frodo {

// WebSocket client implementation using IXWebSocket
class WebServerClient::Impl {
public:
    std::string host;
    int port;
    ix::WebSocket webSocket;
    bool ws_connected{false};
    std::mutex ws_mutex;

    WebServerClient* parent;

    Impl(const std::string& h, int p, WebServerClient* parent_ptr) : host(h), port(p), parent(parent_ptr) {
        // Configure WebSocket
        std::string uri = "ws://" + host + ":" + std::to_string(port) + "/ws";
        webSocket.setUrl(uri);

        // Set up event handlers
        webSocket.setOnMessageCallback([this](const ix::WebSocketMessagePtr& msg) {
            if (msg->type == ix::WebSocketMessageType::Message) {
                if (parent) {
                    // Pass message data and binary flag to HandleMessage
                    parent->HandleMessage(msg->str, msg->binary);
                }
            } else if (msg->type == ix::WebSocketMessageType::Open) {
                std::lock_guard<std::mutex> lock(ws_mutex);
                ws_connected = true;
                std::cout << "✓ WebSocket connected" << std::endl;
            } else if (msg->type == ix::WebSocketMessageType::Close) {
                std::lock_guard<std::mutex> lock(ws_mutex);
                ws_connected = false;
                std::cout << "WebSocket disconnected" << std::endl;
            } else if (msg->type == ix::WebSocketMessageType::Error) {
                std::cerr << "WebSocket error: " << msg->errorInfo.reason << std::endl;
            }
        });
    }

    bool ConnectWebSocket() {
        try {
            std::cout << "Connecting to WebSocket: " << webSocket.getUrl() << std::endl;
            webSocket.start();
            return true;
        } catch (const std::exception& e) {
            std::cerr << "WebSocket connection exception: " << e.what() << std::endl;
            return false;
        }
    }

    void StopWebSocket() {
        try {
            webSocket.stop();
        } catch (const std::exception& e) {
            std::cerr << "WebSocket stop exception: " << e.what() << std::endl;
        }
    }

    bool IsWebSocketConnected() {
        std::lock_guard<std::mutex> lock(ws_mutex);
        return ws_connected;
    }

    bool SendWebSocketCommand(const std::string& cmd_type, const json& cmd_data) {
        if (!ws_connected) {
            return false;
        }

        try {
            // Create command structure matching Go webserver format
            json cmd;
            cmd["type"] = cmd_type;
            cmd["data"] = cmd_data;

            // Serialize to msgpack
            std::vector<uint8_t> msgpack_data = json::to_msgpack(cmd);

            // Send as binary WebSocket message
            auto result = webSocket.sendBinary(
                std::string(msgpack_data.begin(), msgpack_data.end())
            );

            return result.success;
        } catch (const std::exception& e) {
            std::cerr << "Failed to send WebSocket command: " << e.what() << std::endl;
            return false;
        }
    }

    // HTTP POST for motor commands (keep simple HTTP for commands)
    std::string HttpGet(const std::string& path) {
        int sock = socket(AF_INET, SOCK_STREAM, 0);
        if (sock < 0) return "";

        struct timeval tv;
        tv.tv_sec = 1;
        tv.tv_usec = 0;
        setsockopt(sock, SOL_SOCKET, SO_RCVTIMEO, &tv, sizeof(tv));
        setsockopt(sock, SOL_SOCKET, SO_SNDTIMEO, &tv, sizeof(tv));

        struct hostent* server = gethostbyname(host.c_str());
        if (server == nullptr) {
            close(sock);
            return "";
        }

        struct sockaddr_in server_addr;
        memset(&server_addr, 0, sizeof(server_addr));
        server_addr.sin_family = AF_INET;
        memcpy(&server_addr.sin_addr.s_addr, server->h_addr, server->h_length);
        server_addr.sin_port = htons(port);

        if (connect(sock, (struct sockaddr*)&server_addr, sizeof(server_addr)) < 0) {
            close(sock);
            return "";
        }

        std::stringstream request;
        request << "GET " << path << " HTTP/1.1\r\n";
        request << "Host: " << host << "\r\n";
        request << "Connection: close\r\n";
        request << "\r\n";

        std::string req_str = request.str();
        if (send(sock, req_str.c_str(), req_str.length(), 0) < 0) {
            close(sock);
            return "";
        }

        std::string response;
        char buffer[4096];
        ssize_t bytes_received;

        while ((bytes_received = recv(sock, buffer, sizeof(buffer) - 1, 0)) > 0) {
            buffer[bytes_received] = '\0';
            response += buffer;
        }

        close(sock);

        size_t body_start = response.find("\r\n\r\n");
        if (body_start != std::string::npos) {
            return response.substr(body_start + 4);
        }

        return response;
    }

    bool HttpPost(const std::string& path, const std::string& json_data) {
        // Similar to HttpGet but with POST
        int sock = socket(AF_INET, SOCK_STREAM, 0);
        if (sock < 0) return false;

        struct timeval tv;
        tv.tv_sec = 1;
        tv.tv_usec = 0;
        setsockopt(sock, SOL_SOCKET, SO_RCVTIMEO, &tv, sizeof(tv));
        setsockopt(sock, SOL_SOCKET, SO_SNDTIMEO, &tv, sizeof(tv));

        struct hostent* server = gethostbyname(host.c_str());
        if (server == nullptr) {
            close(sock);
            return false;
        }

        struct sockaddr_in server_addr;
        memset(&server_addr, 0, sizeof(server_addr));
        server_addr.sin_family = AF_INET;
        memcpy(&server_addr.sin_addr.s_addr, server->h_addr, server->h_length);
        server_addr.sin_port = htons(port);

        if (connect(sock, (struct sockaddr*)&server_addr, sizeof(server_addr)) < 0) {
            close(sock);
            return false;
        }

        std::stringstream request;
        request << "POST " << path << " HTTP/1.1\r\n";
        request << "Host: " << host << "\r\n";
        request << "Content-Type: application/json\r\n";
        request << "Content-Length: " << json_data.length() << "\r\n";
        request << "Connection: close\r\n";
        request << "\r\n";
        request << json_data;

        std::string req_str = request.str();
        bool success = (send(sock, req_str.c_str(), req_str.length(), 0) > 0);

        close(sock);
        return success;
    }
};

WebServerClient::WebServerClient(const std::string& host, int port)
    : host_(host),
      port_(port),
      impl_(std::make_unique<Impl>(host, port, this)) {

    ws_url_ = "ws://" + host_ + ":" + std::to_string(port_) + "/ws";
}

WebServerClient::~WebServerClient() {
    Disconnect();
}

bool WebServerClient::Connect() {
    if (connected_.load()) {
        return true;  // Already connected
    }

    // Test connection by fetching status via HTTP first
    std::string response = impl_->HttpGet("/api/status");
    if (response.empty()) {
        std::cerr << "Failed to connect to webserver at http://" << host_ << ":" << port_ << std::endl;
        return false;
    }

    std::cout << "Webserver responding at http://" << host_ << ":" << port_ << std::endl;
    std::cout << "Server status: " << response.substr(0, 80) << "..." << std::endl;

    // Connect to WebSocket for telemetry
    if (!impl_->ConnectWebSocket()) {
        std::cerr << "Failed to connect to WebSocket at " << ws_url_ << std::endl;
        return false;
    }

    running_.store(true);

    // Wait for WebSocket connection to establish
    for (int i = 0; i < 50; i++) {  // Wait up to 5 seconds
        if (impl_->IsWebSocketConnected()) {
            connected_.store(true);
            std::cout << "Connected to frodobot telemetry stream" << std::endl;
            return true;
        }
        std::this_thread::sleep_for(std::chrono::milliseconds(100));
    }

    std::cerr << "WebSocket connection timeout" << std::endl;
    running_.store(false);
    return false;
}

void WebServerClient::Disconnect() {
    if (!connected_.load()) {
        return;
    }

    running_.store(false);
    connected_.store(false);

    // Stop WebSocket client
    impl_->StopWebSocket();

    std::cout << "Disconnected from webserver" << std::endl;
}

RobotState WebServerClient::GetState() const {
    std::lock_guard<std::mutex> lock(state_mutex_);
    return current_state_;
}

bool WebServerClient::SendMotorCommand(const MotorCommand& command) {
    if (!connected_.load()) {
        return false;
    }

    try {
        // Create motor command data (matching Go webserver format)
        json cmd_data;
        cmd_data["speed"] = command.speed;
        cmd_data["angular"] = command.angular;
        cmd_data["front_led"] = command.front_led;
        cmd_data["back_led"] = command.back_led;

        // Send via WebSocket as binary msgpack
        return impl_->SendWebSocketCommand("motor", cmd_data);
    } catch (const std::exception& e) {
        std::cerr << "Failed to send motor command: " << e.what() << std::endl;
        return false;
    }
}

void WebServerClient::SetStateCallback(std::function<void(const RobotState&)> callback) {
    std::lock_guard<std::mutex> lock(callback_mutex_);
    state_callback_ = callback;
}

void WebServerClient::RunEventLoop() {
    // IXWebSocket runs its own event loop in background threads
    // This method is no longer needed but kept for API compatibility
    std::cout << "WebSocket event loop integrated with IXWebSocket" << std::endl;
}

void WebServerClient::HandleMessage(const std::string& message, bool is_binary) {
    try {
        json j;

        // Parse as msgpack for binary messages, JSON for text messages
        if (is_binary) {
            // For binary messages, convert string to byte vector and parse as msgpack
            std::vector<uint8_t> msgpack_data(message.begin(), message.end());
            j = json::from_msgpack(msgpack_data);
        } else {
            // Parse as JSON for text messages
            j = json::parse(message);
        }

        // Check if this is a command response (has "success" field) or telemetry data
        if (j.contains("success")) {
            // This is a command response
            bool success = j["success"].get<bool>();
            if (success) {
                if (j.contains("message")) {
                    std::string msg = j["message"].get<std::string>();
                    // Only log non-motor commands to reduce spam
                    if (msg.find("Motor command") == std::string::npos) {
                        std::cout << "Command succeeded: " << msg << std::endl;
                    }
                }
            } else {
                if (j.contains("error")) {
                    std::cerr << "Command failed: " << j["error"].get<std::string>() << std::endl;
                }
            }
            return; // Don't process as telemetry
        }

        // WebSocket sends SensorData directly (not wrapped)
        RobotState state = ParseSensorData(j);

        // Update current state
        {
            std::lock_guard<std::mutex> lock(state_mutex_);
            current_state_ = state;
        }

        // Call user callback if set
        {
            std::lock_guard<std::mutex> lock(callback_mutex_);
            if (state_callback_) {
                state_callback_(state);
            }
        }
    } catch (const std::exception& e) {
        // Don't spam errors - parsing failures happen occasionally
        static int error_count = 0;
        static auto last_error_time = std::chrono::steady_clock::now();
        auto now = std::chrono::steady_clock::now();

        if (++error_count % 100 == 0 ||
            std::chrono::duration_cast<std::chrono::seconds>(now - last_error_time).count() > 10) {
            std::cerr << "Telemetry parse error (" << error_count << " total): "
                      << e.what() << std::endl;
            last_error_time = now;
        }
    }
}

RobotState WebServerClient::ParseSensorData(const nlohmann::json& j) {
    RobotState state;

    // Parse JSON matching Go webserver SensorData structure
    if (j.contains("battery")) state.battery = j["battery"].get<int>();
    if (j.contains("voltage")) state.voltage = j["voltage"].get<double>();
    if (j.contains("current")) state.current = j["current"].get<double>();
    if (j.contains("power")) state.power = j["power"].get<double>();

    if (j.contains("roll")) state.roll = j["roll"].get<double>();
    if (j.contains("pitch")) state.pitch = j["pitch"].get<double>();
    if (j.contains("yaw")) state.yaw = j["yaw"].get<double>();

    if (j.contains("latitude")) state.latitude = j["latitude"].get<double>();
    if (j.contains("longitude")) state.longitude = j["longitude"].get<double>();
    if (j.contains("altitude")) state.altitude = j["altitude"].get<double>();
    if (j.contains("satellites")) state.satellites = j["satellites"].get<int>();
    if (j.contains("fix_quality")) state.fix_quality = j["fix_quality"].get<int>();
    if (j.contains("gps_heading")) state.gps_heading = j["gps_heading"].get<double>();
    if (j.contains("gps_speed")) state.gps_speed = j["gps_speed"].get<double>();

    // Motor RPMs - extract from rpms array [[timestamp, [FL, FR, BL, BR]]]
    if (j.contains("rpms") && j["rpms"].is_array() && !j["rpms"].empty()) {
        const auto& latest_rpms = j["rpms"].back();  // Get most recent
        if (latest_rpms.is_array() && latest_rpms.size() >= 2) {
            const auto& rpm_values = latest_rpms[1];
            if (rpm_values.is_array() && rpm_values.size() >= 4) {
                state.rpm_fl = rpm_values[0].get<double>();
                state.rpm_fr = rpm_values[1].get<double>();
                state.rpm_bl = rpm_values[2].get<double>();
                state.rpm_br = rpm_values[3].get<double>();
            }
        }
    }

    // Odometry
    if (j.contains("odom_x")) state.odom_x = j["odom_x"].get<double>();
    if (j.contains("odom_y")) state.odom_y = j["odom_y"].get<double>();
    if (j.contains("odom_theta")) state.odom_theta = j["odom_theta"].get<double>();
    if (j.contains("odom_linear_vel")) state.odom_linear_vel = j["odom_linear_vel"].get<double>();
    if (j.contains("odom_angular_vel")) state.odom_angular_vel = j["odom_angular_vel"].get<double>();

    // State estimation
    if (j.contains("est_x")) state.est_x = j["est_x"].get<double>();
    if (j.contains("est_y")) state.est_y = j["est_y"].get<double>();
    if (j.contains("est_vx")) state.est_vx = j["est_vx"].get<double>();
    if (j.contains("est_vy")) state.est_vy = j["est_vy"].get<double>();
    if (j.contains("est_theta")) state.est_theta = j["est_theta"].get<double>();
    if (j.contains("est_lat")) state.est_lat = j["est_lat"].get<double>();
    if (j.contains("est_lon")) state.est_lon = j["est_lon"].get<double>();
    if (j.contains("est_uncertainty")) state.est_uncertainty = j["est_uncertainty"].get<double>();
    if (j.contains("est_initialized")) state.est_initialized = j["est_initialized"].get<bool>();

    // LibSurvive
    if (j.contains("survive_pose") && j["survive_pose"].is_object()) {
        const auto& pose = j["survive_pose"];
        if (pose.contains("has_data")) {
            state.survive_has_data = pose["has_data"].get<bool>();

            if (state.survive_has_data && pose.contains("object")) {
                const auto& obj = pose["object"];
                if (obj.contains("position") && obj["position"].is_array() && obj["position"].size() >= 3) {
                    state.survive_x = obj["position"][0].get<double>();
                    state.survive_y = obj["position"][1].get<double>();
                    state.survive_z = obj["position"][2].get<double>();
                }
                if (obj.contains("rotation") && obj["rotation"].is_array() && obj["rotation"].size() >= 4) {
                    // Quaternion format is [w, x, y, z] as documented in survive_client.go:74
                    state.survive_qw = obj["rotation"][0].get<double>();
                    state.survive_qx = obj["rotation"][1].get<double>();
                    state.survive_qy = obj["rotation"][2].get<double>();
                    state.survive_qz = obj["rotation"][3].get<double>();
                }
            }
        }
    }

    if (j.contains("timestamp")) state.timestamp = j["timestamp"].get<double>();

    return state;
}

} // namespace frodo
