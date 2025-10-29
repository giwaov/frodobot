# LibSurvive Server - Quick Start Guide

## Prerequisites

Before building, ensure you have the required dependencies:

```bash
# Ubuntu/Debian
sudo apt-get install \
    build-essential \
    cmake \
    libmsgpack-dev \
    libusb-1.0-0-dev \
    liblapacke-dev \
    libopenblas-dev \
    libx11-dev \
    zlib1g-dev \
    freeglut3-dev \
    libatlas-base-dev

# Install udev rules for Vive devices
sudo cp ../lib/libsurvive/useful_files/81-vive.rules /etc/udev/rules.d/
sudo udevadm control --reload-rules && sudo udevadm trigger
```

## Building

### Step 1: Initialize and build libsurvive

```bash
# From the project root
make build-libsurvive
```

This will build the libsurvive library that the server depends on.

### Step 2: Build survive-server

```bash
make build-survive-server
```

This will:
1. Run cmake to configure the build
2. Compile the survive-server application
3. Output the binary to `survive-server/build/survive-server`

## Running

### Start the Server

```bash
# Using the control script
./survive-server-ctl.sh start

# Or use make
make start-survive-server

# Or run directly
./survive-server/build/survive-server
```

The server will:
1. Initialize libsurvive and detect Vive devices
2. Start calibration if needed (first run)
3. Begin tracking all detected devices
4. Listen for client connections on port 9000

### Check Status

```bash
./survive-server-ctl.sh status
# or
make status-survive-server
```

### View Logs

```bash
# View recent logs
./survive-server-ctl.sh logs

# Follow logs in real-time
./survive-server-ctl.sh logs -f
# or
make tail-survive-server
```

### Stop the Server

```bash
./survive-server-ctl.sh stop
# or
make stop-survive-server
```

## Testing Connection

### Test from Host Machine

```bash
# Test if server is listening
./survive-server-ctl.sh test localhost 9000

# Or manually
telnet localhost 9000
```

### Test from Rover

The rover needs to connect to the host machine's IP address on port 9000. Make sure:
1. Firewall allows incoming connections on port 9000
2. Host and rover are on the same network (or have route to each other)

```bash
# On rover
telnet <host_ip> 9000
```

## Configuration Options

The server accepts all standard libsurvive command-line options:

```bash
# Run with verbose logging
./survive-server/build/survive-server --v 100

# Force recalibration
./survive-server/build/survive-server --force-calibrate

# Specify lighthouse generation
./survive-server/build/survive-server --lighthouse-gen 2

# Use custom port
./survive-server/build/survive-server --port 8000

# Combine multiple options
./survive-server/build/survive-server --port 9000 --v 150 --lighthouse-gen 2
```

## Protocol

### Connection Flow

```
1. Client connects to server on port 9000
2. Server performs NTP time sync with client (3 attempts)
3. Server sends lighthouse configuration (MessagePack)
4. Server continuously streams pose updates (MessagePack)
```

### Message Format

**Config Message:**
```json
{
    "type": "config",
    "timestamp": <microseconds>,
    "lighthouses": [
        {
            "id": 0,
            "position": [x, y, z],
            "orientation": [qw, qx, qy, qz]
        }
    ]
}
```

**Pose Message:**
```json
{
    "type": "pose",
    "timestamp": <microseconds>,
    "tracker_time": <libsurvive_timecode>,
    "objects": [
        {
            "name": "TR0",
            "serial": "LHR-12345678",
            "position": [x, y, z],
            "rotation": [qw, qx, qy, qz],
            "velocity": [vx, vy, vz],
            "angular_velocity": [wx, wy, wz]
        }
    ]
}
```

All messages are prefixed with a 4-byte length field (big-endian).

## Troubleshooting

### Server won't start

1. Check if another instance is running: `make status-survive-server`
2. Check if devices are detected: `lsusb | grep Valve`
3. Verify udev rules are installed
4. Make sure SteamVR is closed
5. Check logs: `./survive-server-ctl.sh logs`

### No devices detected

1. Plug in a Vive tracker/controller/HMD
2. Ensure lighthouses are powered on and visible
3. Check USB connection: `lsusb | grep Valve`
4. Verify udev rules: `ls -la /etc/udev/rules.d/81-vive.rules`

### Calibration takes too long

- Calibration on first run can take 10-30 seconds
- Ensure tracked object has clear view of all lighthouses
- Keep object stationary during calibration
- Subsequent runs will use cached calibration (much faster)

### Client can't connect

1. Check server is running: `make status-survive-server`
2. Check firewall: `sudo ufw allow 9000/tcp`
3. Test connection: `./survive-server-ctl.sh test <host_ip> 9000`
4. Verify network connectivity between host and client

### Poor tracking quality

1. Minimize reflective surfaces in the room
2. Ensure good lighthouse visibility
3. Avoid bright lights or sunlight
4. Increase distance between lighthouses
5. Force recalibration: `./survive-server-ctl.sh start --force-calibrate`

## Performance Notes

- CPU usage: ~2-5% on modern processors
- Memory usage: ~50-100 MB
- Network bandwidth: ~5-10 KB/s per tracked object
- Update rate: 60-120 Hz per object (varies by device type)
- Latency: < 10ms from hardware to network send

## Development

### Rebuilding After Changes

```bash
# Clean and rebuild
make clean-survive-server
make build-survive-server

# Or just rebuild (faster)
cd survive-server/build && make

# Rebuild and restart
make clean-survive-server && make build-survive-server && make restart-survive-server
```

### Debugging

```bash
# Run with GDB
gdb survive-server/build/survive-server

# Run with valgrind
valgrind --leak-check=full survive-server/build/survive-server

# Run with verbose libsurvive output
./survive-server/build/survive-server --v 1000
```

## Next Steps

1. **Build a client**: See `survive-server/README.md` for client implementation examples
2. **Integrate with rover**: Connect from the rover and parse MessagePack data
3. **Visualize data**: Use the included web visualization tools
4. **Calibrate system**: Run once with all lighthouses visible for best accuracy

## References

- Full README: `survive-server/README.md`
- LibSurvive docs: `lib/libsurvive/README.md`
- MessagePack: https://msgpack.org/
- Protocol definitions: `survive-server/src/protocol.h`
