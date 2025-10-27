#ifndef IPC_SERVER_H
#define IPC_SERVER_H

#include <string>
#include <functional>
#include <map>

namespace frodo {

// Forward declarations
class CameraManager;
class RtspManager;

// JSON-RPC 2.0 request structure
struct JsonRpcRequest {
    std::string jsonrpc;  // Always "2.0"
    std::string method;   // Method name (e.g., "camera.start")
    std::string params;   // Parameters as JSON string
    std::string id;       // Request ID (empty for notifications)
};

// JSON-RPC 2.0 response structure
struct JsonRpcResponse {
    std::string jsonrpc;  // Always "2.0"
    std::string result;   // Result as JSON string (empty if error)
    std::string error;    // Error as JSON string (empty if success)
    std::string id;       // Request ID from the request
};

// IPC server for JSON-RPC 2.0 over Unix domain socket
class IpcServer {
public:
    IpcServer();
    ~IpcServer();

    // Initialize the IPC server
    // socket_path: Path to Unix domain socket (e.g., "/tmp/frodo-camera.sock")
    bool initialize(const char* socket_path, CameraManager* cam_mgr, RtspManager* rtsp_mgr);

    // Start the IPC server (non-blocking, runs in event loop)
    bool start();

    // Process events (should be called in main loop)
    // Returns false if server should shutdown
    bool processEvents();

    // Stop the IPC server
    void stop();

    // Check if server is running
    bool isRunning() const { return running_; }

private:
    // Parse JSON-RPC 2.0 request from raw JSON string
    bool parseRequest(const std::string& json, JsonRpcRequest& req);

    // Handle a JSON-RPC request and generate response
    void handleRequest(const JsonRpcRequest& req, JsonRpcResponse& resp);

    // Build JSON-RPC response string
    std::string buildResponse(const JsonRpcResponse& resp);

    // Build JSON-RPC error response
    std::string buildErrorResponse(const std::string& id, int code, const std::string& message);

    // Command handlers
    void handleCameraStart(const JsonRpcRequest& req, JsonRpcResponse& resp);
    void handleCameraStop(const JsonRpcRequest& req, JsonRpcResponse& resp);
    void handleCameraGetStatus(const JsonRpcRequest& req, JsonRpcResponse& resp);
    void handleCameraGetMetrics(const JsonRpcRequest& req, JsonRpcResponse& resp);
    void handleCameraSetBitrate(const JsonRpcRequest& req, JsonRpcResponse& resp);
    void handleServerShutdown(const JsonRpcRequest& req, JsonRpcResponse& resp);

    // Helper functions for JSON parsing
    std::string extractJsonField(const std::string& json, const std::string& field);
    std::string extractJsonString(const std::string& json, const std::string& field);
    int extractJsonInt(const std::string& json, const std::string& field, int default_val = 0);
    bool extractJsonBool(const std::string& json, const std::string& field, bool default_val = false);
    std::string escapeJson(const std::string& str);

    const char* socket_path_;
    int listen_fd_;          // Listening socket
    int client_fd_;          // Connected client socket (-1 if no client)
    bool running_;
    bool initialized_;
    bool shutdown_requested_;

    CameraManager* cam_mgr_;
    RtspManager* rtsp_mgr_;
};

} // namespace frodo

#endif // IPC_SERVER_H
