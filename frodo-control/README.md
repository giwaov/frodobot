# Frodo Control - FRC-based Robot Controller

A C++ control system for the Frodobot rover using FIRST Robotics Competition (FRC) WPILib libraries.

## Overview

This is a separate C++ process that runs on the device and acts as a client to the main Go webserver. It implements sophisticated control algorithms using the proven FRC control libraries including:

- **PID Controllers** - For velocity and position control
- **Profiled PID Controllers** - For smooth motion with constraints
- **Feedforward Models** - For accurate motor voltage prediction
- **Differential Drive Kinematics** - For converting between chassis and wheel velocities
- **Odometry** - For dead-reckoning position estimation

## Architecture

```
┌─────────────────────────────────────────────────────────────┐
│                     Frodo Control (C++)                     │
│                                                             │
│  ┌──────────────────┐         ┌───────────────────────┐   │
│  │ WebServer Client │◄────────┤ WebSocket Client      │   │
│  │   (telemetry)    │         │ ws://localhost:3000/ws│   │
│  └────────┬─────────┘         └───────────────────────┘   │
│           │                              ~50Hz             │
│           ▼                                                 │
│  ┌──────────────────────────────────────────────────────┐  │
│  │   DifferentialDriveController (FRC WPILib)          │  │
│  │  - PID velocity control                             │  │
│  │  - Differential drive kinematics                    │  │
│  │  - Odometry integration                             │  │
│  │  - Feedforward compensation                         │  │
│  └────────┬─────────────────────────────────────────────┘  │
│           │                                                 │
│           ▼                                                 │
│  ┌──────────────────┐         ┌───────────────────────┐   │
│  │ Motor Commands   │────────►│ HTTP POST Client      │   │
│  │ (speed, angular) │         │ /api/motor            │   │
│  └──────────────────┘         └───────────────────────┘   │
└───────────────────────────────────┼─────────────────────────┘
                                    │
                                    ▼
┌───────────────────────────────────────────────────────────┐
│              Frodobot Go Webserver                        │
│  - Streams telemetry via WebSocket /ws (~50Hz)           │
│  - Receives motor commands via HTTP POST /api/motor      │
│  - Forwards commands to STM32 via UCP protocol           │
└───────────────────────────────────────────────────────────┘
            │
            ▼
       STM32 (UCP)
```

## Project Structure

```
frodo-control/
├── CMakeLists.txt              # CMake build configuration
├── README.md                   # This file
├── include/
│   ├── webserver_client.h      # WebSocket/HTTP client for telemetry
│   └── differential_drive_controller.h  # FRC-based controller
├── src/
│   ├── main.cpp                # Entry point
│   ├── webserver_client.cpp    # Client implementation
│   └── differential_drive_controller.cpp  # Controller implementation
└── build/                      # Build output (generated)
    └── frodo-control           # Compiled binary
```

## Building

### Prerequisites

**Required:**
- **CMake**: Version 3.13 or higher
- **Git**: For fetching dependencies

**For ARM Cross-Compilation (uClibc):**
- **Bootlin uClibc Toolchain**: ARMv7 EABIHF with GCC 12.3.0
  - Download: https://toolchains.bootlin.com/downloads/releases/toolchains/armv7-eabihf/tarballs/armv7-eabihf--uclibc--stable-2024.02-1.tar.bz2
  - Extract to: `/home/johnathan/devel/frodobot/toolchains/`
  - Run relocate script: `./relocate-sdk.sh`

**For x86_64 Local Build:**
- **GCC/Clang**: With C++17 support
- **System Libraries**: libpthread, libm, libz

### Build for ARM (Device)

The ARM build uses a uClibc cross-compilation toolchain for compatibility with embedded devices.

```bash
# From project root
make build-control-arm
```

This will:
1. Use the ARM uClibc toolchain file (`frodo-control/arm-uclibc-toolchain.cmake`)
2. Cross-compile for ARMv7 with GCC 12.3.0 (uClibc)
3. Statically link all application libraries
4. Create `frodo-control/build-arm-uclibc/frodo-control` binary (2.0 MB)

**What's included statically:**
- WPILib v2024.3.2 (wpilibc, wpimath, wpiutil, wpinet, ntcore, hal)
- Protobuf 3.21.12
- zlib 1.3.1
- IXWebSocket v11.4.5
- nlohmann/json (header-only)
- libgcc and libstdc++ (via `-static-libgcc -static-libstdc++`)

**Dynamic dependencies (uClibc only):**
- libc.so.0 (uClibc)
- ld-uClibc.so.1 (uClibc dynamic linker)

### Build for Local Testing (x86_64)

For development and testing on your local machine:

```bash
cd frodo-control
mkdir -p build
cd build
cmake -DCMAKE_BUILD_TYPE=Release ..
make -j$(nproc)
```

This creates a native x86_64 binary for testing control algorithms without deploying to device.

### Build System Details

**CMake Configuration:**
- Uses `FetchContent` to automatically download:
  - nlohmann/json v3.11.3
  - IXWebSocket v11.4.5
- Uses `find_package()` to locate WPILib libraries
- ARM cross-compilation via toolchain file

**ARM uClibc Sysroot:**
- Location: `/home/johnathan/devel/frodobot/arm-sysroot-uclibc`
- Contains pre-built ARM uClibc libraries and headers
- Used by toolchain file to find dependencies

**Toolchain File (`arm-uclibc-toolchain.cmake`):**
```cmake
set(CMAKE_SYSTEM_NAME Linux)
set(CMAKE_SYSTEM_PROCESSOR arm)
set(UCLIBC_TOOLCHAIN /path/to/toolchains/armv7-eabihf--uclibc--stable-2024.02-1)
set(CMAKE_C_COMPILER ${UCLIBC_TOOLCHAIN}/bin/arm-buildroot-linux-uclibcgnueabihf-gcc)
set(CMAKE_CXX_COMPILER ${UCLIBC_TOOLCHAIN}/bin/arm-buildroot-linux-uclibcgnueabihf-g++)
set(CMAKE_FIND_ROOT_PATH /path/to/arm-sysroot-uclibc)
set(CMAKE_EXE_LINKER_FLAGS "-static-libgcc -static-libstdc++ -pthread")
```

### Rebuilding Dependencies

If you need to rebuild the ARM uClibc libraries from scratch:

**1. Download and setup Bootlin uClibc toolchain:**
```bash
cd /home/johnathan/devel/frodobot
mkdir -p toolchains && cd toolchains
wget https://toolchains.bootlin.com/downloads/releases/toolchains/armv7-eabihf/tarballs/armv7-eabihf--uclibc--stable-2024.02-1.tar.bz2
tar xjf armv7-eabihf--uclibc--stable-2024.02-1.tar.bz2
cd armv7-eabihf--uclibc--stable-2024.02-1
./relocate-sdk.sh
```

**2. Build zlib for ARM uClibc:**
```bash
cd /home/johnathan/devel/frodobot
wget https://zlib.net/zlib-1.3.1.tar.gz
tar xzf zlib-1.3.1.tar.gz && cd zlib-1.3.1

export UCLIBC_TOOLCHAIN=/home/johnathan/devel/frodobot/toolchains/armv7-eabihf--uclibc--stable-2024.02-1
CC=$UCLIBC_TOOLCHAIN/bin/arm-buildroot-linux-uclibcgnueabihf-gcc \
AR=$UCLIBC_TOOLCHAIN/bin/arm-buildroot-linux-uclibcgnueabihf-ar \
  ./configure --prefix=/home/johnathan/devel/frodobot/arm-sysroot-uclibc --static

make -j$(nproc) && make install
```

**3. Build Protobuf 3.21.12 for ARM uClibc:**
```bash
cd /home/johnathan/devel/frodobot
./build-uclibc-deps.sh
```

**4. Build WPILib for ARM uClibc:**
```bash
cd /home/johnathan/devel/frodobot
# First, patch WPILib for uClibc (execinfo.h compatibility)
# Then run:
./build-wpilib-uclibc.sh
```

Note: WPILib requires a patch for uClibc compatibility (execinfo.h not available).
The patch is in `allwpilib/wpiutil/src/main/native/unix/StackTrace.cpp`

### Troubleshooting

**Error: `mutex` in namespace `std` does not name a type**
- Solution: Add `#include <mutex>` to header files

**Error: Protobuf compiler not found**
- Ensure host protoc is installed: `sudo apt-get install protobuf-compiler`
- ARM protoc cannot run on x86 host

**Error: WPILib headers not found**
- Verify ARM sysroot contains WPILib headers:
  ```bash
  ls /path/to/arm-sysroot/include/wpimath/frc/controller/
  ```

**Error: Binary won't run on device ("not found" error)**
- Device likely uses uClibc instead of glibc
- Use the uClibc toolchain build process documented above
- Binary must be built with matching C library (uClibc vs glibc)

**Error: C++20 features not available**
- Use Bootlin toolchain with GCC 12.3.0 (included in uClibc toolchain)

## Deploying

### Deploy to Device

```bash
make deploy-control
```

This will:
1. Build the ARM binary
2. Connect to the device via ADB
3. Push the binary to `/data/apps/frodo-control`
4. Push the control script to `/data/apps/frodo-control-ctl.sh`

## Running

### Start Frodo Control

```bash
# On host machine
make start-control

# Or directly on device
adb shell /data/apps/frodo-control-ctl.sh start
```

### Stop Frodo Control

```bash
make stop-control
```

### Check Status

```bash
make status-control
```

### View Logs

```bash
make logs-control
```

## Integration with Webserver

The control process connects to the Go webserver at `localhost:3000` and:

1. **Receives Telemetry** (via WebSocket at ~50Hz):
   - **Connection**: `ws://localhost:3000/ws`
   - **Protocol**: WebSocket with JSON messages
   - **Data**: Complete SensorData structure including:
     - Battery voltage and current
     - Motor RPMs (4 wheels)
     - IMU orientation (roll, pitch, yaw)
     - GPS position and heading
     - State estimator output (EKF)
     - LibSurvive VR tracking data
   - **Latency**: ~2-5ms (much lower than HTTP polling)

2. **Sends Motor Commands** (via HTTP POST):
   - **Endpoint**: `POST http://localhost:3000/api/motor`
   - Speed: -100 to +100 (linear velocity)
   - Angular: -100 to +100 (rotation rate)
   - LED controls (front/back)

### Adding Motor Command Endpoint to Webserver

The Go webserver needs to expose a `/api/motor` endpoint:

```go
// In webserver.go
http.HandleFunc("/api/motor", func(w http.ResponseWriter, r *http.Request) {
    if r.Method != "POST" {
        http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
        return
    }

    var cmd struct {
        Type string `json:"type"`
        Data struct {
            Speed    int16 `json:"speed"`
            Angular  int16 `json:"angular"`
            FrontLED int16 `json:"front_led"`
            BackLED  int16 `json:"back_led"`
        } `json:"data"`
    }

    if err := json.NewDecoder(r.Body).Decode(&cmd); err != nil {
        http.Error(w, err.Error(), http.StatusBadRequest)
        return
    }

    // Send motor command via UCP
    serialPortMutex.Lock()
    err := WriteMotorControl(serialPort, cmd.Data.Speed, cmd.Data.Angular,
                             cmd.Data.FrontLED, cmd.Data.BackLED)
    serialPortMutex.Unlock()

    if err != nil {
        http.Error(w, err.Error(), http.StatusInternalServerError)
        return
    }

    w.WriteHeader(http.StatusOK)
    json.NewEncoder(w).Encode(map[string]bool{"success": true})
})
```

## Robot Parameters

Default configuration in `differential_drive_controller.h`:

```cpp
struct RobotParameters {
    units::meter_t wheelbase{0.4_m};          // 400mm between wheels
    units::meter_t wheel_radius{0.065_m};     // 65mm radius (130mm diameter)
    double gear_ratio{90.0};                  // 90:1 motor gear reduction
    units::meters_per_second_t max_wheel_speed{1.2_mps};  // ~4.3 km/h max
};
```

## Control Modes

### Current Implementation (Idle Mode)

The controller currently maintains zero velocity (idle state) while:
- Receiving and processing telemetry at ~20Hz
- Updating odometry from wheel speeds
- Tracking robot pose

### Future Modes

1. **Teleop Mode**: Accept joystick/gamepad input
2. **Autonomous Mode**: Follow pre-programmed trajectories
3. **Trajectory Following**: Use `HolonomicDriveController` for path tracking
4. **Vision Tracking**: Use LibSurvive or GPS for position control

## PID Tuning

PID gains are configurable in `differential_drive_controller.h`:

```cpp
struct PIDGains {
    // Linear velocity PID
    double linear_kp{1.0};
    double linear_ki{0.0};
    double linear_kd{0.0};

    // Angular velocity PID
    double angular_kp{1.0};
    double angular_ki{0.0};
    double angular_kd{0.0};

    // Feedforward gains
    units::volt_t feedforward_ks{0.1_V};       // Static friction
    units::volt_t feedforward_kv{0.5_V / 1_mps};   // Velocity term
    units::volt_t feedforward_ka{0.1_V / 1_mps_sq}; // Acceleration term
};
```

## Dependencies

- **WPILib C++**: FRC control libraries (PID, kinematics, odometry)
- **nlohmann/json**: JSON parsing (header-only)
- **WebSocket++**: WebSocket client (header-only, future use)
- **Asio**: Async networking (header-only, required by WebSocket++)

All header-only libraries are automatically fetched by CMake via `FetchContent`.

## License

This project uses the WPILib libraries which are BSD-licensed. See [WPILib License](https://github.com/wpilibsuite/allwpilib/blob/main/LICENSE.txt).

## References

- [WPILib C++ Documentation](https://github.wpilib.org/allwpilib/docs/release/cpp/index.html)
- [FRC Control System](https://docs.wpilib.org/en/stable/docs/software/advanced-controls/introduction/index.html)
- [Differential Drive Kinematics](https://docs.wpilib.org/en/stable/docs/software/kinematics-and-odometry/differential-drive-kinematics.html)
- [PID Control](https://docs.wpilib.org/en/stable/docs/software/advanced-controls/controllers/pidcontroller.html)
