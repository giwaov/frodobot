#include "server.h"
#include "pose_handler.h"
#include "ntp_sync.h"
#include <iostream>
#include <cstring>
#include <unistd.h>
#include <sys/socket.h>
#include <netinet/in.h>
#include <arpa/inet.h>
#include <netdb.h>

namespace survive_server {

Server::Server(int port, std::shared_ptr<PoseHandler> pose_handler)
    : port_(port)
    , server_socket_(-1)
    , running_(false)
    , pose_handler_(pose_handler) {
}

Server::~Server() {
    stop();
}

bool Server::start() {
    if (running_) {
        std::cerr << "Server already running" << std::endl;
        return false;
    }

    // Create socket
    server_socket_ = socket(AF_INET, SOCK_STREAM, 0);
    if (server_socket_ < 0) {
        std::cerr << "Failed to create socket: " << strerror(errno) << std::endl;
        return false;
    }

    // Set socket options
    int opt = 1;
    if (setsockopt(server_socket_, SOL_SOCKET, SO_REUSEADDR, &opt, sizeof(opt)) < 0) {
        std::cerr << "Failed to set SO_REUSEADDR: " << strerror(errno) << std::endl;
        close(server_socket_);
        return false;
    }

    // Bind to port
    struct sockaddr_in server_addr;
    std::memset(&server_addr, 0, sizeof(server_addr));
    server_addr.sin_family = AF_INET;
    server_addr.sin_addr.s_addr = INADDR_ANY;
    server_addr.sin_port = htons(port_);

    if (bind(server_socket_, (struct sockaddr*)&server_addr, sizeof(server_addr)) < 0) {
        std::cerr << "Failed to bind to port " << port_ << ": " << strerror(errno) << std::endl;
        close(server_socket_);
        return false;
    }

    // Listen for connections
    if (listen(server_socket_, 5) < 0) {
        std::cerr << "Failed to listen: " << strerror(errno) << std::endl;
        close(server_socket_);
        return false;
    }

    running_ = true;
    listen_thread_ = std::thread(&Server::listen_loop, this);

    std::cout << "Server listening on port " << port_ << std::endl;
    return true;
}

void Server::stop() {
    if (!running_) {
        return;
    }

    running_ = false;

    // Close server socket to unblock accept()
    if (server_socket_ >= 0) {
        close(server_socket_);
        server_socket_ = -1;
    }

    // Wait for listen thread
    if (listen_thread_.joinable()) {
        listen_thread_.join();
    }

    // Wait for all client threads
    std::lock_guard<std::mutex> lock(clients_mutex_);
    for (auto& thread : client_threads_) {
        if (thread.joinable()) {
            thread.join();
        }
    }
    client_threads_.clear();

    std::cout << "Server stopped" << std::endl;
}

size_t Server::client_count() const {
    std::lock_guard<std::mutex> lock(clients_mutex_);
    return client_threads_.size();
}

void Server::listen_loop() {
    while (running_) {
        struct sockaddr_in client_addr;
        socklen_t client_len = sizeof(client_addr);

        int client_socket = accept(server_socket_, (struct sockaddr*)&client_addr, &client_len);
        if (client_socket < 0) {
            if (running_) {
                std::cerr << "Failed to accept connection: " << strerror(errno) << std::endl;
            }
            continue;
        }

        // Get client IP address
        char client_ip[INET_ADDRSTRLEN];
        inet_ntop(AF_INET, &client_addr.sin_addr, client_ip, INET_ADDRSTRLEN);
        std::string client_addr_str = std::string(client_ip);

        std::cout << "Client connected from " << client_addr_str << std::endl;

        // Create thread to handle client
        std::lock_guard<std::mutex> lock(clients_mutex_);
        client_threads_.emplace_back(&Server::handle_client, this, client_socket, client_addr_str);
    }
}

void Server::handle_client(int client_socket, const std::string& client_addr) {
    std::cout << "Handling client " << client_addr << std::endl;

    // Perform NTP time synchronization
    NTPSync ntp_sync;
    bool sync_success = ntp_sync.sync_with_client(client_addr, 3);

    if (!sync_success) {
        std::cerr << "Warning: NTP time sync failed with " << client_addr
                  << ", proceeding anyway" << std::endl;
    } else {
        std::cout << "NTP time sync successful with " << client_addr
                  << ", offset: " << ntp_sync.get_offset_ms() << " ms" << std::endl;
    }

    // Send lighthouse configuration
    auto config = pose_handler_->get_config_message();
    msgpack::sbuffer config_buffer;
    msgpack::pack(config_buffer, config);
    std::vector<uint8_t> config_data(config_buffer.data(), config_buffer.data() + config_buffer.size());

    if (!send_data(client_socket, config_data)) {
        std::cerr << "Failed to send config to " << client_addr << std::endl;
        close(client_socket);
        return;
    }

    std::cout << "Sent lighthouse config to " << client_addr << std::endl;

    // Register callback for pose updates
    auto client_callback = [this, client_socket, client_addr](const PoseMessage& pose_msg) {
        msgpack::sbuffer buffer;
        msgpack::pack(buffer, pose_msg);
        std::vector<uint8_t> data(buffer.data(), buffer.data() + buffer.size());

        if (!send_data(client_socket, data)) {
            // Client disconnected
            return false;
        }
        return true;
    };

    // Register this client with the pose handler
    int client_id = pose_handler_->register_client(client_callback);

    std::cout << "Streaming pose data to " << client_addr << " (client_id=" << client_id << ")" << std::endl;

    // Keep connection alive while streaming
    // The actual streaming happens in the PoseHandler's callback
    // This thread just waits for client disconnect

    char buffer[1];
    while (running_) {
        int result = recv(client_socket, buffer, sizeof(buffer), 0);
        if (result <= 0) {
            // Client disconnected
            break;
        }
    }

    // Unregister client
    pose_handler_->unregister_client(client_id);

    close(client_socket);
    std::cout << "Client " << client_addr << " disconnected" << std::endl;
}

bool Server::send_data(int socket, const std::vector<uint8_t>& data) {
    // Send data length first (4 bytes, big-endian)
    uint32_t length = htonl(data.size());
    if (send(socket, &length, sizeof(length), MSG_NOSIGNAL) != sizeof(length)) {
        return false;
    }

    // Send data
    size_t total_sent = 0;
    while (total_sent < data.size()) {
        ssize_t sent = send(socket, data.data() + total_sent,
                           data.size() - total_sent, MSG_NOSIGNAL);
        if (sent <= 0) {
            return false;
        }
        total_sent += sent;
    }

    return true;
}

} // namespace survive_server
