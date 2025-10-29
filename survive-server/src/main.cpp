#include "server.h"
#include "pose_handler.h"
#include <iostream>
#include <csignal>
#include <atomic>
#include <memory>
#include <unistd.h>
#include <cstring>

using namespace survive_server;

// Global flag for signal handling
static std::atomic<bool> g_shutdown(false);

void signal_handler(int signum) {
    std::cout << "\nReceived signal " << signum << ", shutting down..." << std::endl;
    g_shutdown = true;
}

void print_usage(const char* program_name) {
    std::cout << "Usage: " << program_name << " [options]\n"
              << "\n"
              << "Options:\n"
              << "  --port <number>         TCP listen port (default: 9000)\n"
              << "  --help                  Show this help message\n"
              << "\n"
              << "LibSurvive options:\n"
              << "  --v <level>             Verbosity level (10-1000)\n"
              << "  --force-calibrate       Rerun calibration\n"
              << "  --lighthouse-gen <1|2>  Force lighthouse generation\n"
              << "  --config <file>         Use specific config file\n"
              << "  --no-udev               Don't use udev for device detection\n"
              << "\n"
              << "Examples:\n"
              << "  " << program_name << "\n"
              << "  " << program_name << " --port 9000 --v 100\n"
              << "  " << program_name << " --force-calibrate --lighthouse-gen 2\n"
              << std::endl;
}

int main(int argc, char* argv[]) {
    std::cout << "=== LibSurvive Position Server ===" << std::endl;
    std::cout << "Version 1.0.0" << std::endl;
    std::cout << std::endl;

    // Parse arguments for port and help
    int port = 9000;
    for (int i = 1; i < argc; i++) {
        if (strcmp(argv[i], "--help") == 0 || strcmp(argv[i], "-h") == 0) {
            print_usage(argv[0]);
            return 0;
        } else if (strcmp(argv[i], "--port") == 0 && i + 1 < argc) {
            port = atoi(argv[i + 1]);
            if (port <= 0 || port > 65535) {
                std::cerr << "Invalid port number: " << argv[i + 1] << std::endl;
                return 1;
            }
        }
    }

    // Register signal handlers
    signal(SIGINT, signal_handler);
    signal(SIGTERM, signal_handler);
    signal(SIGABRT, signal_handler);

    // Initialize pose handler (libsurvive)
    auto pose_handler = std::make_shared<PoseHandler>(argc, argv);
    if (!pose_handler->init()) {
        std::cerr << "Failed to initialize pose handler" << std::endl;
        return 1;
    }

    // Give libsurvive a moment to start up and detect devices
    std::cout << "Waiting for libsurvive to initialize..." << std::endl;
    sleep(2);

    // Start TCP server
    Server server(port, pose_handler);
    if (!server.start()) {
        std::cerr << "Failed to start server" << std::endl;
        pose_handler->stop();
        return 1;
    }

    std::cout << "\n==================================" << std::endl;
    std::cout << "Server running on port " << port << std::endl;
    std::cout << "Press Ctrl+C to stop" << std::endl;
    std::cout << "==================================\n" << std::endl;

    // Main loop - wait for shutdown signal
    while (!g_shutdown && pose_handler->is_running() && server.is_running()) {
        sleep(1);
    }

    // Cleanup
    std::cout << "\nShutting down..." << std::endl;
    server.stop();
    pose_handler->stop();

    std::cout << "Server stopped cleanly" << std::endl;
    return 0;
}
