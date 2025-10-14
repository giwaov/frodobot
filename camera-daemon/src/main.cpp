#include "camera_manager.h"
#include "rtsp_manager.h"
#include "ipc_server.h"
#include <getopt.h>
#include <signal.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <unistd.h>

// Global quit flag
namespace frodo {
    volatile bool g_quit = false;
}

using namespace frodo;

// Signal handler
static void sigterm_handler(int sig) {
    fprintf(stderr, "Received signal %d, shutting down...\n", sig);
    g_quit = true;
}

// SIGPIPE handler
static void sigpipe_handler(int sig) {
    fprintf(stderr, "Received SIGPIPE %d\n", sig);
}

// Print usage information
static void print_usage(const char* prog_name) {
    printf("Frodo Camera Daemon - RTSP Camera Streaming Server\n\n");
    printf("Usage:\n");
    printf("  %s [options]\n\n", prog_name);
    printf("Options:\n");
    printf("  -s, --sensor <id>      Sensor ID (0=front, 1=rear) - must precede resolution options\n");
    printf("  -W, --main-width <n>   Main stream width (default: 1920)\n");
    printf("  -H, --main-height <n>  Main stream height (default: 1080)\n");
    printf("  -w, --sub-width <n>    Sub stream width (default: 720)\n");
    printf("  -h, --sub-height <n>   Sub stream height (default: 576)\n");
    printf("  -f, --fps <n>          Frames per second (default: 30)\n");
    printf("  -r, --hdr <0|1>        Enable HDR mode (default: 0)\n");
    printf("  -b, --bitrate <n>      Bitrate in kbps (default: 4096)\n");
    printf("  -g, --gop <n>          GOP size - keyframe interval (default: 15 for low latency)\n");
    printf("                         Lower = less latency but more bandwidth (5=ultra-low, 15=low, 30=medium, 50=high)\n");
    printf("  -p, --port <n>         RTSP server port (default: 554)\n");
    printf("  -i, --iq-dir <path>    IQ calibration files directory (default: /oem/usr/share/iqfiles)\n");
    printf("  -n, --npu <0|1>        Enable NPU (default: 0)\n");
    printf("  -B, --buf-share <0|1>  Enable buffer sharing (default: 1)\n");
    printf("  -I, --ipc-socket <path> IPC socket path (default: /tmp/frodo-camera.sock)\n");
    printf("  -?, --help             Show this help message\n\n");
    printf("Example:\n");
    printf("  %s -s 0 -W 1920 -H 1080 -w 720 -h 576 -f 30 -r 0 \\\n", prog_name);
    printf("            -s 1 -W 1920 -H 1080 -w 720 -h 576 -f 30 -r 0 \\\n");
    printf("            -n 0 -B 1\n\n");
    printf("RTSP Stream URLs:\n");
    printf("  rtsp://<ip>:554/live/0  - Front camera main stream\n");
    printf("  rtsp://<ip>:554/live/1  - Front camera sub stream\n");
    printf("  rtsp://<ip>:554/live/2  - Rear camera main stream\n");
    printf("  rtsp://<ip>:554/live/3  - Rear camera sub stream\n\n");
}

int main(int argc, char* argv[]) {
    // Default configuration
    SystemConfig config;
    memset(&config, 0, sizeof(config));

    // Camera 0 (front) defaults
    config.cameras[0].sensor_id = 0;
    config.cameras[0].main_width = 1920;
    config.cameras[0].main_height = 1080;
    config.cameras[0].sub_width = 720;
    config.cameras[0].sub_height = 576;
    config.cameras[0].fps = 30;
    config.cameras[0].hdr_mode = false;
    config.cameras[0].bitrate = 4096;
    config.cameras[0].gop = 15;  // Low latency: 0.5s @ 30fps

    // Camera 1 (rear) defaults
    config.cameras[1].sensor_id = 1;
    config.cameras[1].main_width = 1920;
    config.cameras[1].main_height = 1080;
    config.cameras[1].sub_width = 720;
    config.cameras[1].sub_height = 576;
    config.cameras[1].fps = 30;
    config.cameras[1].hdr_mode = false;
    config.cameras[1].bitrate = 4096;
    config.cameras[1].gop = 15;  // Low latency: 0.5s @ 30fps

    // System defaults
    config.enable_npu = false;
    config.enable_buf_share = true;
    config.iq_file_dir = "/oem/usr/share/iqfiles";

    int rtsp_port = 554;
    const char* ipc_socket_path = "/tmp/frodo-camera.sock";
    int current_sensor = -1;  // Track which sensor we're configuring

    // Command line options
    static const char* short_opts = "s:W:H:w:h:f:r:b:g:p:i:n:B:I:?";
    static const struct option long_opts[] = {
        {"sensor", required_argument, nullptr, 's'},
        {"main-width", required_argument, nullptr, 'W'},
        {"main-height", required_argument, nullptr, 'H'},
        {"sub-width", required_argument, nullptr, 'w'},
        {"sub-height", required_argument, nullptr, 'h'},
        {"fps", required_argument, nullptr, 'f'},
        {"hdr", required_argument, nullptr, 'r'},
        {"bitrate", required_argument, nullptr, 'b'},
        {"gop", required_argument, nullptr, 'g'},
        {"port", required_argument, nullptr, 'p'},
        {"iq-dir", required_argument, nullptr, 'i'},
        {"npu", required_argument, nullptr, 'n'},
        {"buf-share", required_argument, nullptr, 'B'},
        {"ipc-socket", required_argument, nullptr, 'I'},
        {"help", no_argument, nullptr, '?'},
        {nullptr, 0, nullptr, 0}
    };

    // Parse command line arguments
    int opt;
    while ((opt = getopt_long(argc, argv, short_opts, long_opts, nullptr)) != -1) {
        switch (opt) {
        case 's':
            current_sensor = atoi(optarg);
            if (current_sensor != 0 && current_sensor != 1) {
                fprintf(stderr, "Error: Invalid sensor ID %d (must be 0 or 1)\n", current_sensor);
                return 1;
            }
            break;
        case 'W':
            if (current_sensor >= 0 && current_sensor <= 1) {
                config.cameras[current_sensor].main_width = atoi(optarg);
            }
            break;
        case 'H':
            if (current_sensor >= 0 && current_sensor <= 1) {
                config.cameras[current_sensor].main_height = atoi(optarg);
            }
            break;
        case 'w':
            if (current_sensor >= 0 && current_sensor <= 1) {
                config.cameras[current_sensor].sub_width = atoi(optarg);
            }
            break;
        case 'h':
            if (current_sensor >= 0 && current_sensor <= 1) {
                config.cameras[current_sensor].sub_height = atoi(optarg);
            }
            break;
        case 'f':
            if (current_sensor >= 0 && current_sensor <= 1) {
                config.cameras[current_sensor].fps = atoi(optarg);
            }
            break;
        case 'r':
            if (current_sensor >= 0 && current_sensor <= 1) {
                config.cameras[current_sensor].hdr_mode = (atoi(optarg) != 0);
            }
            break;
        case 'b':
            if (current_sensor >= 0 && current_sensor <= 1) {
                config.cameras[current_sensor].bitrate = atoi(optarg);
            }
            break;
        case 'g':
            if (current_sensor >= 0 && current_sensor <= 1) {
                config.cameras[current_sensor].gop = atoi(optarg);
            }
            break;
        case 'p':
            rtsp_port = atoi(optarg);
            break;
        case 'i':
            config.iq_file_dir = optarg;
            break;
        case 'n':
            config.enable_npu = (atoi(optarg) != 0);
            break;
        case 'B':
            config.enable_buf_share = (atoi(optarg) != 0);
            break;
        case 'I':
            ipc_socket_path = optarg;
            break;
        case '?':
        default:
            print_usage(argv[0]);
            return (opt == '?') ? 0 : 1;
        }
    }

    // Validate configuration
    if (config.cameras[0].main_width <= 0 || config.cameras[0].main_height <= 0 ||
        config.cameras[1].main_width <= 0 || config.cameras[1].main_height <= 0) {
        fprintf(stderr, "Error: Invalid main stream dimensions\n");
        print_usage(argv[0]);
        return 1;
    }

    // Print configuration
    printf("===========================================\n");
    printf("Frodo Camera Daemon\n");
    printf("===========================================\n\n");
    printf("Configuration:\n");
    printf("  Front Camera (sensor 0):\n");
    printf("    Main: %dx%d @ %d fps%s\n",
           config.cameras[0].main_width, config.cameras[0].main_height,
           config.cameras[0].fps, config.cameras[0].hdr_mode ? " (HDR)" : "");
    printf("    Sub:  %dx%d @ %d fps\n",
           config.cameras[0].sub_width, config.cameras[0].sub_height, config.cameras[0].fps);
    printf("    Bitrate: %d kbps, GOP: %d (I-frame every %.2fs)\n",
           config.cameras[0].bitrate, config.cameras[0].gop,
           (float)config.cameras[0].gop / config.cameras[0].fps);
    printf("\n");
    printf("  Rear Camera (sensor 1):\n");
    printf("    Main: %dx%d @ %d fps%s\n",
           config.cameras[1].main_width, config.cameras[1].main_height,
           config.cameras[1].fps, config.cameras[1].hdr_mode ? " (HDR)" : "");
    printf("    Sub:  %dx%d @ %d fps\n",
           config.cameras[1].sub_width, config.cameras[1].sub_height, config.cameras[1].fps);
    printf("    Bitrate: %d kbps, GOP: %d (I-frame every %.2fs)\n",
           config.cameras[1].bitrate, config.cameras[1].gop,
           (float)config.cameras[1].gop / config.cameras[1].fps);
    printf("\n");
    printf("  System:\n");
    printf("    RTSP Port: %d\n", rtsp_port);
    printf("    IPC Socket: %s\n", ipc_socket_path);
    printf("    IQ Files: %s\n", config.iq_file_dir);
    printf("    NPU: %s\n", config.enable_npu ? "enabled" : "disabled");
    printf("    Buffer Sharing: %s\n", config.enable_buf_share ? "enabled" : "disabled");
    printf("\n");

    // Setup signal handlers
    struct sigaction sa_term;
    sa_term.sa_handler = sigterm_handler;
    sigemptyset(&sa_term.sa_mask);
    sa_term.sa_flags = 0;
    sigaction(SIGINT, &sa_term, nullptr);
    sigaction(SIGTERM, &sa_term, nullptr);

    struct sigaction sa_pipe;
    sa_pipe.sa_handler = sigpipe_handler;
    sigemptyset(&sa_pipe.sa_mask);
    sa_pipe.sa_flags = 0;
    sigaction(SIGPIPE, &sa_pipe, nullptr);

    // Create RTSP manager
    RtspManager rtsp_mgr;
    if (!rtsp_mgr.initialize(rtsp_port)) {
        fprintf(stderr, "Failed to initialize RTSP manager\n");
        return 1;
    }

    // Create camera manager
    CameraManager camera_mgr;
    if (!camera_mgr.initialize(config, &rtsp_mgr)) {
        fprintf(stderr, "Failed to initialize camera manager\n");
        rtsp_mgr.shutdown();
        return 1;
    }

    // Start streaming
    if (!camera_mgr.start()) {
        fprintf(stderr, "Failed to start camera manager\n");
        rtsp_mgr.shutdown();
        return 1;
    }

    // Create and initialize IPC server
    IpcServer ipc_server;
    if (!ipc_server.initialize(ipc_socket_path, &camera_mgr, &rtsp_mgr)) {
        fprintf(stderr, "Failed to initialize IPC server\n");
        camera_mgr.stop();
        rtsp_mgr.shutdown();
        return 1;
    }

    if (!ipc_server.start()) {
        fprintf(stderr, "Failed to start IPC server\n");
        camera_mgr.stop();
        rtsp_mgr.shutdown();
        return 1;
    }

    printf("\n===========================================\n");
    printf("Camera daemon running\n");
    printf("  RTSP streams: rtsp://<ip>:%d/live/[0-3]\n", rtsp_port);
    printf("  IPC socket: %s\n", ipc_socket_path);
    printf("Press Ctrl+C to stop\n");
    printf("===========================================\n\n");

    // Main loop - process IPC events until shutdown
    while (!g_quit) {
        // Process IPC events (non-blocking)
        if (!ipc_server.processEvents()) {
            // IPC server requested shutdown
            printf("Shutdown requested via IPC\n");
            break;
        }
        usleep(10000);  // 10ms sleep to avoid busy-waiting
    }

    // Cleanup
    printf("\nShutting down...\n");
    ipc_server.stop();
    camera_mgr.stop();
    rtsp_mgr.shutdown();

    printf("Shutdown complete\n");
    return 0;
}
