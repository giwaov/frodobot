#pragma once

#include <frc/controller/PIDController.h>
#include <frc/controller/ProfiledPIDController.h>
#include <frc/controller/SimpleMotorFeedforward.h>
#include <frc/controller/HolonomicDriveController.h>
#include <frc/kinematics/DifferentialDriveKinematics.h>
#include <frc/kinematics/DifferentialDriveOdometry.h>
#include <frc/geometry/Pose2d.h>
#include <frc/geometry/Rotation2d.h>
#include <frc/trajectory/Trajectory.h>
#include <units/length.h>
#include <units/velocity.h>
#include <units/acceleration.h>
#include <units/angle.h>
#include <units/angular_velocity.h>
#include <units/voltage.h>
#include <units/time.h>

#include "webserver_client.h"

namespace frodo {

/**
 * @brief Differential drive controller using FRC control libraries
 *
 * Provides:
 * - PID control for linear and angular velocity
 * - Trajectory following
 * - Telemetry integration
 * - Motor command generation
 */
class DifferentialDriveController {
public:
    /**
     * @brief Physical robot parameters
     */
    struct RobotParameters {
        // Wheelbase (distance between left and right wheels)
        units::meter_t wheelbase{0.4_m};  // 400mm

        // Wheel radius
        units::meter_t wheel_radius{0.065_m};  // 65mm (130mm diameter)

        // Gear ratio (motor to wheel)
        double gear_ratio{90.0};  // 90:1

        // Maximum wheel speed
        units::meters_per_second_t max_wheel_speed{1.2_mps};  // ~4.3 km/h

        // Maximum linear acceleration
        units::meters_per_second_squared_t max_linear_accel{0.5_mps_sq};

        // Maximum angular acceleration
        units::radians_per_second_squared_t max_angular_accel{2.0_rad_per_s_sq};
    };

    /**
     * @brief PID tuning parameters
     */
    struct PIDGains {
        // Linear velocity PID
        double linear_kp{1.0};
        double linear_ki{0.0};
        double linear_kd{0.0};

        // Angular velocity PID
        double angular_kp{1.0};
        double angular_ki{0.0};
        double angular_kd{0.0};

        // Position PID (for trajectory following)
        double position_kp{1.0};
        double position_ki{0.0};
        double position_kd{0.0};

        // Heading PID (for trajectory following)
        double heading_kp{1.0};
        double heading_ki{0.0};
        double heading_kd{0.0};

        // Feedforward gains (voltage = kS + kV*velocity + kA*acceleration)
        units::volt_t feedforward_ks{0.1_V};  // Static friction
        decltype(units::volt_t{} / units::meters_per_second_t{}) feedforward_kv{0.5_V / 1_mps};  // Velocity term
        decltype(units::volt_t{} / units::meters_per_second_squared_t{}) feedforward_ka{0.1_V / 1_mps_sq};  // Acceleration term
    };

    /**
     * @brief Construct the controller
     */
    DifferentialDriveController(
        const RobotParameters& params,
        const PIDGains& gains
    );

    /**
     * @brief Construct the controller with default parameters
     */
    DifferentialDriveController();

    /**
     * @brief Update controller with latest robot state
     * @param state Current robot state from webserver
     */
    void UpdateState(const RobotState& state);

    /**
     * @brief Set desired velocities (open-loop velocity control)
     * @param linear_vel Desired linear velocity (m/s)
     * @param angular_vel Desired angular velocity (rad/s)
     * @return Motor command to send to webserver
     */
    MotorCommand SetVelocity(
        units::meters_per_second_t linear_vel,
        units::radians_per_second_t angular_vel
    );

    /**
     * @brief Position control using LibSurvive feedback
     * @param current_x Current X position (East) in meters
     * @param current_y Current Y position (North) in meters
     * @param current_heading Current heading in radians (from LibSurvive)
     * @param target_x Target X position (East) in meters
     * @param target_y Target Y position (North) in meters
     * @return Motor command to reach target position
     */
    MotorCommand SetPositionTarget(
        double current_x,
        double current_y,
        double current_heading,
        double target_x,
        double target_y
    );

    /**
     * @brief Get current estimated pose from odometry
     */
    frc::Pose2d GetPose() const;

    /**
     * @brief Reset odometry to a specific pose
     */
    void ResetPose(const frc::Pose2d& pose);

    /**
     * @brief Get current wheel speeds from telemetry
     */
    frc::DifferentialDriveWheelSpeeds GetWheelSpeeds() const;

    /**
     * @brief Enable/disable controller
     */
    void Enable() { enabled_ = true; }
    void Disable() { enabled_ = false; }
    bool IsEnabled() const { return enabled_; }

private:
    // Convert wheel speeds to motor command (speed/angular) for webserver
    MotorCommand WheelSpeedsToCommand(const frc::DifferentialDriveWheelSpeeds& speeds);

    // Convert velocity to motor command (open-loop)
    MotorCommand VelocityToCommand(
        units::meters_per_second_t linear,
        units::radians_per_second_t angular
    );

    // Convert motor RPM to wheel speed
    units::meters_per_second_t RPMToWheelSpeed(double rpm) const;

    // Convert wheel speed to motor RPM
    double WheelSpeedToRPM(units::meters_per_second_t speed) const;

    // Robot parameters
    RobotParameters params_;
    PIDGains gains_;

    // FRC control components
    frc::DifferentialDriveKinematics kinematics_;
    frc::DifferentialDriveOdometry odometry_;

    // PID controllers
    frc::PIDController linear_pid_;
    frc::PIDController angular_pid_;

    // Feedforward
    frc::SimpleMotorFeedforward<units::meters> feedforward_;

    // Current state
    RobotState current_state_;
    mutable std::mutex state_mutex_;

    // Controller state
    bool enabled_{false};
    frc::Pose2d current_pose_{};
    frc::DifferentialDriveWheelSpeeds current_wheel_speeds_{};
    units::meter_t left_distance_{0_m};
    units::meter_t right_distance_{0_m};
};

} // namespace frodo
