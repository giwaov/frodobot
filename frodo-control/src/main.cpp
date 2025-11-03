#include <iostream>
#include <iomanip>
#include <csignal>
#include <atomic>
#include <thread>
#include <chrono>

#include "webserver_client.h"
#include "differential_drive_controller.h"

using namespace frodo;

// Global flag for clean shutdown
std::atomic<bool> g_running{true};

void SignalHandler(int signal) {
    std::cout << "\nReceived signal " << signal << ", shutting down..." << std::endl;
    g_running.store(false);
}

void PrintBanner() {
    std::cout << "==========================================" << std::endl;
    std::cout << "  Frodobot FRC Control System v1.0.0" << std::endl;
    std::cout << "  Built with WPILib C++ Libraries" << std::endl;
    std::cout << "==========================================" << std::endl;
    std::cout << std::endl;
}

void PrintStatus(const RobotState& state, const DifferentialDriveController& controller) {
    auto pose = controller.GetPose();
    auto wheel_speeds = controller.GetWheelSpeeds();

    std::cout << "\r";  // Carriage return to overwrite line
    std::cout << "State: "
              << "Batt=" << state.battery << "% "
              << "Yaw=" << std::fixed << std::setprecision(1) << state.yaw << "° "
              << "Pose=(" << std::setprecision(2)
              << pose.X().value() << ", " << pose.Y().value() << ") "
              << "RPM=[" << std::setprecision(0)
              << state.rpm_fl << ", " << state.rpm_fr << "] "
              << "Est=" << (state.est_initialized ? "OK" : "NO") << "  ";
    std::cout << std::flush;
}

int main(int argc, char** argv) {
    // Parse command line arguments
    std::string webserver_host = "localhost";
    int webserver_port = 3000;

    if (argc > 1) {
        webserver_host = argv[1];
    }
    if (argc > 2) {
        webserver_port = std::atoi(argv[2]);
    }

    PrintBanner();

    // Register signal handlers for clean shutdown
    std::signal(SIGINT, SignalHandler);
    std::signal(SIGTERM, SignalHandler);

    std::cout << "Webserver: " << webserver_host << ":" << webserver_port << std::endl;
    std::cout << std::endl;

    // Create webserver client
    std::cout << "Connecting to frodobot webserver..." << std::endl;
    WebServerClient client(webserver_host, webserver_port);

    if (!client.Connect()) {
        std::cerr << "Failed to connect to webserver. Is it running?" << std::endl;
        std::cerr << "  Start with: make start" << std::endl;
        std::cerr << "  Or check:   make status" << std::endl;
        return 1;
    }

    std::cout << "✓ Connected to webserver" << std::endl;
    std::cout << std::endl;

    // Create differential drive controller with robot parameters
    DifferentialDriveController::RobotParameters params;
    params.wheelbase = 0.4_m;       // 400mm wheelbase
    params.wheel_radius = 0.065_m;  // 65mm radius (130mm diameter)
    params.gear_ratio = 90.0;       // 90:1 gear reduction

    DifferentialDriveController::PIDGains gains;
    gains.position_kp = 5.0;   // Higher gain for position control
    gains.heading_kp = 5.0;    // Higher gain for heading control
    gains.linear_kp = 1.0;
    gains.angular_kp = 1.0;

    DifferentialDriveController controller(params, gains);
    controller.Enable();

    std::cout << "✓ Controller initialized and enabled" << std::endl;
    std::cout << std::endl;

    // Set up state update callback
    std::atomic<int> update_count{0};
    client.SetStateCallback([&](const RobotState& state) {
        // Update controller with latest state
        controller.UpdateState(state);

        // Print status every 20 updates (~1 Hz)
        if (++update_count % 20 == 0) {
            PrintStatus(state, controller);
        }
    });

    std::cout << "Control loop started - press Ctrl+C to stop" << std::endl;
    std::cout << "Status updates every second:" << std::endl;
    std::cout << std::endl;

    // Main control loop
    auto last_time = std::chrono::steady_clock::now();
    int loop_count = 0;

    // Position setpoint: 0.5m North (0.0m East, 0.5m North)
    const double target_x = 0.0;  // East
    const double target_y = 0.5;  // North

    std::cout << "Position control active: Target = (" << target_x << "m East, " << target_y << "m North)" << std::endl;
    std::cout << std::endl;

    while (g_running.load()) {
        auto current_time = std::chrono::steady_clock::now();
        auto dt = std::chrono::duration<double>(current_time - last_time).count();
        last_time = current_time;

        // Get current state
        RobotState state = client.GetState();

        MotorCommand command;

        // Use LibSurvive position control if data is available
        if (state.survive_has_data) {
            // Transform LibSurvive coordinates to plot frame (East/North)
            // Plot X (East) = LibSurvive Y
            // Plot Y (North) = -LibSurvive X
            double current_x = state.survive_y;
            double current_y = -state.survive_x;

            // Extract heading from LibSurvive quaternion (yaw angle in radians)
            double qw = state.survive_qw;
            double qx = state.survive_qx;
            double qy = state.survive_qy;
            double qz = state.survive_qz;

            // Debug output every 50 loops (~2.5 seconds)
            if (loop_count % 50 == 0) {
                std::cout << std::endl << "Quaternion: [w=" << qw << ", x=" << qx << ", y=" << qy << ", z=" << qz << "]" << std::endl;
            }

            double heading_libsurvive = std::atan2(2.0 * (qw * qz + qx * qy), 1.0 - 2.0 * (qy * qy + qz * qz));

            // Transform heading from LibSurvive frame to plot frame
            // Since position transform is: Plot_X = LS_Y, Plot_Y = -LS_X
            // Try +90 degree rotation for heading transform
            double current_heading = heading_libsurvive + M_PI / 2.0;

            // Compute angle to target for debugging
            double error_x = target_x - current_x;
            double error_y = target_y - current_y;
            double angle_to_target = std::atan2(error_y, error_x);

            if (loop_count % 50 == 0) {
                std::cout << "Heading_LS=" << (heading_libsurvive * 180.0 / M_PI) << "° "
                          << "Heading_plot=" << (current_heading * 180.0 / M_PI) << "° " << std::endl;
                std::cout << "Debug: Pos=(" << current_x << ", " << current_y << ") "
                          << "Target=(" << target_x << ", " << target_y << ") "
                          << "Target_angle=" << (angle_to_target * 180.0 / M_PI) << "° "
                          << "Error=" << (angle_to_target - current_heading) * 180.0 / M_PI << "°" << std::endl;
            }

            command = controller.SetPositionTarget(current_x, current_y, current_heading, target_x, target_y);
        } else {
            // No LibSurvive data - maintain zero velocity
            command = controller.SetVelocity(0.0_mps, 0.0_rad_per_s);
        }

        // Send command to robot (every 10 loops = ~2Hz)
        if (++loop_count % 10 == 0) {
            client.SendMotorCommand(command);
        }

        // Run at 20Hz
        std::this_thread::sleep_for(std::chrono::milliseconds(50));
    }

    std::cout << std::endl;
    std::cout << std::endl;
    std::cout << "Shutting down..." << std::endl;

    // Stop robot before disconnecting
    MotorCommand stop_cmd{0, 0, 0, 0};
    client.SendMotorCommand(stop_cmd);

    // Disconnect from webserver
    client.Disconnect();

    std::cout << "✓ Shutdown complete" << std::endl;

    return 0;
}
