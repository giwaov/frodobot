# Frodobot Web Server

A high-performance web server for the Earth Rover Mini robot that provides real-time sensor data streaming via WebSocket and HTTP APIs.

## Features

- **Direct Hardware Access Mode**: Reads sensor data directly from STM32 via UART (UCP protocol)
- **API Proxy Mode**: Proxies requests to frodobot.bin API
- **Real-time WebSocket Streaming**: Stream sensor data at up to 50Hz
- **AHRS Filtering**: Madgwick filter for drift-free orientation tracking
- **CRC16 Validation**: Ensures data integrity with hardware checksums
- **GPS Integration**: Reads GPS data from /dev/ttyS2
- **Debug Mode**: Real-time console output for troubleshooting

## Architecture

### Direct Mode (Recommended)
```
STM32 → /dev/ttyS0 (UCP Protocol) → Go Webserver → WebSocket/HTTP → Dashboard
         └─ GPS /dev/ttyS2 ──────────┘
```

**Advantages:**
- Higher data rate (up to 50Hz vs 10Hz API limit)
- Lower latency
- AHRS filtering for accurate orientation
- No dependency on frodobot.bin

**Requirements:**
- frodobot.bin must be stopped: `adb shell "killall frodobot.sh frodobot.bin"`

### API Mode
```
frodobot.bin API → Go Webserver → WebSocket/HTTP → Dashboard
```

**Use when:**
- Need frodobot.bin services running
- Lower update rate is acceptable

## Quick Start

### 1. Build
```bash
make
```

### 2. Deploy
```bash
adb push webserver-arm /data/apps/webserver-arm
adb shell "chmod +x /data/apps/webserver-arm"
```

### 3. Run

**Direct Mode (recommended):**
```bash
# Stop frodobot to free up serial port
adb shell "killall frodobot.sh frodobot.bin"

# Run webserver
adb shell "cd /data/apps && ./webserver-arm --direct"
```

**Direct Mode with Debug Output:**
```bash
adb shell "cd /data/apps && ./webserver-arm --direct --debug"
```

**API Mode:**
```bash
adb shell "cd /data/apps && ./webserver-arm"
```

## API Endpoints

### HTTP Endpoints

#### `GET /data`
Returns current sensor data in JSON format (SDK-compatible).

**Response:**
```json
{
  "battery": 21,
  "signal_level": 0,
  "orientation": 45,
  "roll": 1.2,
  "pitch": 3.4,
  "yaw": 45.6,
  "lamp": 0,
  "speed": 0.0,
  "gps_signal": 0.0,
  "latitude": 0.0,
  "longitude": 0.0,
  "vibration": 0.0,
  "timestamp": 1728123456.789,
  "accels": [[0.01, 0.03, 1.04, 1728123456]],
  "gyros": [[0.0, 0.0, 0.2, 1728123456]],
  "mags": [[-2156, -47, 321, 1728123456]],
  "rpms": [[0, 0, 0, 0, 1728123456]]
}
```

#### `GET /api/status`
Server health check.

**Response:**
```json
{
  "status": "ok",
  "mode": "direct",
  "time": "2025-10-11T05:18:31Z"
}
```

#### `GET /api/stats`
Performance statistics (direct mode only).

**Response:**
```json
{
  "packets_last_10s": 250,
  "errors_last_10s": 0,
  "data_rate_hz": 25.0,
  "uptime_seconds": 120.5
}
```

#### `GET /dashboard`
Serves the web dashboard UI.

### WebSocket Endpoint

#### `WS /ws?hz=10`
Real-time sensor data streaming.

**Parameters:**
- `hz` (optional): Update rate (0.1-100 Hz, default: 10)

**Example:**
```javascript
const ws = new WebSocket('ws://192.168.4.1:3000/ws?hz=25');

ws.onmessage = (event) => {
  const data = JSON.parse(event.data);
  console.log('Orientation:', data.roll, data.pitch, data.yaw);
};
```

## UCP Protocol Details

The STM32 communicates via UART Control Protocol (UCP) on `/dev/ttyS0` at 115200 baud.

### Packet Format
```
<0xFD 0xFF> <Header> <Payload> <CRC16>
     |         |         |         |
   Sync     4 bytes   N bytes   2 bytes
```

### Header Structure
```c
typedef struct {
    uint16_t len;    // Total packet size (header + payload)
    uint8_t  id;     // Message ID (0x05 for telemetry)
    uint8_t  index;  // Sequence number
} ucp_hd_t;
```

### Telemetry Packet (ID: 0x05)
```c
typedef struct {
    ucp_hd_t hd;             // 4 bytes
    uint16_t voltage;        // 2 bytes - Battery voltage
    int16_t  rpm[4];         // 8 bytes - Motor RPMs
    int16_t  acc[3];         // 6 bytes - Accelerometer (x,y,z)
    int16_t  gyros[3];       // 6 bytes - Gyroscope (x,y,z)
    int16_t  mag[3];         // 6 bytes - Magnetometer (x,y,z)
    int16_t  heading;        // 2 bytes - Compass heading
    uint8_t  stop_switch;    // 1 byte  - Emergency stop status
    uint8_t  error_code;     // 1 byte  - System error code
    uint16_t reserve;        // 2 bytes - Reserved
    uint16_t version;        // 2 bytes - Protocol version
} ucp_rep_t;  // Total: 40 bytes
```

**Design Rate:** 50Hz (20ms per packet)

### Sensor Scaling

**Accelerometer (±2g range):**
```
value_g = raw_value / 16384.0
```

**Gyroscope (±250°/s range):**
```
value_dps = raw_value / 131.0
```

**Magnetometer:**
```
value_uT = raw_value * 0.15
```

**Battery Voltage:**
```
voltage_V = raw_value * 0.3
```

## ADB Commands Reference

### Deployment
```bash
# Build and deploy
make && adb push webserver-arm /data/apps/webserver-arm

# Make executable
adb shell "chmod +x /data/apps/webserver-arm"
```

### Process Management
```bash
# Stop frodobot (for direct mode)
adb shell "killall frodobot.sh frodobot.bin"

# Check running processes
adb shell "ps | grep -E 'frodobot|webserver'"

# Kill webserver
adb shell "killall webserver-arm"
```

### Serial Port Debugging
```bash
# Monitor raw serial data
adb shell "hexdump -C /dev/ttyS0 | head -50"

# Check serial port availability
adb shell "ls -l /dev/ttyS*"
```

### Log Viewing
```bash
# Run with output
adb shell "cd /data/apps && ./webserver-arm --direct --debug"

# Run in background and view logs
adb shell "cd /data/apps && ./webserver-arm --direct > /tmp/webserver.log 2>&1 &"
adb shell "tail -f /tmp/webserver.log"
```

### Network
```bash
# Check server is listening
adb shell "netstat -tuln | grep 3000"

# Test from device
adb shell "curl http://localhost:3000/api/status"

# Port forwarding (access from host)
adb forward tcp:3000 tcp:3000
# Then open: http://localhost:3000/dashboard
```

## Troubleshooting

### Data Stops When Rover Moves
**Cause:** frodobot.bin is running and competing for /dev/ttyS0

**Solution:**
```bash
adb shell "killall frodobot.sh frodobot.bin"
```

### CRC Errors
**Cause:** Incorrect packet parsing or corrupted data

**Check:**
- Verify struct alignment matches C definition exactly
- Ensure `header.len` interpretation (includes 4-byte header)
- Check CRC16 calculation matches Modbus standard

### No Data in Direct Mode
**Causes:**
1. frodobot.bin still running
2. Serial port permissions
3. Hardware not sending data

**Debug:**
```bash
# Check raw serial data
adb shell "hexdump -C /dev/ttyS0 | head -20"

# Should see: fd ff 28 00 05 ... (sync bytes: fd ff)
```

### Low Hz Rate (< 50Hz)
**Expected:** 50Hz design rate, typically achieve 20-30Hz

**Factors:**
- CPU load
- USB/ADB overhead
- Network latency

**Check current rate:**
```bash
# View stats endpoint
curl http://192.168.4.1:3000/api/stats
```

### frodobot.bin Keeps Restarting
**Cause:** /etc/init.d/S95frodobots restarts frodobot.sh which has a `while true` loop

**Solution:** Kill the parent process
```bash
adb shell "killall frodobot.sh frodobot.bin"
```

## Development

### Project Structure
```
frodo/
├── webserver.go      # Main server, HTTP/WebSocket handlers
├── ucp.go           # UCP protocol implementation
├── ahrs.go          # Madgwick AHRS filter
├── gps.go           # GPS reader for /dev/ttyS2
├── dashboard.html   # Web dashboard UI
├── Makefile         # Build configuration
└── README.md        # This file
```

### Build Configuration
The `Makefile` cross-compiles for ARM v7:
```makefile
GOOS=linux GOARCH=arm GOARM=7 go build -o webserver-arm
```

### Adding New Features

**1. Add new UCP command:**
```go
const UCP_NEW_COMMAND = 0xB

func WriteNewCommand(port io.Writer, data []byte) error {
    // Implement command packet
}
```

**2. Add new HTTP endpoint:**
```go
http.HandleFunc("/api/new", func(w http.ResponseWriter, r *http.Request) {
    // Handler implementation
})
```

**3. Modify sensor scaling:**
Update conversion functions in `ucp.go`:
```go
func (t *UCPTelemetry) GetAccelG() (x, y, z float64) {
    scale := 1.0 / 16384.0  // Adjust for different range
    // ...
}
```

### Debug Mode
Enable detailed logging with `--debug` flag:
- Prints sensor values every packet
- Shows UCP protocol errors
- Logs packet parsing details
- Reports loop iterations

## References

- **UCP Protocol Spec:** `earth-rover-mini/wiki/docs/zh/05-STM32-Control.md`
- **C Implementation:** `earth-rover-mini/Software/STM32/applications/ucp.h`
- **Linux Examples:** `earth-rover-mini/Software/Linux/src/Examples/move.cpp`
- **Madgwick Filter:** https://x-io.co.uk/open-source-imu-and-ahrs-algorithms/

## License

Part of the Earth Rover Mini project by Frodobots.ai

## Support

For issues or questions:
1. Check this README troubleshooting section
2. Enable debug mode: `./webserver-arm --direct --debug`
3. Monitor raw serial: `adb shell "hexdump -C /dev/ttyS0"`
4. Check stats: `curl http://192.168.4.1:3000/api/stats`
