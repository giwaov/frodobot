#include "ipc_server.h"
#include "camera_manager.h"
#include "rtsp_manager.h"
#include "cJSON.h"
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <unistd.h>
#include <sys/socket.h>
#include <sys/un.h>
#include <fcntl.h>
#include <errno.h>
#include <math.h>

namespace frodo {

IpcServer::IpcServer()
    : socket_path_(nullptr), listen_fd_(-1), client_fd_(-1),
      running_(false), initialized_(false), shutdown_requested_(false),
      cam_mgr_(nullptr), rtsp_mgr_(nullptr) {
}

IpcServer::~IpcServer() {
    stop();
}

bool IpcServer::initialize(const char* socket_path, CameraManager* cam_mgr, RtspManager* rtsp_mgr) {
    if (initialized_) {
        fprintf(stderr, "IpcServer already initialized\n");
        return false;
    }

    if (!socket_path || !cam_mgr || !rtsp_mgr) {
        fprintf(stderr, "Invalid parameters for IpcServer::initialize\n");
        return false;
    }

    socket_path_ = socket_path;
    cam_mgr_ = cam_mgr;
    rtsp_mgr_ = rtsp_mgr;

    // Create Unix domain socket
    listen_fd_ = socket(AF_UNIX, SOCK_STREAM, 0);
    if (listen_fd_ < 0) {
        fprintf(stderr, "Failed to create Unix socket: %s\n", strerror(errno));
        return false;
    }

    // Set non-blocking
    int flags = fcntl(listen_fd_, F_GETFL, 0);
    fcntl(listen_fd_, F_SETFL, flags | O_NONBLOCK);

    // Remove existing socket file if it exists
    unlink(socket_path_);

    // Bind to socket path
    struct sockaddr_un addr;
    memset(&addr, 0, sizeof(addr));
    addr.sun_family = AF_UNIX;
    strncpy(addr.sun_path, socket_path_, sizeof(addr.sun_path) - 1);

    if (bind(listen_fd_, (struct sockaddr*)&addr, sizeof(addr)) < 0) {
        fprintf(stderr, "Failed to bind Unix socket to %s: %s\n", socket_path_, strerror(errno));
        close(listen_fd_);
        listen_fd_ = -1;
        return false;
    }

    // Listen for connections
    if (listen(listen_fd_, 1) < 0) {
        fprintf(stderr, "Failed to listen on Unix socket: %s\n", strerror(errno));
        close(listen_fd_);
        listen_fd_ = -1;
        unlink(socket_path_);
        return false;
    }

    initialized_ = true;
    printf("IPC server initialized on %s\n", socket_path_);
    return true;
}

bool IpcServer::start() {
    if (!initialized_) {
        fprintf(stderr, "IpcServer not initialized\n");
        return false;
    }

    running_ = true;
    printf("IPC server started\n");
    return true;
}

bool IpcServer::processEvents() {
    if (!running_) {
        return false;
    }

    // Check for shutdown request
    if (shutdown_requested_) {
        printf("Shutdown requested via IPC\n");
        return false;
    }

    // Accept new connection if no client connected
    if (client_fd_ < 0) {
        int fd = accept(listen_fd_, nullptr, nullptr);
        if (fd >= 0) {
            // Set non-blocking
            int flags = fcntl(fd, F_GETFL, 0);
            fcntl(fd, F_SETFL, flags | O_NONBLOCK);

            client_fd_ = fd;
            printf("IPC client connected\n");
        } else if (errno != EAGAIN && errno != EWOULDBLOCK) {
            fprintf(stderr, "Error accepting connection: %s\n", strerror(errno));
        }
    }

    // Process client requests
    if (client_fd_ >= 0) {
        char buffer[4096];
        ssize_t n = recv(client_fd_, buffer, sizeof(buffer) - 1, 0);

        if (n > 0) {
            buffer[n] = '\0';
            std::string request(buffer);

            // Parse and handle request
            JsonRpcRequest req;
            JsonRpcResponse resp;

            if (parseRequest(request, req)) {
                handleRequest(req, resp);
                std::string response_str = buildResponse(resp);
                send(client_fd_, response_str.c_str(), response_str.length(), 0);
            } else {
                // Parse error
                std::string error_resp = buildErrorResponse("", -32700, "Parse error");
                send(client_fd_, error_resp.c_str(), error_resp.length(), 0);
            }
        } else if (n == 0) {
            // Client disconnected
            printf("IPC client disconnected\n");
            close(client_fd_);
            client_fd_ = -1;
        } else if (errno != EAGAIN && errno != EWOULDBLOCK) {
            fprintf(stderr, "Error receiving data: %s\n", strerror(errno));
            close(client_fd_);
            client_fd_ = -1;
        }
    }

    return true;
}

void IpcServer::stop() {
    if (!running_) {
        return;
    }

    printf("Stopping IPC server...\n");
    running_ = false;

    if (client_fd_ >= 0) {
        close(client_fd_);
        client_fd_ = -1;
    }

    if (listen_fd_ >= 0) {
        close(listen_fd_);
        listen_fd_ = -1;
    }

    if (socket_path_) {
        unlink(socket_path_);
    }

    initialized_ = false;
    printf("IPC server stopped\n");
}

// Parse JSON-RPC 2.0 request
bool IpcServer::parseRequest(const std::string& json, JsonRpcRequest& req) {
    // Simple JSON parser for JSON-RPC 2.0
    req.jsonrpc = extractJsonString(json, "jsonrpc");
    req.method = extractJsonString(json, "method");
    req.id = extractJsonField(json, "id");  // Can be string, number, or null

    // Extract params object as a string
    size_t params_start = json.find("\"params\"");
    if (params_start != std::string::npos) {
        params_start = json.find(':', params_start);
        if (params_start != std::string::npos) {
            params_start++;
            // Skip whitespace
            while (params_start < json.length() && isspace(json[params_start])) {
                params_start++;
            }

            // Find matching brace or bracket
            if (params_start < json.length() && (json[params_start] == '{' || json[params_start] == '[')) {
                char open = json[params_start];
                char close = (open == '{') ? '}' : ']';
                int depth = 1;
                size_t params_end = params_start + 1;

                while (params_end < json.length() && depth > 0) {
                    if (json[params_end] == open) depth++;
                    else if (json[params_end] == close) depth--;
                    params_end++;
                }

                if (depth == 0) {
                    req.params = json.substr(params_start, params_end - params_start);
                }
            }
        }
    }

    return (req.jsonrpc == "2.0" && !req.method.empty());
}

// Handle JSON-RPC request
void IpcServer::handleRequest(const JsonRpcRequest& req, JsonRpcResponse& resp) {
    resp.jsonrpc = "2.0";
    resp.id = req.id;

    // Route to appropriate handler
    if (req.method == "camera.start") {
        handleCameraStart(req, resp);
    } else if (req.method == "camera.stop") {
        handleCameraStop(req, resp);
    } else if (req.method == "camera.get_status") {
        handleCameraGetStatus(req, resp);
    } else if (req.method == "camera.get_metrics") {
        handleCameraGetMetrics(req, resp);
    } else if (req.method == "camera.set_bitrate") {
        handleCameraSetBitrate(req, resp);
    } else if (req.method == "server.shutdown") {
        handleServerShutdown(req, resp);
    } else {
        // Method not found
        resp.error = "{\"code\":-32601,\"message\":\"Method not found\"}";
    }
}

// Build JSON-RPC response string
std::string IpcServer::buildResponse(const JsonRpcResponse& resp) {
    char buffer[4096];
    int len = 0;

    len += snprintf(buffer + len, sizeof(buffer) - len, "{\"jsonrpc\":\"2.0\",");

    if (!resp.error.empty()) {
        len += snprintf(buffer + len, sizeof(buffer) - len, "\"error\":%s,", resp.error.c_str());
    } else {
        len += snprintf(buffer + len, sizeof(buffer) - len, "\"result\":%s,", resp.result.c_str());
    }

    len += snprintf(buffer + len, sizeof(buffer) - len, "\"id\":%s}",
                    resp.id.empty() ? "null" : resp.id.c_str());

    return std::string(buffer);
}

// Build error response
std::string IpcServer::buildErrorResponse(const std::string& id, int code, const std::string& message) {
    char buffer[1024];
    std::string escaped_msg = escapeJson(message);

    snprintf(buffer, sizeof(buffer),
             "{\"jsonrpc\":\"2.0\",\"error\":{\"code\":%d,\"message\":\"%s\"},\"id\":%s}",
             code, escaped_msg.c_str(), id.empty() ? "null" : id.c_str());

    return std::string(buffer);
}

// Command handlers
void IpcServer::handleCameraStart(const JsonRpcRequest& req, JsonRpcResponse& resp) {
    // For now, return error - camera is started at daemon startup
    // Future: implement dynamic camera start/stop
    resp.result = "{\"status\":\"error\",\"message\":\"Camera already running at startup\"}";
}

void IpcServer::handleCameraStop(const JsonRpcRequest& req, JsonRpcResponse& resp) {
    // For now, return error - camera is stopped at daemon shutdown
    // Future: implement dynamic camera start/stop
    resp.result = "{\"status\":\"error\",\"message\":\"Use server.shutdown to stop daemon\"}";
}

void IpcServer::handleCameraGetStatus(const JsonRpcRequest& req, JsonRpcResponse& resp) {
    // Stream configurations
    const int widths[4] = {1920, 720, 1920, 720};
    const int heights[4] = {1080, 576, 1080, 576};
    const int fps[4] = {30, 30, 30, 30};

    // Create JSON response
    cJSON *root = cJSON_CreateObject();
    cJSON_AddStringToObject(root, "status", "ok");
    cJSON_AddBoolToObject(root, "running", cam_mgr_->isRunning());

    cJSON *streams = cJSON_CreateArray();

    for (int i = 0; i < 4; i++) {
        double data_rate = rtsp_mgr_->getDataRate(i);
        uint64_t frames = rtsp_mgr_->getFramesSent(i);
        uint64_t bytes = rtsp_mgr_->getBytesSent(i);

        // Get actual current bitrate from encoder
        int bitrate_kbps = cam_mgr_->getBitrateForChannel(i);

        // Handle NaN/Inf case
        if (!isfinite(data_rate)) {
            data_rate = 0.0;
        }

        cJSON *stream = cJSON_CreateObject();
        cJSON_AddNumberToObject(stream, "id", i);
        cJSON_AddStringToObject(stream, "url", rtsp_mgr_->getStreamUrl(i));
        cJSON_AddBoolToObject(stream, "active", cam_mgr_->isRunning());
        cJSON_AddNumberToObject(stream, "width", widths[i]);
        cJSON_AddNumberToObject(stream, "height", heights[i]);
        cJSON_AddNumberToObject(stream, "fps", fps[i]);
        cJSON_AddNumberToObject(stream, "bitrate_kbps", bitrate_kbps);
        cJSON_AddNumberToObject(stream, "data_rate_kbps", data_rate);
        cJSON_AddNumberToObject(stream, "frames_sent", (double)frames);
        cJSON_AddNumberToObject(stream, "bytes_sent", (double)bytes);
        cJSON_AddNumberToObject(stream, "clients", rtsp_mgr_->getClientCount(i));

        cJSON_AddItemToArray(streams, stream);
    }

    cJSON_AddItemToObject(root, "streams", streams);

    char *json_str = cJSON_PrintUnformatted(root);
    resp.result = std::string(json_str);
    free(json_str);
    cJSON_Delete(root);
}

void IpcServer::handleCameraGetMetrics(const JsonRpcRequest& req, JsonRpcResponse& resp) {
    // Create JSON response
    cJSON *root = cJSON_CreateObject();
    cJSON_AddStringToObject(root, "status", "ok");

    cJSON *streams = cJSON_CreateArray();

    for (int i = 0; i < 4; i++) {
        double data_rate = rtsp_mgr_->getDataRate(i);
        uint64_t frames = rtsp_mgr_->getFramesSent(i);
        uint64_t bytes = rtsp_mgr_->getBytesSent(i);

        // Handle NaN/Inf case
        if (!isfinite(data_rate)) {
            data_rate = 0.0;
        }

        // Calculate actual FPS (approximate, based on 30fps target)
        double fps = 30.0;

        cJSON *stream = cJSON_CreateObject();
        cJSON_AddNumberToObject(stream, "id", i);
        cJSON_AddNumberToObject(stream, "fps", fps);
        cJSON_AddNumberToObject(stream, "data_rate_kbps", data_rate);
        cJSON_AddNumberToObject(stream, "frames_sent", (double)frames);
        cJSON_AddNumberToObject(stream, "bytes_sent", (double)bytes);
        cJSON_AddNumberToObject(stream, "dropped_frames", 0);

        cJSON_AddItemToArray(streams, stream);
    }

    cJSON_AddItemToObject(root, "streams", streams);

    char *json_str = cJSON_PrintUnformatted(root);
    resp.result = std::string(json_str);
    free(json_str);
    cJSON_Delete(root);
}

void IpcServer::handleServerShutdown(const JsonRpcRequest& req, JsonRpcResponse& resp) {
    printf("Shutdown requested via IPC\n");
    resp.result = "{\"status\":\"ok\",\"message\":\"Shutdown initiated\"}";
    shutdown_requested_ = true;
}

// Helper functions for JSON parsing
std::string IpcServer::extractJsonField(const std::string& json, const std::string& field) {
    std::string search = "\"" + field + "\"";
    size_t pos = json.find(search);
    if (pos == std::string::npos) return "";

    pos = json.find(':', pos);
    if (pos == std::string::npos) return "";
    pos++;

    // Skip whitespace
    while (pos < json.length() && isspace(json[pos])) pos++;

    // Determine value type
    if (pos >= json.length()) return "";

    if (json[pos] == '"') {
        // String value
        pos++;
        size_t end = pos;
        while (end < json.length() && json[end] != '"') {
            if (json[end] == '\\') end++;  // Skip escaped chars
            end++;
        }
        return "\"" + json.substr(pos, end - pos) + "\"";
    } else if (json[pos] == '{' || json[pos] == '[') {
        // Object or array - find matching brace
        char open = json[pos];
        char close = (open == '{') ? '}' : ']';
        size_t start = pos;
        int depth = 1;
        pos++;

        while (pos < json.length() && depth > 0) {
            if (json[pos] == open) depth++;
            else if (json[pos] == close) depth--;
            pos++;
        }

        return json.substr(start, pos - start);
    } else {
        // Number, boolean, or null
        size_t start = pos;
        while (pos < json.length() && !isspace(json[pos]) && json[pos] != ',' && json[pos] != '}' && json[pos] != ']') {
            pos++;
        }
        return json.substr(start, pos - start);
    }
}

std::string IpcServer::extractJsonString(const std::string& json, const std::string& field) {
    std::string value = extractJsonField(json, field);
    if (value.length() >= 2 && value[0] == '"' && value[value.length()-1] == '"') {
        return value.substr(1, value.length() - 2);
    }
    return "";
}

int IpcServer::extractJsonInt(const std::string& json, const std::string& field, int default_val) {
    std::string value = extractJsonField(json, field);
    if (value.empty()) return default_val;
    return atoi(value.c_str());
}

bool IpcServer::extractJsonBool(const std::string& json, const std::string& field, bool default_val) {
    std::string value = extractJsonField(json, field);
    if (value.empty()) return default_val;
    return (value == "true");
}

std::string IpcServer::escapeJson(const std::string& str) {
    char buffer[1024];
    int len = 0;

    for (size_t i = 0; i < str.length() && len < (int)sizeof(buffer) - 3; i++) {
        char c = str[i];
        if (c == '"') {
            buffer[len++] = '\\';
            buffer[len++] = '"';
        } else if (c == '\\') {
            buffer[len++] = '\\';
            buffer[len++] = '\\';
        } else if (c == '\n') {
            buffer[len++] = '\\';
            buffer[len++] = 'n';
        } else if (c == '\r') {
            buffer[len++] = '\\';
            buffer[len++] = 'r';
        } else if (c == '\t') {
            buffer[len++] = '\\';
            buffer[len++] = 't';
        } else {
            buffer[len++] = c;
        }
    }
    buffer[len] = '\0';

    return std::string(buffer);
}

// Handle camera.set_bitrate request
void IpcServer::handleCameraSetBitrate(const JsonRpcRequest& req, JsonRpcResponse& resp) {
    // Extract parameters
    int camera_id = extractJsonInt(req.params, "camera_id", -1);
    int bitrate_kbps = extractJsonInt(req.params, "bitrate_kbps", -1);

    if (camera_id < 0 || camera_id > 1) {
        resp.error = "{\"code\":-32602,\"message\":\"Invalid camera_id (must be 0 or 1)\"}";
        return;
    }

    if (bitrate_kbps < 100 || bitrate_kbps > 20000) {
        resp.error = "{\"code\":-32602,\"message\":\"Invalid bitrate_kbps (must be 100-20000)\"}";
        return;
    }

    // Call camera manager to change bitrate
    bool success = cam_mgr_->setBitrate(camera_id, bitrate_kbps);

    if (success) {
        char buffer[256];
        snprintf(buffer, sizeof(buffer),
                 "{\"status\":\"ok\",\"camera_id\":%d,\"bitrate_kbps\":%d}",
                 camera_id, bitrate_kbps);
        resp.result = buffer;
    } else {
        resp.error = "{\"code\":-32000,\"message\":\"Failed to set bitrate\"}";
    }
}

} // namespace frodo
