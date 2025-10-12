# Motor Control System & Odometry Reference

**Date**: October 12, 2025
**Device**: Earth Rover Mini+ (Frodobot)
**STM32 Firmware**: RT-Thread based control system

---

## Table of Contents

1. [Hardware Configuration](#hardware-configuration)
2. [Motor RPM Data Structure](#motor-rpm-data-structure)
3. [RPM Calculation & Encoding](#rpm-calculation--encoding)
4. [Key Constants & Conversions](#key-constants--conversions)
5. [Control Architecture](#control-architecture)
6. [PID Control System](#pid-control-system)
7. [State Estimation Data](#state-estimation-data)
8. [Writing Custom Controllers](#writing-custom-controllers)
9. [Odometry Integration](#odometry-integration)
10. [Troubleshooting & Notes](#troubleshooting--notes)

---

## Hardware Configuration

### Motor Layout

The robot was originally designed for **4-wheel independent drive** but currently operates in **2-motor differential drive** mode:

| Position | Original Design | Current Configuration |
|----------|----------------|----------------------|
| **Front Left (FL)** | Independent motor | Controlled by Left motor |
| **Front Right (FR)** | Independent motor | Controlled by Right motor |
| **Back Left (BL)** | Independent motor | Controlled by Left motor |
| **Back Right (BR)** | Independent motor | Controlled by Right motor |

**Current Drive System:**
- **Left Motor**: Controls both left wheels (FL + BL)
- **Right Motor**: Controls both right wheels (FR + BR)
- **Drive Type**: Differential drive (skid steering)

### Encoder System

**Encoder Type**: PWM frequency feedback from motor driver FG (Frequency Generator) pins

**Encoder Specifications:**
- **Raw Resolution**: 11 pulses per motor shaft revolution (RPP)
- **Gear Reduction**: 90:1 (REDUCTION_RATIO)
- **Effective Resolution**: 11 × 90 = **990 pulses per wheel revolution**

**Hardware Connections:**
- Timer2: Right Back wheel encoder (pulse2)
- Timer3: Right Front wheel encoder (pulse3)
- Timer4: Left Back wheel encoder (pulse4)
- Timer5: Left Front wheel encoder (pulse5)

**Timer Configuration:**
- Mode: Input capture on PWM falling edges
- Frequency: 1 MHz counting frequency
- Measures: Period between encoder pulses in microseconds

### Control Loop Timing

- **Control Loop Frequency**: 100 Hz (10 ms period)
- **Timer**: Timer13 in periodic mode
- **Callback Function**: `timeout_cb()` in `hwtimer.c`

---

## Motor RPM Data Structure

### UCP Protocol RPM Report

From `ucp.h`:
```c
typedef struct ucp_rep {
    ucp_hd_t    hd;
    uint16_t    voltage;        // Battery voltage
    int16_t     rpm[4];         // Motor RPM for 4 wheels
    int16_t     acc[3];         // Accelerometer (x,y,z)
    int16_t     gyros[3];       // Gyroscope (x,y,z)
    int16_t     mag[3];         // Magnetometer (x,y,z)
    int16_t     heading;        // Heading angle (from IMU)
    uint8_t     stop_switch;    // Emergency stop status
    uint8_t     error_code;     // System error code
    uint16_t    reserve;
    uint16_t    version;        // Firmware version
} ucp_rep_t;
```

### RPM Array Index Mapping

```c
rpm[0] = Left Front (FL)
rpm[1] = Right Front (RF)
rpm[2] = Left Back (LB)
rpm[3] = Right Back (RB)
```

**Important**: These values represent **motor shaft RPM**, not wheel RPM.

**Range**: -32768 to +32767 (signed 16-bit integer)
- Positive = Forward rotation
- Negative = Backward rotation
- Zero = Stopped

**Practical Limits**:
```c
#define RPM_THRESHOLD_MAX   200   // Maximum reasonable RPM
#define RPM_THRESHOLD_MIN  -200   // Minimum reasonable RPM
```

Values outside this range typically indicate:
- Encoder errors
- Locked rotor condition
- Invalid sensor readings

---

## RPM Calculation & Encoding

### Method 1: Display RPM (in telemetry)

From `hwtimer.c:141-142`:
```c
rpm_fr = 6 * (10000 / ((PWM_FallingCount_4 * 9 * 28) / 1000));
rpm_fl = 6 * (10000 / ((PWM_FallingCount_5 * 9 * 28) / 1000));
```

**Breaking down the formula:**
1. `PWM_FallingCount_X` = Timer count between encoder pulses (in µs at 1 MHz)
2. Multiply by constants: `9 * 28 = 252`
3. Divide by 1000 (scaling)
4. Invert to get frequency: `10000 / result`
5. Multiply by 6 (calibration factor)

**Simplified form:**
```
RPM_display = 60000000 / (PWM_FallingCount × 252)
```

### Method 2: PID Control RPM (internal)

From `hwtimer.c:145-146`:
```c
speed_pid_s.pid_rpm_fr = 1000000 / PWM_FallingCount_4;
speed_pid_s.pid_rpm_fl = 1000000 / PWM_FallingCount_5;
```

**This calculates**:
- Encoder pulse frequency in Hz
- **Not actual motor RPM** - used as velocity proxy for PID loop
- Range: 0 to ~5000 Hz

**Relationship**:
```
pulse_freq_hz = 1000000 / PWM_FallingCount
motor_rpm = (pulse_freq_hz × 60) / (RPP × REDUCTION_RATIO)
motor_rpm = (pulse_freq_hz × 60) / (11 × 90)
motor_rpm = (pulse_freq_hz × 60) / 990
```

### Conversion to Wheel RPM

**Motor RPM → Wheel RPM:**
```c
float wheel_rpm = motor_rpm / REDUCTION_RATIO;
float wheel_rpm = motor_rpm / 90.0;
```

**Example:**
- Motor RPM: 1800 RPM
- Wheel RPM: 1800 / 90 = **20 RPM**

### Conversion to Linear Velocity

**Assuming wheel diameter of 100mm (0.1m):**
```c
float wheel_circumference = M_PI * wheel_diameter;  // meters
float wheel_rpm = motor_rpm / 90.0;
float linear_velocity_mps = (wheel_rpm * wheel_circumference) / 60.0;

// Simplified for 100mm wheels:
float linear_velocity_mps = (motor_rpm * M_PI * 0.1) / (60.0 * 90.0);
float linear_velocity_mps = motor_rpm / 17189.0;  // Approximate
```

**Example:**
- Motor RPM: 1800
- Wheel RPM: 20
- Linear velocity: (20 × π × 0.1) / 60 = **0.105 m/s** (0.38 km/h)

---

## Key Constants & Conversions

### System Constants

From `main.h`:

| Constant | Value | Description |
|----------|-------|-------------|
| **SECOND** | 1000 | Milliseconds per second |
| **PER** | 10 | Control loop period in ms (10ms = 100Hz) |
| **RPP** | 11 | Raw encoder pulses per motor shaft revolution |
| **REDUCTION_RATIO** | 90 | Gearbox reduction ratio (90:1) |
| **PERIOD** | 50000 | PWM period in nanoseconds (20 kHz) |
| **MIX_TARGET** | 991 | Base PID target velocity (~4 km/h) |

### Derived Constants

```c
// Weight factors for RPM calculation
Weight1 = 60 * SECOND / PER = 60 * 1000 / 10 = 6000
Weight2 = 4 * REDUCTION_RATIO * RPP = 4 * 90 * 11 = 3960
Weight3 = Weight1 / Weight2 = 6000 / 3960 ≈ 1.515
```

### Conversion Formulas

**Motor shaft to wheel:**
```
Wheel RPM = Motor RPM / 90
```

**Wheel RPM to linear velocity** (assuming 100mm diameter wheels):
```
Linear velocity (m/s) = (Wheel RPM × π × 0.1) / 60
Linear velocity (m/s) ≈ Wheel RPM / 191.0
```

**Linear velocity to wheel RPM:**
```
Wheel RPM = Linear velocity (m/s) × 191.0
```

**Differential drive kinematics:**
```
Linear velocity = (v_left + v_right) / 2
Angular velocity = (v_right - v_left) / wheelbase
```

Where:
- `v_left`, `v_right` = left and right wheel velocities (m/s)
- `wheelbase` = distance between left and right wheels (meters)

---

## Control Architecture

### Overview Diagram

```
┌────────────────────────────────────────────────────────────────┐
│                    Control Flow                                 │
└────────────────────────────────────────────────────────────────┘

Host (RV1106 Linux)
    ↓ UART (115200 baud)
UCP Protocol Command (speed, angular)
    ↓
STM32F407 (RT-Thread)
    ↓
motor_get_duty()
    ├─ Differential steering calculation
    ├─ Speed/steer input processing
    └─ Smoothing filter (optional)
    ↓
motor_move_forward/backward/left/right()
    ├─ Direction logic
    ├─ PID target setting
    └─ PWM duty calculation
    ↓
PID Controller (10ms loop in timeout_cb)
    ├─ Speed PID (per wheel)
    ├─ Heading PID (yaw correction)
    ├─ Bezier smoothing
    └─ Anti-windup & saturation
    ↓
PWM Output (20 kHz)
    ├─ TIM1 CH2: Right motor PWM
    ├─ TIM1 CH4: Left motor PWM
    ├─ GPIO A0: Left direction
    └─ GPIO D12: Right direction
    ↓
Motor Drivers (BTS7960 or similar)
    ↓
DC Motors with Encoders
    ↓
Encoder Feedback (FG pins → Timers 2-5)
    ↓
Back to PID Controller
```

### Control Modes

**1. Open Loop Mode** (`#define PID_OFF`):
- Direct PWM duty cycle control
- No feedback compensation
- Used for debugging or manual control
- Motor commands applied directly to PWM

**2. Closed Loop Mode** (default):
- PID velocity control
- Heading stabilization for straight driving
- Smooth acceleration/deceleration
- Automatic direction reversal handling

### Motor Control Thread

From `motor.c:926-949`:
```c
void motor_thread_entry(void *parameter)
{
    motor_init_pin();      // Initialize direction pins
    motor_init_pwm();      // Initialize PWM channels
    motor_init_encoder();  // Initialize encoder timers

    while (1)
    {
        if (robot_state.pwr == 1)  // Power enabled
        {
            motor_contorl(1);  // Run motor control with brake mode
        }
        else
        {
            motor_move_stop();  // Stop motors if powered off
        }

        rt_thread_mdelay(10);  // 100 Hz loop rate
    }
}
```

---

## PID Control System

### PID Control Structure

From `main.h:190-229`:
```c
typedef struct pid_motor_control_t {
    // Target values (PID setpoints)
    volatile int16_t PID_target_fr, PID_target_fl;  // Right/Left targets
    volatile int16_t PID_target_br, PID_target_bl;  // Back right/left

    // Last target values (for change detection)
    volatile int16_t PID_last_target_fr, PID_last_target_fl;

    // Smoothed targets (Bezier curve)
    volatile int16_t PID_target_fr_smooth, PID_target_fl_smooth;

    // Direction signs (0 = forward, 1 = reverse)
    volatile int16_t PID_target_sign_fr, PID_target_sign_fl;

    // PID computation signs (+1 or -1)
    volatile int8_t PID_sign_fr, PID_sign_fl;

    // Heading control target
    volatile float PID_control_yaw;  // Magnetometer yaw setpoint
} pid_motor_control;
```

### PID Target Scaling

From `pid.c:37`:
```c
int16_t MIX_TARGET = 991;  // Base target velocity (~4 km/h)
```

**How targets are set:**
```c
// From motor.c - when setting motor duty:
pid_motor.PID_target_fr = MIX_TARGET * motor_pwm_limit(duty_rf) / 100;
pid_motor.PID_target_fl = MIX_TARGET * motor_pwm_limit(duty_lf) / 100;
```

**Duty cycle range**: 0-100%
**PID target range**: 0 to MIX_TARGET (0 to 991)

**Example:**
- Commanded duty: 50%
- PID target: 991 × 50 / 100 = **495**

### PID Parameters

From `pid.c:56-72`:
```c
void PID_param_init(PID *input_pid)
{
    // Speed PID parameters
    input_pid->kp = 5.0;   // Proportional gain
    input_pid->ki = 0.5;   // Integral gain
    input_pid->kd = 0.0;   // Derivative gain (disabled)

    input_pid->limit_max = MIX_TARGET * 0.20;  // ±20% max adjustment
    input_pid->limit_min = -MIX_TARGET * 0.20;

    input_pid->error_k0 = 0;  // Current error
    input_pid->error_k1 = 0;  // Last error
    input_pid->error_k2 = 0;  // Error before last
}
```

**Heading PID** (for straight-line correction):
```c
void PID_param_dir_init(PID *dir_pid)
{
    dir_pid->kp = 0.35;  // Lower gain for heading
    dir_pid->ki = 0.0;   // No integral
    dir_pid->kd = 0.0;   // No derivative
}
```

### Heading Control Logic

**Heading PID is enabled when:**
1. Both wheels have equal non-zero targets
2. Robot has been moving straight for >1 second (100 × 10ms)
3. No recent speed changes

**Heading PID is disabled when:**
1. Motors are stopped
2. Turning (unequal wheel targets)
3. Speed changes detected
4. Extreme IMU oscillation detected

From `hwtimer.c:204-256`:
```c
// Refresh heading setpoint when stopped or during turns
if ((left_target == 0 && right_target == 0) ||
    (left_target != right_target))
{
    pid_heading_control.dir_pid_switch = 0;  // Disable heading PID
    pid_motor.PID_control_yaw = IMU_updata.imu_data[2];  // Update setpoint
}
// Enable heading PID after straight driving for 1 second
else if (equal_targets && pid_heading_control.dir_time >= 100)
{
    pid_heading_control.dir_pid_switch = 1;  // Enable closed-loop heading
}
```

### Smoothing & Acceleration

**S-curve (Bezier) smoothing** prevents jerky motion:
- Applied when target speed changes
- Gradual acceleration/deceleration
- Time constant: ~500ms for full speed change

**Moving average filter** on RPM readings:
- 10-sample window
- Reduces encoder noise
- Updates every 10ms

---

## State Estimation Data

### Robot State Structure

From `main.h:52-79`:
```c
typedef struct robot_state_t {
    int16_t rpm[4];           // Motor RPM [FL, FR, BL, BR]
    uint16_t battery;         // Battery percentage (0-100)
    float voltage;            // Voltage in V (scaled by 100)
    float current;            // Current in A (scaled by 100)
    float power;              // Power in W

    uint32_t over_loader_num;   // Overload event count
    uint32_t locked_rotor_num;  // Locked rotor event count

    uint8_t lamp;             // Lamp status
    int16_t speed;            // Commanded speed (-100 to +100)
    int16_t steer;            // Commanded steering (-100 to +100)
    uint8_t pwr;              // Peripheral power switch

    system_state_t status;    // System state (charging, running, etc.)
} robot_state_t;
```

### IMU Data Structure

From `main.h:242-271`:
```c
typedef struct IMU_data_t {
    // Raw sensor data
    int32_t acc_x, acc_y, acc_z;      // Accelerometer (scaled)
    int32_t gyro_x, gyro_y, gyro_z;   // Gyroscope (scaled)
    int32_t Mag_data[3];              // Magnetometer (scaled)

    // Bias values for calibration
    int32_t acc_bias[3];
    int32_t gyro_bias[3];
    int32_t mag_bias[3];

    // Processed orientation (from AHRS/DMP)
    float imu_data[3];    // [roll, pitch, yaw] in degrees
    int16_t heading;      // Magnetometer heading
    float yaw_filter;     // Filtered yaw

    // Calibration flags
    uint8_t IMU_calib_mode;
    uint8_t MAG_calib_mode;
    uint8_t MAG_calib_flag;

    // Vibration/oscillation detection
    OscillationLevel shock_flag;  // NO, LIGHT, MODERATE, HEAVY, EXTREME
} IMU_data;
```

### Available Sensors for State Estimation

| Sensor | Data Available | Update Rate | Notes |
|--------|---------------|-------------|-------|
| **Wheel Encoders** | Motor RPM (4 wheels) | 100 Hz | Via PWM frequency feedback |
| **IMU (MPU6050)** | Accel, Gyro, AHRS angles | 100 Hz | DMP-based sensor fusion |
| **Magnetometer (QMC5883L)** | 3-axis mag, heading | 100 Hz | Calibrated for yaw |
| **GPS (LC29HDA)** | Position, heading, speed | 1 Hz | RTK-capable, heading when moving |
| **Voltage/Current (INA226)** | Battery V, I, P | Variable | Power monitoring |

---

## Writing Custom Controllers

### Velocity Control

**1. Read Current Velocity**

```c
// Read from telemetry
extern robot_state_t robot_state;

// Convert motor RPM to wheel velocity
float motor_rpm_left = robot_state.rpm[0];   // Left front motor
float motor_rpm_right = robot_state.rpm[1];  // Right front motor

// Account for gear reduction
float wheel_rpm_left = motor_rpm_left / 90.0;
float wheel_rpm_right = motor_rpm_right / 90.0;

// Convert to linear velocity (assuming 100mm diameter wheels)
float wheel_circumference = M_PI * 0.1;  // meters
float v_left = (wheel_rpm_left * wheel_circumference) / 60.0;   // m/s
float v_right = (wheel_rpm_right * wheel_circumference) / 60.0; // m/s

// Calculate robot velocities
float linear_velocity = (v_left + v_right) / 2.0;         // m/s
float angular_velocity = (v_right - v_left) / wheelbase;  // rad/s
```

**2. Set Desired Velocity**

```c
// Prepare UCP command
ucp_ctl_cmd_t cmd;
cmd.hd.len = sizeof(ucp_ctl_cmd_t) - sizeof(ucp_hd_t);
cmd.hd.id = UCP_MOTOR_CTL;
cmd.hd.index = sequence_number++;

// Map desired velocities to command values (-100 to +100)
// Linear: positive = forward, negative = backward
// Angular: positive = turn right, negative = turn left
cmd.speed = desired_linear_speed;    // -100 to +100
cmd.angular = desired_angular_rate;  // -100 to +100

cmd.front_led = 0;  // LED control
cmd.back_led = 0;
cmd.version = 1;
cmd.reserve1 = 0;
cmd.reserve2 = 0;

// Send via UART to STM32
send_ucp_command(&cmd);
```

**3. Velocity Mapping (Approximate)**

```c
// Empirical mapping for this robot:
// speed = 100 → ~4 km/h forward
// speed = -100 → ~4 km/h backward
// angular = 100 → maximum rotation rate right
// angular = -100 → maximum rotation rate left

// To command specific velocity:
float max_linear_velocity = 1.11;  // m/s (~4 km/h)
float max_angular_velocity = 2.0;   // rad/s (approximate)

int16_t speed_cmd = (int16_t)((desired_linear_v / max_linear_velocity) * 100.0);
int16_t angular_cmd = (int16_t)((desired_angular_v / max_angular_velocity) * 100.0);

// Clamp to range
speed_cmd = CLAMP(speed_cmd, -100, 100);
angular_cmd = CLAMP(angular_cmd, -100, 100);
```

### Position Control

**1. Odometry from Wheel Encoders**

```python
# Pseudocode for dead reckoning
class WheelOdometry:
    def __init__(self, wheelbase=0.25, wheel_diameter=0.1):
        self.wheelbase = wheelbase  # meters
        self.wheel_circumference = math.pi * wheel_diameter
        self.x = 0.0
        self.y = 0.0
        self.theta = 0.0

    def update(self, rpm_left, rpm_right, dt):
        # Convert motor RPM to wheel RPM
        wheel_rpm_left = rpm_left / 90.0
        wheel_rpm_right = rpm_right / 90.0

        # Convert to linear velocities
        v_left = (wheel_rpm_left * self.wheel_circumference) / 60.0
        v_right = (wheel_rpm_right * self.wheel_circumference) / 60.0

        # Calculate robot velocities
        v = (v_left + v_right) / 2.0
        omega = (v_right - v_left) / self.wheelbase

        # Integrate to get position
        self.theta += omega * dt
        self.x += v * math.cos(self.theta) * dt
        self.y += v * math.sin(self.theta) * dt

        return self.x, self.y, self.theta
```

**2. Sensor Fusion with IMU**

```python
# Use IMU yaw instead of integrated angular velocity
class FusedOdometry(WheelOdometry):
    def update(self, rpm_left, rpm_right, imu_yaw, dt):
        # Get linear velocity from wheels
        wheel_rpm_left = rpm_left / 90.0
        wheel_rpm_right = rpm_right / 90.0
        v_left = (wheel_rpm_left * self.wheel_circumference) / 60.0
        v_right = (wheel_rpm_right * self.wheel_circumference) / 60.0
        v = (v_left + v_right) / 2.0

        # Use IMU yaw (corrected for magnetic declination)
        self.theta = math.radians(imu_yaw)

        # Integrate position
        self.x += v * math.cos(self.theta) * dt
        self.y += v * math.sin(self.theta) * dt

        return self.x, self.y, self.theta
```

**3. GPS Integration**

```python
# Absolute position correction from GPS
class GPSFusedOdometry(FusedOdometry):
    def __init__(self, *args, **kwargs):
        super().__init__(*args, **kwargs)
        self.gps_valid = False

    def update_gps(self, gps_lat, gps_lon, gps_heading, gps_speed):
        if gps_speed > 0.1:  # GPS heading only valid when moving
            # Convert GPS coordinates to local frame
            self.x, self.y = latlon_to_xy(gps_lat, gps_lon)
            self.theta = math.radians(gps_heading)
            self.gps_valid = True
```

---

## Odometry Integration

### Dead Reckoning Algorithm

**Simple Integration:**
```c
// In control loop (dt = 0.01 seconds)
void update_odometry(float rpm_left, float rpm_right, float dt)
{
    static float x = 0.0, y = 0.0, theta = 0.0;

    // Convert to velocities
    float wheel_rpm_l = rpm_left / 90.0;
    float wheel_rpm_r = rpm_right / 90.0;
    float v_l = (wheel_rpm_l * M_PI * 0.1) / 60.0;
    float v_r = (wheel_rpm_r * M_PI * 0.1) / 60.0;

    // Robot velocities
    float v = (v_l + v_r) / 2.0;
    float omega = (v_r - v_l) / WHEELBASE;

    // Integrate
    theta += omega * dt;
    x += v * cos(theta) * dt;
    y += v * sin(theta) * dt;
}
```

### Improved Integration (Runge-Kutta 2nd Order)

```c
void update_odometry_rk2(float rpm_left, float rpm_right, float dt)
{
    static float x = 0.0, y = 0.0, theta = 0.0;

    // Convert to velocities
    float v_l = rpm_to_velocity(rpm_left);
    float v_r = rpm_to_velocity(rpm_right);
    float v = (v_l + v_r) / 2.0;
    float omega = (v_r - v_l) / WHEELBASE;

    // RK2 integration (more accurate for curved paths)
    if (fabs(omega) < 1e-6) {
        // Straight line
        x += v * cos(theta) * dt;
        y += v * sin(theta) * dt;
    } else {
        // Arc
        float radius = v / omega;
        float dtheta = omega * dt;
        float dx = radius * sin(dtheta);
        float dy = radius * (1 - cos(dtheta));

        x += dx * cos(theta) - dy * sin(theta);
        y += dx * sin(theta) + dy * cos(theta);
        theta += dtheta;
    }

    // Normalize theta to [-π, π]
    theta = atan2(sin(theta), cos(theta));
}
```

### Slip Detection

```c
// Detect wheel slippage by comparing commanded vs actual velocity
bool detect_slip(float cmd_speed, float rpm_left, float rpm_right)
{
    float expected_rpm = (cmd_speed / 100.0) * MAX_RPM;
    float actual_rpm_avg = (rpm_left + rpm_right) / 2.0;

    float error_percent = fabs(expected_rpm - actual_rpm_avg) / MAX_RPM;

    return error_percent > 0.3;  // 30% error threshold
}
```

### Kalman Filter (State Estimation)

**State vector**: `[x, y, theta, v_x, v_y, omega]`

**Prediction step** (wheel odometry):
```python
def predict(state, rpm_left, rpm_right, dt):
    x, y, theta, vx, vy, omega = state

    # Update velocities from wheels
    v = rpm_to_velocity_avg(rpm_left, rpm_right)
    omega_meas = rpm_to_angular_velocity(rpm_left, rpm_right)

    # Predict next state
    x_new = x + v * np.cos(theta) * dt
    y_new = y + v * np.sin(theta) * dt
    theta_new = theta + omega * dt

    return [x_new, y_new, theta_new, vx, vy, omega_meas]
```

**Update step** (IMU/GPS correction):
```python
def update_imu(state, imu_yaw):
    # Correct heading with IMU measurement
    state[2] = imu_yaw  # Replace theta with IMU yaw

def update_gps(state, gps_x, gps_y, gps_heading):
    # Correct position and heading with GPS
    state[0] = gps_x
    state[1] = gps_y
    state[2] = gps_heading
```

---

## Troubleshooting & Notes

### Common Issues

**1. RPM Values Out of Range**

**Symptoms**: RPM > 200 or RPM < -200

**Causes**:
- Encoder disconnected or damaged
- Timer overflow (count > 2,000,000)
- Motor locked rotor condition

**Solutions**:
- Check encoder FG pin connections
- Verify motor power supply
- Check for mechanical obstructions

**2. Inconsistent RPM Between Wheels**

**Symptoms**: Left and right RPM differ significantly when driving straight

**Causes**:
- Motor calibration mismatch
- Wheel diameter differences
- Encoder resolution mismatch
- PID tuning issues

**Solutions**:
- Recalibrate PID parameters
- Check wheel diameters
- Verify encoder connections

**3. Odometry Drift**

**Symptoms**: Estimated position drifts from actual position

**Causes**:
- Wheel slippage
- Incorrect wheelbase measurement
- Encoder resolution errors
- Integration errors

**Solutions**:
- Use IMU for heading correction
- Fuse with GPS for absolute position
- Calibrate wheelbase empirically
- Implement Kalman filter

**4. Heading Oscillation**

**Symptoms**: Robot oscillates left-right when driving straight

**Causes**:
- Heading PID too aggressive
- Magnetometer interference
- Sensor noise

**Solutions**:
- Reduce heading PID gains
- Calibrate magnetometer
- Add low-pass filter to heading
- Disable heading PID if unstable

### Important Considerations

**Motor Direction:**
- Forward: Right motor DIR = HIGH, Left motor DIR = LOW
- Backward: Right motor DIR = LOW, Left motor DIR = HIGH
- This is hardware-specific; verify with your robot

**Wheel Slippage:**
- Common on smooth surfaces
- Detected by comparing wheel odometry vs IMU/GPS
- Consider wheel slip factor in odometry

**Control Loop Timing:**
- STM32 control loop: 10ms (fixed)
- Host commands: Variable rate
- Keep command rate < 100 Hz to avoid buffer overflow

**PID Windup:**
- STM32 PID has anti-windup built in
- Limit outputs to ±20% of MIX_TARGET
- Resets on direction changes

**Battery Voltage Effects:**
- Motor speed varies with battery voltage
- PWM duty cycle compensates automatically (via PID)
- Low battery may reduce maximum speed

**Temperature Effects:**
- Motors may overheat under continuous high load
- Monitor power consumption via INA226
- Implement thermal management if needed

### Calibration Procedures

**1. Wheelbase Calibration:**
```
1. Command robot to rotate 360° in place
2. Measure actual rotation angle
3. Adjust wheelbase: wheelbase_new = wheelbase_old × (360 / actual_angle)
4. Repeat until error < 1°
```

**2. Wheel Diameter Calibration:**
```
1. Command robot to drive straight 10 meters
2. Measure actual distance traveled
3. Adjust diameter: diameter_new = diameter_old × (10.0 / actual_distance)
4. Repeat until error < 1%
```

**3. Velocity Calibration:**
```
1. Command various speed values (20%, 50%, 80%, 100%)
2. Measure actual velocity (using GPS or external measurement)
3. Create lookup table or polynomial fit
4. Apply calibration in velocity controller
```

### Performance Benchmarks

**Maximum Performance** (estimated):
- Max wheel RPM: ~20 RPM (motor RPM ~1800)
- Max linear velocity: ~1.1 m/s (~4 km/h)
- Max angular velocity: ~2 rad/s (~115°/s)
- Control latency: <20ms (10ms loop + processing)

**Accuracy** (typical):
- Odometry drift: 1-5% of distance traveled (wheel slip dependent)
- Heading accuracy: ±2° with IMU, ±0.5° with GPS (when moving)
- Velocity accuracy: ±5% with PID control

---

## References

### Source Files

**STM32 Firmware** (`earth-rover-mini/Software/STM32/applications/`):
- `motor.c` - Motor control and PWM generation
- `hwtimer.c` - Control loop and RPM calculation
- `pid.c` / `pid.h` - PID controller implementation
- `ucp.h` - UART Control Protocol definitions
- `main.h` - System constants and structure definitions

**Host Software** (`frodo/`):
- `ucp.go` - UCP protocol parser
- `hardware.go` - Hardware interface
- `ahrs.go` - AHRS filter implementation
- `gps.go` - GPS data parsing
- `websocket.go` - Telemetry transmission

### External References

- **RT-Thread Documentation**: https://www.rt-thread.io/document/site/
- **STM32F407 Reference Manual**: RM0090
- **Differential Drive Kinematics**: https://www.cs.columbia.edu/~allen/F17/NOTES/icckinematics.pdf
- **Wheel Odometry**: https://www.frc-docs.firstinspires.org/en/stable/docs/software/advanced-controls/geometry/odometry.html

---

## Summary

The Frodobot's motor control system provides:

✅ **Closed-loop velocity control** via PID at 100 Hz
✅ **Wheel encoder feedback** for odometry (990 pulses/revolution)
✅ **Differential drive kinematics** for motion control
✅ **Heading stabilization** using magnetometer feedback
✅ **Multi-sensor fusion** capability (encoders, IMU, GPS)

**Key takeaways for custom controllers:**
1. RPM values are motor shaft RPM - divide by 90 for wheel RPM
2. Control loop runs at 100 Hz with 10ms period
3. Heading PID automatically engages for straight driving
4. Fuse wheel odometry with IMU/GPS for accurate position estimation
5. Monitor for wheel slip using velocity discrepancies

This system provides all necessary data for implementing sophisticated navigation algorithms including path following, obstacle avoidance, and SLAM.
