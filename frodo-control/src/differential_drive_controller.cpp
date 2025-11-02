#include "differential_drive_controller.h"
#include <iostream>
#include <cmath>

namespace frodo {

DifferentialDriveController::DifferentialDriveController()
    : DifferentialDriveController(RobotParameters(), PIDGains()) {
}

DifferentialDriveController::DifferentialDriveController(
    const RobotParameters& params,
    const PIDGains& gains)
    : params_(params),
      gains_(gains),
      kinematics_(params.wheelbase),
      odometry_(frc::Rotation2d(), 0_m, 0_m, frc::Pose2d()),
      linear_pid_(gains.linear_kp, gains.linear_ki, gains.linear_kd),
      angular_pid_(gains.angular_kp, gains.angular_ki, gains.angular_kd),
      feedforward_(gains.feedforward_ks, gains.feedforward_kv, gains.feedforward_ka) {

    std::cout << "DifferentialDriveController initialized" << std::endl;
    std::cout << "  Wheelbase: " << params_.wheelbase.value() << " m" << std::endl;
    std::cout << "  Wheel radius: " << params_.wheel_radius.value() << " m" << std::endl;
    std::cout << "  Gear ratio: " << params_.gear_ratio << ":1" << std::endl;
}

void DifferentialDriveController::UpdateState(const RobotState& state) {
    std::lock_guard<std::mutex> lock(state_mutex_);

    // Calculate time delta for distance integration
    static double last_timestamp = state.timestamp;
    double dt = state.timestamp - last_timestamp;
    last_timestamp = state.timestamp;

    current_state_ = state;

    // Update odometry from wheel speeds
    // Get current wheel speeds from motor RPMs
    double rpm_left = (state.rpm_fl + state.rpm_bl) / 2.0;  // Average left side
    double rpm_right = (state.rpm_fr + state.rpm_br) / 2.0;  // Average right side

    auto left_speed = RPMToWheelSpeed(rpm_left);
    auto right_speed = RPMToWheelSpeed(rpm_right);

    current_wheel_speeds_.left = left_speed;
    current_wheel_speeds_.right = right_speed;

    // Integrate speeds to get distances (simple Euler integration)
    if (dt > 0 && dt < 1.0) {  // Sanity check on dt
        left_distance_ += left_speed * units::second_t(dt);
        right_distance_ += right_speed * units::second_t(dt);
    }

    // Update odometry with gyro angle from AHRS
    frc::Rotation2d gyro_angle{units::degree_t(state.yaw)};
    current_pose_ = odometry_.Update(gyro_angle, left_distance_, right_distance_);
}

MotorCommand DifferentialDriveController::SetVelocity(
    units::meters_per_second_t linear_vel,
    units::radians_per_second_t angular_vel) {

    if (!enabled_) {
        return MotorCommand{0, 0, 0, 0};
    }

    return VelocityToCommand(linear_vel, angular_vel);
}

frc::Pose2d DifferentialDriveController::GetPose() const {
    return current_pose_;
}

void DifferentialDriveController::ResetPose(const frc::Pose2d& pose) {
    std::lock_guard<std::mutex> lock(state_mutex_);
    frc::Rotation2d gyro_angle{units::degree_t(current_state_.yaw)};
    // Reset distances to zero when resetting pose
    left_distance_ = 0_m;
    right_distance_ = 0_m;
    odometry_.ResetPosition(gyro_angle, left_distance_, right_distance_, pose);
    current_pose_ = pose;
}

frc::DifferentialDriveWheelSpeeds DifferentialDriveController::GetWheelSpeeds() const {
    return current_wheel_speeds_;
}

MotorCommand DifferentialDriveController::WheelSpeedsToCommand(
    const frc::DifferentialDriveWheelSpeeds& speeds) {

    // Convert wheel speeds back to chassis speeds
    auto chassis_speeds = kinematics_.ToChassisSpeeds(speeds);

    return VelocityToCommand(
        chassis_speeds.vx,
        chassis_speeds.omega
    );
}

MotorCommand DifferentialDriveController::VelocityToCommand(
    units::meters_per_second_t linear,
    units::radians_per_second_t angular) {

    // Map linear velocity to speed command (-100 to +100)
    // Max speed is ~1.2 m/s
    double speed_normalized = linear.value() / params_.max_wheel_speed.value();
    speed_normalized = std::clamp(speed_normalized, -1.0, 1.0);
    int16_t speed_cmd = static_cast<int16_t>(speed_normalized * 100.0);

    // Map angular velocity to angular command (-100 to +100)
    // Max angular velocity ~2 rad/s
    double max_angular = 2.0;  // rad/s
    double angular_normalized = angular.value() / max_angular;
    angular_normalized = std::clamp(angular_normalized, -1.0, 1.0);
    int16_t angular_cmd = static_cast<int16_t>(angular_normalized * 100.0);

    MotorCommand cmd;
    cmd.speed = speed_cmd;
    cmd.angular = angular_cmd;
    cmd.front_led = 0;
    cmd.back_led = 0;

    return cmd;
}

units::meters_per_second_t DifferentialDriveController::RPMToWheelSpeed(double rpm) const {
    // Convert motor RPM to wheel RPM (account for gear ratio)
    double wheel_rpm = rpm / params_.gear_ratio;

    // Convert wheel RPM to linear velocity
    // v = (2 * pi * r * RPM) / 60
    double velocity_mps = (2.0 * M_PI * params_.wheel_radius.value() * wheel_rpm) / 60.0;

    return units::meters_per_second_t(velocity_mps);
}

double DifferentialDriveController::WheelSpeedToRPM(units::meters_per_second_t speed) const {
    // Convert linear velocity to wheel RPM
    // RPM = (v * 60) / (2 * pi * r)
    double wheel_rpm = (speed.value() * 60.0) / (2.0 * M_PI * params_.wheel_radius.value());

    // Convert wheel RPM to motor RPM (account for gear ratio)
    double motor_rpm = wheel_rpm * params_.gear_ratio;

    return motor_rpm;
}

} // namespace frodo
