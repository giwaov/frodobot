# Frodo Camera Daemon

A high-performance RTSP camera streaming server for the Earth Rover Mini Plus, featuring dual camera support with hardware-accelerated H.265 encoding.

## Features

- **Dual Camera Support**: Front and rear cameras with independent configuration
- **Dual Resolution Streams**: Main (1920x1080) and sub (720x576) streams per camera
- **Hardware H.265 Encoding**: ~120 FPS encoding rate via Rockchip MPP
- **Zero-Copy Pipeline**: DMA buffers for optimal performance
- **RTSP Server**: Standard RTSP/RTP protocol on port 554
- **Low Latency**: 50-100ms glass-to-glass latency
- **HDR Support**: Optional HDR mode per camera
- **Command Line Interface**: Full CLI control for prototyping

## Architecture

```
┌─────────────────┐
│  GC2093 Camera  │ (Front + Rear)
└────────┬────────┘
         │ MIPI CSI-2
         ↓
┌─────────────────┐     ┌──────────────┐     ┌──────────────┐
│   Rockchip ISP  │────→│ Video Input  │────→│ Video Encode │
│   (Hardware)    │     │   (VI)       │     │   (VENC)     │
└─────────────────┘     └──────────────┘     └──────┬───────┘
                                                     │ H.265
                                                     ↓
                                              ┌──────────────┐
                                              │ RTSP Server  │
                                              │  (Port 554)  │
                                              └──────────────┘
```

## Prerequisites

### Hardware
- Earth Rover Mini Plus hardware (RV1106G3 SoC)
- ADB connection to device

### Build Requirements
- Docker Desktop (for macOS/Linux/Windows)
- Rockchip libraries (included in `../earth-rover-mini/Software/Linux/toolchain`)
- 2GB free disk space

## Building

The camera-daemon uses Docker-based cross-compilation to ARM with a uClibc toolchain. This ensures consistent builds across all platforms (macOS, Linux, Windows).

### Quick Build

```bash
cd camera-daemon
./docker-build.sh
```

The binary will be created at `build/camera-daemon` (284KB).

### Build Process Details

The build system:
1. **Creates Docker image** with Bootlin ARMv7 uClibc cross-compiler
2. **Mounts source directories**:
   - `camera-daemon/` (this project)
   - `../earth-rover-mini/` (for Rockchip libraries)
3. **Runs CMake** with custom toolchain file
4. **Compiles** C++ source to ARM binary
5. **Links** against device libraries pulled from Earth Rover

### Build Architecture

```
┌─────────────────────────────────────────────────────┐
│ Docker Container (linux/amd64)                      │
│                                                     │
│  ┌──────────────────────────────────────────┐     │
│  │ Bootlin ARMv7 uClibc Toolchain           │     │
│  │ - arm-buildroot-linux-uclibcgnueabihf-gcc│     │
│  │ - arm-buildroot-linux-uclibcgnueabihf-g++│     │
│  └──────────────────────────────────────────┘     │
│                        ↓                            │
│  ┌──────────────────────────────────────────┐     │
│  │ Source Files (mounted from host)         │     │
│  │ - src/main.cpp                           │     │
│  │ - src/camera_manager.cpp                 │     │
│  │ - src/rtsp_manager.cpp                   │     │
│  └──────────────────────────────────────────┘     │
│                        ↓                            │
│  ┌──────────────────────────────────────────┐     │
│  │ Device Libraries (from Earth Rover)      │     │
│  │ - librockchip_mpp.so                     │     │
│  │ - librkaiq.so                            │     │
│  │ - librockit_full.so                      │     │
│  │ - libsample_comm.a                       │     │
│  │ - librtsp.a                              │     │
│  └──────────────────────────────────────────┘     │
│                        ↓                            │
│              ARMv7 ELF Binary                      │
│           (camera-daemon, 284KB)                   │
└─────────────────────────────────────────────────────┘
```

### Manual Build Steps

If you need to customize the build:

```bash
# 1. Build Docker image
docker build --platform linux/amd64 -t camera-daemon-builder .

# 2. Run build in container
docker run --rm --platform linux/amd64 \
  -v "$PWD:/build/camera-daemon" \
  -v "$PWD/../earth-rover-mini:/build/earth-rover-mini" \
  -w /build/camera-daemon \
  camera-daemon-builder \
  /bin/bash -c "
    mkdir -p build && cd build
    cmake -DCMAKE_TOOLCHAIN_FILE=../docker-toolchain.cmake ..
    make -j\$(nproc)
  "
```

### Troubleshooting Build Issues

#### Docker Platform Errors

If you see "exec format error" or architecture mismatches:

```bash
# Ensure Docker is running x86-64 emulation (for Apple Silicon)
docker buildx ls

# Rebuild with explicit platform
docker build --platform linux/amd64 --no-cache -t camera-daemon-builder .
```

#### Missing Libraries

If linking fails with "cannot find -lxxx":

```bash
# Verify device libraries exist
ls -la ../earth-rover-mini/Software/Linux/toolchain/media/lib/

# Pull fresh libraries from device
adb pull /oem/usr/lib/librockchip_mpp.so.0 ../earth-rover-mini/Software/Linux/toolchain/media/lib/
adb pull /oem/usr/lib/librkaiq.so ../earth-rover-mini/Software/Linux/toolchain/media/lib/
adb pull /oem/usr/lib/librockit_full.so ../earth-rover-mini/Software/Linux/toolchain/media/lib/
```

#### Clean Build

```bash
# Remove build artifacts and rebuild
rm -rf build
./docker-build.sh
```

### Build Output

A successful build produces:

```
==========================================
Build complete!
Binary: /Users/username/devel/frodo/camera-daemon/build/camera-daemon
==========================================
```

Verify the binary:

```bash
file build/camera-daemon
# Output: camera-daemon: ELF 32-bit LSB shared object, ARM, EABI5 version 1 (SYSV),
#         dynamically linked, interpreter /lib/ld-uClibc.so.0, with debug_info, not stripped
```

## Deployment

### Quick Deploy (For Testing)

The `/tmp` directory is writable and persists across reboots:

```bash
# Connect to device (if not already connected)
adb connect 10.227.1.117

# Push binary to /tmp
adb push build/camera-daemon /tmp/camera-daemon

# Set permissions
adb shell "chmod +x /tmp/camera-daemon"

# Run immediately
adb shell "/tmp/camera-daemon -s 0 -W 1920 -H 1080 -w 720 -h 576 -f 30 -r 0 -s 1 -W 1920 -H 1080 -w 720 -h 576 -f 30 -r 0"
```

### Permanent Install (Read-Only /oem)

To install permanently, remount `/oem` as read-write:

```bash
# Remount /oem as read-write
adb shell "mount -o remount,rw /oem"

# Push binary
adb push build/camera-daemon /oem/usr/bin/camera-daemon

# Set permissions
adb shell "chmod +x /oem/usr/bin/camera-daemon"

# Remount as read-only (recommended)
adb shell "mount -o remount,ro /oem"
```

**Note**: The `/oem` partition is typically mounted read-only. Remounting as read-write should be done with caution.

## Usage

### Basic Usage

```bash
camera-daemon \
  -s 0 -W 1920 -H 1080 -w 720 -h 576 -f 30 -r 0 \
  -s 1 -W 1920 -H 1080 -w 720 -h 576 -f 30 -r 0 \
  -n 0 -B 1
```

### Command Line Options

| Option | Description | Default |
|--------|-------------|---------|
| `-s, --sensor <id>` | Sensor ID (0=front, 1=rear) | - |
| `-W, --main-width <n>` | Main stream width | 1920 |
| `-H, --main-height <n>` | Main stream height | 1080 |
| `-w, --sub-width <n>` | Sub stream width | 720 |
| `-h, --sub-height <n>` | Sub stream height | 576 |
| `-f, --fps <n>` | Frames per second | 30 |
| `-r, --hdr <0\|1>` | Enable HDR mode | 0 |
| `-b, --bitrate <n>` | Bitrate in kbps | 4096 |
| `-p, --port <n>` | RTSP server port | 554 |
| `-i, --iq-dir <path>` | IQ calibration files directory | /oem/usr/share/iqfiles |
| `-n, --npu <0\|1>` | Enable NPU | 0 |
| `-B, --buf-share <0\|1>` | Enable buffer sharing | 1 |
| `-?, --help` | Show help message | - |

### Parameter Order

**Important**: The `-s` (sensor) parameter must appear **before** the resolution/FPS parameters for that sensor.

Example:
```bash
# Correct: -s 0 before its parameters
camera-daemon -s 0 -W 1920 -H 1080 -f 30 -s 1 -W 1280 -H 720 -f 30

# Wrong: parameters before -s
camera-daemon -W 1920 -H 1080 -s 0  # Won't work!
```

### RTSP Stream URLs

After starting, the following RTSP streams are available:

| Stream | URL | Resolution | FPS | Bitrate |
|--------|-----|------------|-----|---------|
| Front Main | `rtsp://10.227.1.117:554/live/0` | 1920×1080 | 30 | ~4 Mbps |
| Front Sub | `rtsp://10.227.1.117:554/live/1` | 720×576 | 30 | ~1.5 Mbps |
| Rear Main | `rtsp://10.227.1.117:554/live/2` | 1920×1080 | 30 | ~4 Mbps |
| Rear Sub | `rtsp://10.227.1.117:554/live/3` | 720×576 | 30 | ~1.5 Mbps |

Replace `10.227.1.117` with your device's actual IP address.

## Examples

### Example 1: Standard Dual Camera (1080p + 720p)

```bash
camera-daemon \
  -s 0 -W 1920 -H 1080 -w 720 -h 576 -f 30 -r 0 \
  -s 1 -W 1920 -H 1080 -w 720 -h 576 -f 30 -r 0
```

### Example 2: Both Cameras at 720p (Lower Bandwidth)

```bash
camera-daemon \
  -s 0 -W 1280 -H 720 -w 640 -h 480 -f 30 -r 0 \
  -s 1 -W 1280 -H 720 -w 640 -h 480 -f 30 -r 0 \
  -b 2048
```

### Example 3: Front Camera with HDR, Rear Camera Standard

```bash
camera-daemon \
  -s 0 -W 1920 -H 1080 -w 720 -h 576 -f 30 -r 1 \
  -s 1 -W 1920 -H 1080 -w 720 -h 576 -f 30 -r 0
```

### Example 4: Custom RTSP Port

```bash
camera-daemon \
  -s 0 -W 1920 -H 1080 -w 720 -h 576 -f 30 -r 0 \
  -s 1 -W 1920 -H 1080 -w 720 -h 576 -f 30 -r 0 \
  -p 8554
```
RTSP URLs will be `rtsp://<ip>:8554/live/0`, etc.

## Running on Device

### Prerequisites

Before starting the camera daemon, ensure no other process is using the cameras:

```bash
# Check for other camera processes
adb shell "ps | grep -E '(camera|rtsp|sample_demo)'"

# Stop conflicting processes
adb shell "killall sample_demo_dual_camera"
```

### Foreground (For Testing)

```bash
adb shell
/tmp/camera-daemon \
  -s 0 -W 1920 -H 1080 -w 720 -h 576 -f 30 -r 0 \
  -s 1 -W 1920 -H 1080 -w 720 -h 576 -f 30 -r 0
```

Press `Ctrl+C` to stop.

### Background (Detached)

```bash
# Start in background with logging
adb shell "nohup /tmp/camera-daemon \
  -s 0 -W 1920 -H 1080 -w 720 -h 576 -f 30 -r 0 \
  -s 1 -W 1920 -H 1080 -w 720 -h 576 -f 30 -r 0 \
  > /tmp/camera-daemon.log 2>&1 &"

# Alternative: use setsid for proper daemonization
adb shell "setsid sh -c '/tmp/camera-daemon \
  -s 0 -W 1920 -H 1080 -w 720 -h 576 -f 30 -r 0 \
  -s 1 -W 1920 -H 1080 -w 720 -h 576 -f 30 -r 0 \
  > /tmp/camera-daemon.log 2>&1 &'"
```

### Check Status

```bash
# Check if process is running
adb shell "ps | grep camera-daemon"

# Check RTSP port
adb shell "netstat -tuln | grep 554"

# View logs
adb shell "tail -f /tmp/camera-daemon.log"
```

### Stop

```bash
adb shell "killall camera-daemon"
```

## Viewing Streams

### Using VLC

```bash
vlc rtsp://10.227.1.117:554/live/0
```

### Using FFmpeg

```bash
# View stream
ffplay rtsp://10.227.1.117:554/live/0

# Record to file
ffmpeg -i rtsp://10.227.1.117:554/live/0 -c copy output.mp4
```

### Using GStreamer

```bash
gst-launch-1.0 rtspsrc location=rtsp://10.227.1.117:554/live/0 ! \
  rtph265depay ! h265parse ! avdec_h265 ! autovideosink
```

### Using Python OpenCV

```python
import cv2

cap = cv2.VideoCapture("rtsp://10.227.1.117:554/live/0")
while True:
    ret, frame = cap.read()
    if not ret:
        break
    cv2.imshow("RTSP Stream", frame)
    if cv2.waitKey(1) & 0xFF == ord('q'):
        break
cap.release()
```

## Performance

- **Encoding Rate**: ~120 FPS @ 1080p (4× real-time)
- **Output FPS**: 30 FPS per stream
- **Latency**: 50-100ms glass-to-glass
- **CPU Usage**: 5-10% (encoding offloaded to hardware)
- **Memory**: ~106 MB RSS
- **Bandwidth**: ~11 Mbps total (4 streams)

## Troubleshooting

### Camera Not Detected

```bash
# Check kernel logs
adb shell "dmesg | grep gc2093"

# Check video devices
adb shell "ls -l /dev/video*"

# Check I2C
adb shell "i2cdetect -y 3"  # Rear camera
adb shell "i2cdetect -y 4"  # Front camera
```

### RTSP Server Not Starting

```bash
# Check if port 554 is already in use
adb shell "netstat -tuln | grep 554"

# Try a different port
camera-daemon -p 8554 ...

# Check permissions
adb shell "ls -l /oem/usr/bin/camera-daemon"
```

### No Video Stream

```bash
# View daemon logs
adb shell "tail -100 /tmp/camera-daemon.log"

# Check ISP initialization
adb shell "dmesg | grep rkisp"

# Test with VLC verbose mode
vlc -vvv rtsp://10.227.1.117:554/live/0
```

### Low Frame Rate

```bash
# Check encoding performance in logs
adb shell "grep 'Stream thread' /tmp/camera-daemon.log"

# Reduce resolution
camera-daemon -s 0 -W 1280 -H 720 ...

# Reduce bitrate
camera-daemon -b 2048 ...
```

## Project Structure

```
camera-daemon/
├── CMakeLists.txt          # CMake build configuration
├── README.md               # This file
├── Dockerfile              # Docker image for cross-compilation
├── docker-build.sh         # Automated build script
├── docker-toolchain.cmake  # CMake toolchain file for ARM uClibc
├── include/
│   ├── camera_manager.h    # Camera manager class definition
│   └── rtsp_manager.h      # RTSP server wrapper class
└── src/
    ├── main.cpp            # Entry point with CLI argument parsing
    ├── camera_manager.cpp  # Camera pipeline implementation
    └── rtsp_manager.cpp    # RTSP server implementation
```

### Build System Files

- **Dockerfile**: Ubuntu 20.04 base with Bootlin ARMv7 uClibc toolchain (stable-2024.02-1)
- **docker-build.sh**: Shell script that builds Docker image and runs CMake/make inside container
- **docker-toolchain.cmake**: CMake cross-compilation settings (compiler paths, include dirs, sysroot)
- **CMakeLists.txt**: Build targets, library linking (librockchip_mpp, librkaiq, librockit_full, libsample_comm, librtsp)

## Development

### Code Style

- C++11 standard
- Classes in `frodo` namespace
- RAII for resource management
- Thread-safe RTSP access with mutex

### Library Dependencies

The camera daemon links against several libraries:

**Shared Libraries (runtime dependencies on device):**
- `librockchip_mpp.so` - Rockchip Media Processing Platform (video encoding)
- `librkaiq.so` - Rockchip Auto Image Quality (ISP control)
- `librockit_full.so` - Rockchip toolkit (RK_MPI_* functions, logging)

**Static Libraries (linked at build time):**
- `libsample_comm.a` - Rockchip sample helper functions (VI/VENC setup)
- `librtsp.a` - RTSP server implementation

**Important Notes:**
- All libraries were compiled with **uClibc**, not glibc
- The build uses Bootlin ARMv7 uClibc toolchain to match the device's libc
- Some symbols in static libraries reference uClibc-specific functions (e.g., `__ctype_b`)
- Linker flag `--noinhibit-exec` allows building despite unresolved symbols
- Unresolved symbols are satisfied at runtime by device libraries

### Adding New Features

When modifying the code:

1. **Test build**: Run `./docker-build.sh` to verify compilation
2. **Check symbols**: Use `nm` to inspect binary dependencies
3. **Test on device**: Deploy to `/tmp` and test before installing to `/oem`
4. **Monitor logs**: Check `/tmp/camera-daemon.log` for runtime errors

### Future Plans

- JSON-RPC IPC interface for Go webserver integration
- Dynamic stream reconfiguration
- Performance metrics collection
- WebRTC support
- Snapshot capture
- Video recording

## References

- [Earth Rover Mini Repository](https://github.com/frodobots-org/earth-rover-mini)
- [Camera System Documentation](../docs/camera-system.md)
- [Rockchip MPP Documentation](https://github.com/rockchip-linux/mpp)
- [RTSP RFC 2326](https://www.rfc-editor.org/rfc/rfc2326)

## License

See main Frodo project for license information.

## Support

For issues and questions:
- Create an issue in the Frodo repository
- Reference the camera-system.md documentation
- Include logs from `/tmp/camera-daemon.log`
