# Frodobot Web Server Startup Configuration

This directory contains the startup scripts and configuration files that control how the Frodobot web server starts on boot.

## Startup Sequence

The web server starts automatically on boot through the following chain:

```
Boot → /etc/init.d/S99_auto_reboot
         ↓
       sources /data/cfg/rockchip_test/power_lost_test.sh
         ↓
       reads /data/config/server-mode.conf
         ↓
       executes /data/apps/webserver-ctl.sh start --monitor
         ↓
       Web server running on port 3000
       Camera daemon running on port 554
       go2rtc running on port 1984
       Monitor watching for crashes (auto-restart)
```

### 1. System Init Scripts (`/etc/init.d/`)

Init scripts run in numerical order at boot:

- **S48quectel** - Starts LTE modem manager (quectel-CM)
- **S82hostapd** - Starts WiFi Access Point on p2p0 (192.168.11.1)
- **S85wpa** - Starts WiFi client on wlan0
- **S88udhcpc** - Starts DHCP client for wlan0
- **S95frodobots** - Starts original frodobot services (disabled when in direct mode)
- **S96NetManeger** - Network priority manager (disabled by webserver-ctl.sh)
- **S99_auto_reboot** - Runs custom startup scripts (power_lost_test.sh)

### 2. Custom Startup Script

**Location**: `/data/cfg/rockchip_test/power_lost_test.sh`

This script is sourced by `/etc/init.d/S99_auto_reboot` at the end of the boot sequence. It checks the server mode configuration and starts the appropriate service.

**What it does**:
- Loads mode configuration from `/data/config/server-mode.conf`
- If `MODE=direct`: Calls `/data/apps/webserver-ctl.sh start --monitor` (starts webserver, camera daemon, go2rtc, and monitoring)
- If `MODE=frodobot`: Leaves original frodobot services running

### 3. Server Mode Configuration

**Location**: `/data/config/server-mode.conf`

```bash
# Server Mode Configuration
# Options: frodobot, direct
# - frodobot: Use original frodobot.bin services (port 80)
# - direct: Use Go server with direct hardware access (port 3000)
MODE=direct
```

**Modes**:
- **`direct`**: Runs the Go web server with direct hardware access on port 3000
  - Stops frodobot services to free `/dev/ttyS0`
  - Disables network manager to keep all interfaces up
  - Full network management (WiFi, AP, LTE)
  - Real-time telemetry and logging

- **`frodobot`**: Runs original frodobot.bin services
  - Uses frodobot.bin/frodobot-uart for hardware access
  - Serves on port 80
  - Original behavior (legacy mode)

### 4. Web Server Control Script

**Location**: `/data/apps/webserver-ctl.sh`

This is the main control script that manages the web server lifecycle.

**Commands**:
```bash
/data/apps/webserver-ctl.sh start           # Start web server, camera daemon, and go2rtc
/data/apps/webserver-ctl.sh start --monitor # Start services with automatic crash recovery
/data/apps/webserver-ctl.sh stop            # Stop all services
/data/apps/webserver-ctl.sh restart         # Restart all services
/data/apps/webserver-ctl.sh status          # Check status of all services
/data/apps/webserver-ctl.sh logs            # Follow web server log file
/data/apps/webserver-ctl.sh debug           # Start in debug mode
/data/apps/webserver-ctl.sh monitor         # Monitor running services and auto-restart on crash
```

**What it does on startup**:
1. Stops conflicting frodobot services (frodobot.bin, frodobot-uart)
2. **Disables network manager** (`/etc/init.d/S96NetManeger stop`)
   - Prevents automatic disabling of wlan0 when LTE connects
   - Ensures all interfaces (wlan0, p2p0, wwan0) remain up
3. Rotates log file if > 10MB
4. Starts `/data/apps/webserver` in background
5. Creates PID file at `/data/apps/webserver.pid`
6. Logs to `/data/webserver.log`
7. Starts camera daemon via `/data/apps/camera-daemon-ctl.sh start`
   - RTSP streams available on port 554
   - Logs to `/data/camera-daemon.log`
8. Starts go2rtc via `/data/apps/go2rtc-ctl.sh start`
   - WebRTC streaming available on port 1984
   - Logs to `/data/go2rtc.log`
9. **When started with `--monitor`**: Monitors all services and automatically restarts them on crash
   - Checks every 10 seconds for crashed processes
   - Logs crashes and restarts to `/data/webserver-monitor.log`
   - Prevents restart loops (max 5 consecutive failures per service)

## Network Interface Management

### Problem Solved

The system includes a network manager script (`/usr/bin/net_manager.sh`) that automatically disables `wlan0` when LTE (`wwan0`) gets an IP address. This would make the rover unreachable remotely.

**Original behavior**:
```bash
if wwan0 has IP:
    ifconfig wlan0 down  # Disconnects WiFi client!
```

**Our solution**: `webserver-ctl.sh` stops the network manager on startup, ensuring all interfaces stay up:

```bash
✓ p2p0 (Access Point):  192.168.11.1     Always accessible
✓ wlan0 (WiFi Client):  10.227.1.117     Stays up with LTE
✓ wwan0 (LTE):          (cellular IP)    Can coexist
```

The Linux routing table automatically handles priority, so you have redundant access paths.

## File Locations

### Read-Only Filesystem (`/etc/`)
- `/etc/init.d/S99_auto_reboot` - Calls our startup script
- `/etc/init.d/S96NetManeger` - Network manager (we disable this)
- Cannot be modified without remounting filesystem

### Writable Filesystem (`/data/` = `/userdata/`)
- `/data/cfg/rockchip_test/power_lost_test.sh` - Custom startup script
- `/data/config/server-mode.conf` - Mode configuration
- `/data/apps/webserver` - Web server binary
- `/data/apps/webserver-ctl.sh` - Control script
- `/data/apps/webserver.pid` - Process ID file
- `/data/webserver.log` - Server logs
- `/data/webserver-monitor.log` - Service monitor logs (crash detection and restarts)
- `/data/camera-daemon.log` - Camera daemon logs
- `/data/go2rtc.log` - go2rtc streaming logs

**Note**: `/data` is a symlink to `/userdata` - they are the same location.

## Changing Server Mode

### Switch to Direct Mode (Go Web Server)

```bash
adb shell "echo 'MODE=direct' > /data/config/server-mode.conf"
adb shell "reboot"
```

The web server will start on boot at `http://<rover-ip>:3000`

### Switch to Frodobot Mode (Original)

```bash
adb shell "echo 'MODE=frodobot' > /data/config/server-mode.conf"
adb shell "reboot"
```

Original frodobot services will run on port 80.

## Manual Control

### Start Both Services Manually

```bash
adb shell "/data/apps/webserver-ctl.sh start"
# Starts web server and camera daemon
```

### Stop Both Services

```bash
adb shell "/data/apps/webserver-ctl.sh stop"
# Stops camera daemon and web server
```

### Restart Both Services

```bash
adb shell "/data/apps/webserver-ctl.sh restart"
# Restarts both services
```

### Check Status

```bash
adb shell "/data/apps/webserver-ctl.sh status"
# Shows status of web server and camera daemon
```

### View Logs

```bash
# Web server logs
adb shell "/data/apps/webserver-ctl.sh logs"
# Press Ctrl+C to exit

# Camera daemon logs
adb shell "/data/apps/camera-daemon-ctl.sh logs"
# Press Ctrl+C to exit
```

### View Recent Logs

```bash
# Web server
adb shell "tail -50 /data/webserver.log"

# Camera daemon
adb shell "tail -50 /data/camera-daemon.log"

# go2rtc
adb shell "tail -50 /data/go2rtc.log"

# Monitor (crash detection and auto-restart)
adb shell "tail -50 /data/webserver-monitor.log"
```

## Service Monitoring

The webserver-ctl.sh script includes automatic crash recovery when started with the `--monitor` flag. This is enabled by default on boot.

### How It Works

The monitor:
- Checks all services (webserver, camera daemon, go2rtc) every 10 seconds
- Automatically restarts any crashed service
- Logs all crashes and restarts with timestamps
- Prevents infinite restart loops (max 5 consecutive failures per service)
- Exits if a service fails 5 times in a row (requires manual intervention)

### Monitor Commands

```bash
# Start services with monitoring (default on boot)
adb shell "/data/apps/webserver-ctl.sh start --monitor"

# Monitor already-running services
adb shell "/data/apps/webserver-ctl.sh monitor"

# View monitor logs
adb shell "tail -f /data/webserver-monitor.log"

# Stop monitoring (stop the services)
adb shell "/data/apps/webserver-ctl.sh stop"
```

### Monitor Log Format

```
2025-10-15 03:15:42 - Service monitor started
2025-10-15 03:28:15 - CRASH DETECTED: Web server not running (failure 1/5)
2025-10-15 03:28:15 - Restarting web server...
2025-10-15 03:28:18 - Web server restarted successfully
2025-10-15 04:12:33 - Monitor stopped by user
```

## Troubleshooting

### Web Server Not Starting on Boot

1. Check server mode configuration:
```bash
adb shell "cat /data/config/server-mode.conf"
```

2. Check if startup script exists:
```bash
adb shell "ls -la /data/cfg/rockchip_test/power_lost_test.sh"
```

3. Check boot logs for errors:
```bash
adb shell "dmesg | tail -50"
```

4. Try starting manually:
```bash
adb shell "/data/apps/webserver-ctl.sh start"
```

5. Check server logs:
```bash
adb shell "tail -100 /data/webserver.log"
```

### Network Manager Re-enabling

If the network manager gets re-enabled (shouldn't happen, but if it does):

```bash
# Manually disable it
adb shell "/etc/init.d/S96NetManeger stop"
adb shell "killall net_manager.sh"

# Restart web server (which disables it on start)
adb shell "/data/apps/webserver-ctl.sh restart"
```

### Web Server Already Running

If you see "Web server is already running" but it's not responding:

```bash
# Check if process is actually running
adb shell "ps | grep webserver"

# Stop it
adb shell "/data/apps/webserver-ctl.sh stop"

# Start it again
adb shell "/data/apps/webserver-ctl.sh start"
```

### Port 3000 Already in Use

```bash
# Check what's using port 3000
adb shell "netstat -tlnp | grep :3000"

# Kill the process
adb shell "killall <process-name>"

# Start web server
adb shell "/data/apps/webserver-ctl.sh start"
```

### Serial Port Access Issues

The web server needs exclusive access to `/dev/ttyS0`. If you see "device or resource busy":

```bash
# Check what's using the serial port
adb shell "lsof | grep ttyS0"

# Stop conflicting services
adb shell "killall frodobot.bin frodobot-uart frodobot.sh"

# Restart web server
adb shell "/data/apps/webserver-ctl.sh restart"
```

## Updating Startup Scripts

After modifying startup scripts, deploy them to the device:

```bash
# Update startup script
adb push power_lost_test.sh /data/cfg/rockchip_test/power_lost_test.sh
adb shell "chmod +x /data/cfg/rockchip_test/power_lost_test.sh"

# Update control script
adb push webserver-ctl.sh /data/apps/webserver-ctl.sh
adb shell "chmod +x /data/apps/webserver-ctl.sh"

# Update server mode (if needed)
adb push server-mode.conf /data/config/server-mode.conf

# Restart to test
adb shell "reboot"
```

## Architecture Notes

### Why This Design?

1. **Read-Only Root Filesystem**: System files in `/etc/` cannot be modified easily. Using `/data/cfg/rockchip_test/power_lost_test.sh` allows us to customize startup without modifying the read-only filesystem.

2. **Control Script Pattern**: Using `webserver-ctl.sh` provides:
   - Consistent startup behavior (manual or automatic)
   - Proper cleanup and initialization
   - Log rotation
   - PID file management
   - Network manager disabling

3. **Mode Configuration**: Separating mode into a config file allows easy switching between original and direct modes without modifying code.

4. **Network Manager Disable**: Required to keep all network interfaces up when LTE connects. Without this, WiFi client would be disabled automatically.

### Startup Time

Typical boot sequence timing:
- **0-10s**: Kernel boot, basic init
- **10-20s**: Init scripts (S48-S95)
- **20-25s**: S99_auto_reboot runs power_lost_test.sh
- **25-30s**: Web server starts, initializes hardware
- **30-35s**: Camera daemon starts, initializes RTSP streams
- **35s+**: Both services ready
  - Web server: http://<ip>:3000
  - RTSP streams: rtsp://<ip>:554/live/[0-3]

## Related Documentation

- [docs/comms.md](../docs/comms.md) - Network configuration details
- [README.md](../README.md) - Main project documentation
- [webserver-ctl.sh](../webserver-ctl.sh) - Control script source

## Version History

- **2025-10-15**:
  - Added automatic service monitoring and crash recovery
  - Updated startup script to use `--monitor` flag by default
  - Services now auto-restart on crash (webserver, camera daemon, go2rtc)
  - Added monitor logging to `/data/webserver-monitor.log`
  - Updated webserver-ctl.sh to also manage camera daemon and go2rtc
- **2025-10-13**: Updated to use webserver-ctl.sh for proper network manager disabling
- **2025-06**: Initial custom startup implementation
