#pragma once

#include <atomic>
#include <memory>
#include <thread>
#include <vector>
#include <mutex>
#include <functional>

namespace survive_server {

class PoseHandler; // Forward declaration

class Server {
public:
    Server(int port, std::shared_ptr<PoseHandler> pose_handler);
    ~Server();

    // Start the server (non-blocking)
    bool start();

    // Stop the server
    void stop();

    // Check if server is running
    bool is_running() const { return running_; }

    // Get number of connected clients
    size_t client_count() const;

private:
    // Server listening loop
    void listen_loop();

    // Handle client connection in separate thread
    void handle_client(int client_socket, const std::string& client_addr);

    // Send data to client
    bool send_data(int socket, const std::vector<uint8_t>& data);

    int port_;
    int server_socket_;
    std::atomic<bool> running_;
    std::shared_ptr<PoseHandler> pose_handler_;

    std::thread listen_thread_;
    std::vector<std::thread> client_threads_;
    mutable std::mutex clients_mutex_;
};

} // namespace survive_server
