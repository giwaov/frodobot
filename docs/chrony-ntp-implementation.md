# Chrony NTP Server Implementation Plan

## Overview

This document outlines the implementation plan for integrating Chrony NTP server on the Frodobot rover, enabling it to serve GPS-synchronized time to clients on the network.

## Architecture

```
GPS (NMEA RMC) → gps.go → Shared Memory (SHM) → Chrony Daemon
                                                      ↓
                                                  NTP Server
                                                  (UDP :123)
                                                      ↓
                                    Clients (laptops, rovers, IoT devices)
```

### Components

1. **GPS Time Source**: GPS receiver on `/dev/ttyS2` providing UTC time via NMEA RMC sentences
2. **Shared Memory Interface**: Go code writes GPS time to shared memory segment
3. **Chrony Daemon**: NTP server daemon using GPS as reference clock (Stratum 1)
4. **NTP Clients**: Any device on the network can sync time via standard NTP protocol

### Time Accuracy

- **Rover internal**: ±50-200ns from GPS
- **Clients over WiFi**: ±1-10ms (excellent for robotics)
- **Clients over LTE**: ±10-50ms (good for most applications)

## Implementation Phases

### Phase 1: Cross-Compile Chrony for ARM
**Status**: Pending
**Estimated Time**: 2-3 hours

#### Tasks

1. **Download Chrony Source**
   - Version: 4.5 or latest stable
   - Source: https://chrony-project.org/download.html
   - File: `chrony-4.5.tar.gz`

2. **Create Cross-Compilation Script**
   - File: `build-chrony.sh`
   - Location: Project root
   - Method: Static compilation for ARM v7
   - Toolchain: Use existing Go ARM toolchain or install arm-linux-gnueabihf-gcc

3. **Build Configuration**
   ```bash
   ./configure \
     --host=arm-linux-gnueabihf \
     --prefix=/usr/local \
     --disable-readline \
     --without-nss \
     --without-tomcrypt \
     --disable-sechash \
     --enable-static
   ```

4. **Output Binaries**
   - `chronyd` - NTP daemon (Stratum 1 server)
   - `chronyc` - CLI control tool
   - Size: ~500KB each (static build)

#### Alternative: Pre-built Binary

If cross-compilation is difficult:
- Download pre-built ARM binaries from Alpine Linux packages
- Extract from Alpine ARM rootfs
- Verify compatibility with uClibc/musl on device

### Phase 2: Modify GPS Code for Shared Memory
**Status**: Pending
**Estimated Time**: 2-3 hours

#### Changes to `gps.go`

1. **Add Shared Memory Package**
   ```go
   import (
       "syscall"
       "unsafe"
   )
   ```

2. **Define Chrony SHM Structure**
   ```go
   // Chrony shared memory structure (28 bytes)
   type chronySHM struct {
       mode           int32    // 0 = invalid, 1 = valid
       count          int32    // incremented on each update
       clockTimeStamp int64    // GPS time seconds since epoch
       receiveTimeStamp int64  // System time when GPS time received
       precision      int32    // time precision in nanoseconds
       leap           int32    // leap second indicator
   }
   ```

3. **Initialize Shared Memory**
   ```go
   var chronySHM *chronySHM
   var chronySHMFile *os.File

   func initChronySHM() error {
       // Create/open shared memory segment
       key := 0x4e545030 // NTP0
       shmid, _, err := syscall.Syscall(syscall.SYS_SHMGET,
           uintptr(key),
           unsafe.Sizeof(chronySHM{}),
           0666|syscall.IPC_CREAT)

       if int(shmid) == -1 {
           return fmt.Errorf("shmget failed: %v", err)
       }

       // Attach to shared memory
       addr, _, err := syscall.Syscall(syscall.SYS_SHMAT,
           shmid, 0, 0)

       if int(addr) == -1 {
           return fmt.Errorf("shmat failed: %v", err)
       }

       chronySHM = (*chronySHM)(unsafe.Pointer(addr))
       log.Println("Chrony shared memory initialized (SHM segment 0)")
       return nil
   }
   ```

4. **Update Shared Memory with GPS Time**
   ```go
   func updateChronySHM(gpsTime time.Time, fixQuality int) {
       if chronySHM == nil {
           return
       }

       // Only update if GPS has valid fix
       if fixQuality == 0 {
           chronySHM.mode = 0 // Invalid
           return
       }

       systemTime := time.Now()

       // Atomic update
       chronySHM.count++
       chronySHM.mode = 0 // Mark invalid during update

       chronySHM.clockTimeStamp = gpsTime.Unix()
       chronySHM.receiveTimeStamp = systemTime.Unix()
       chronySHM.precision = 1000000 // 1ms precision (nanoseconds)
       chronySHM.leap = 0 // No leap second

       chronySHM.mode = 1 // Mark valid
   }
   ```

5. **Integration in gpsReaderLoop**
   ```go
   // In gpsReaderLoop after RMC parsing (gps.go:~350)
   if strings.Contains(line, "RMC") {
       parseRMC(line, &tempGPS)

       // Update Chrony shared memory with GPS time
       if tempGPS.TimeValid && gps.FixQuality > 0 {
           updateChronySHM(tempGPS.GPSTime, gps.FixQuality)
       }
   }
   ```

6. **Initialization in main()**
   ```go
   // In webserver.go main() after GPS reader starts
   if err := initChronySHM(); err != nil {
       log.Printf("Warning: Failed to initialize Chrony SHM: %v", err)
       log.Printf("NTP server functionality will not be available")
   }
   ```

### Phase 3: Create Chrony Configuration
**Status**: Pending
**Estimated Time**: 1 hour

#### Configuration File

**File**: `chrony.conf`
**Deployment Path**: `/data/config/chrony.conf`

```conf
# Chrony NTP Server Configuration
# GPS-synchronized Stratum 1 time server

# GPS reference clock via shared memory
# refid: GPS identifier
# precision: 1ms (1e-3 seconds)
# offset: Time offset adjustment (0.0 = none)
# delay: Network delay (0.0 for local GPS)
refclock SHM 0 refid GPS precision 1e-3 offset 0.0 delay 0.0

# Allow NTP clients on local networks
allow 192.168.11.0/24   # WiFi AP clients (p2p0)
allow 10.0.0.0/8        # WiFi client networks (wlan0)
allow 192.168.0.0/16    # Common private networks
allow 172.16.0.0/12     # Docker networks

# Serve time even if not synced to upstream (we are the source)
local stratum 1

# Minimum number of samples required
minsources 1

# Drift file for clock accuracy
driftfile /data/chrony/chrony.drift

# Log directory
logdir /data/chrony
log measurements statistics tracking refclocks

# Maximum clock error before panic (1 second)
maxclockerror 1.0

# Smooth time changes
smoothtime 400 0.01

# PID file
pidfile /data/chrony/chronyd.pid

# Bind to all interfaces
bindaddress 0.0.0.0
bindaddress ::

# Command port (chronyc access)
cmdport 323
bindcmdaddress 127.0.0.1
```

#### Alternative: Minimal Configuration

For simpler deployment without logs:

```conf
refclock SHM 0 refid GPS precision 1e-3
allow 192.168.11.0/24
allow 10.0.0.0/8
local stratum 1
driftfile /data/chrony/chrony.drift
pidfile /data/chrony/chronyd.pid
```

### Phase 4: Create Chrony Control Script
**Status**: Pending
**Estimated Time**: 2 hours

#### Script File

**File**: `chrony-ctl.sh`
**Deployment Path**: `/data/apps/chrony-ctl.sh`
**Pattern**: Follow `tailscale-ctl.sh` structure

```bash
#!/bin/sh
#
# Chrony NTP server control script
# Provides GPS-synchronized time server for network clients
#

CHRONYD_BIN="/data/apps/chronyd"
CHRONYC_BIN="/data/apps/chronyc"
CONFIG_FILE="/data/config/chrony.conf"
PID_FILE="/data/chrony/chronyd.pid"
STATE_DIR="/data/chrony"
LOG_FILE="/data/chrony.log"

# Ensure state directory exists
mkdir -p "$STATE_DIR"

start_chronyd() {
    # Check if already running
    EXISTING_PID=$(ps | grep '/data/apps/chronyd' | grep -v grep | awk '{print $1}' | head -1)

    if [ -n "$EXISTING_PID" ]; then
        echo "chronyd is already running (PID: $EXISTING_PID)"
        echo $EXISTING_PID > "$PID_FILE"
        return 0
    fi

    # Clean up stale PID file
    if [ -f "$PID_FILE" ]; then
        OLD_PID=$(cat "$PID_FILE")
        if ! kill -0 $OLD_PID 2>/dev/null; then
            echo "Removing stale PID file (PID $OLD_PID no longer exists)"
            rm -f "$PID_FILE"
        fi
    fi

    # Check if config exists
    if [ ! -f "$CONFIG_FILE" ]; then
        echo "ERROR: Config file not found at $CONFIG_FILE"
        return 1
    fi

    echo "Starting chronyd..."

    # Start chronyd daemon
    # -d: don't detach (we'll background it ourselves)
    # -f: config file
    "$CHRONYD_BIN" -f "$CONFIG_FILE" >> "$LOG_FILE" 2>&1 &

    DAEMON_PID=$!
    echo $DAEMON_PID > "$PID_FILE"

    # Wait for daemon to initialize
    sleep 2

    if kill -0 $DAEMON_PID 2>/dev/null; then
        echo "chronyd started successfully (PID: $DAEMON_PID)"
        echo "NTP server listening on UDP :123"
        return 0
    else
        echo "ERROR: chronyd failed to start"
        cat "$LOG_FILE" | tail -20
        return 1
    fi
}

stop_chronyd() {
    if [ ! -f "$PID_FILE" ]; then
        echo "chronyd is not running"
        return 0
    fi

    PID=$(cat "$PID_FILE")
    echo "Stopping chronyd (PID: $PID)..."

    kill $PID 2>/dev/null

    # Wait for process to die
    for i in 1 2 3 4 5; do
        if ! kill -0 $PID 2>/dev/null; then
            rm -f "$PID_FILE"
            echo "chronyd stopped"
            return 0
        fi
        sleep 1
    done

    # Force kill if still running
    kill -9 $PID 2>/dev/null
    rm -f "$PID_FILE"
    echo "chronyd force stopped"
}

status_chronyd() {
    # Check if running
    RUNNING_PID=$(ps | grep '/data/apps/chronyd' | grep -v grep | awk '{print $1}' | head -1)

    if [ -n "$RUNNING_PID" ]; then
        echo "chronyd is running (PID: $RUNNING_PID)"

        # Update PID file if wrong
        if [ ! -f "$PID_FILE" ] || [ "$(cat "$PID_FILE")" != "$RUNNING_PID" ]; then
            echo $RUNNING_PID > "$PID_FILE"
        fi

        # Show status via chronyc
        if [ -x "$CHRONYC_BIN" ]; then
            echo ""
            echo "=== NTP Server Status ==="
            "$CHRONYC_BIN" tracking 2>/dev/null || echo "Status unavailable"
            echo ""
            echo "=== Reference Clocks ==="
            "$CHRONYC_BIN" sources 2>/dev/null || echo "Sources unavailable"
            echo ""
            echo "=== NTP Clients ==="
            "$CHRONYC_BIN" clients 2>/dev/null || echo "No clients connected"
        fi
        return 0
    else
        echo "chronyd is not running"
        rm -f "$PID_FILE"
        return 1
    fi
}

sources_chronyd() {
    if [ ! -x "$CHRONYC_BIN" ]; then
        echo "ERROR: chronyc not found"
        return 1
    fi

    echo "=== Time Sources ==="
    "$CHRONYC_BIN" sources -v
}

clients_chronyd() {
    if [ ! -x "$CHRONYC_BIN" ]; then
        echo "ERROR: chronyc not found"
        return 1
    fi

    echo "=== Connected NTP Clients ==="
    "$CHRONYC_BIN" clients
}

logs_chronyd() {
    if [ -f "$LOG_FILE" ]; then
        tail -f "$LOG_FILE"
    else
        echo "No log file found at $LOG_FILE"
    fi
}

case "$1" in
    start)
        start_chronyd
        ;;
    stop)
        stop_chronyd
        ;;
    restart)
        stop_chronyd
        sleep 2
        start_chronyd
        ;;
    status)
        status_chronyd
        ;;
    sources)
        sources_chronyd
        ;;
    clients)
        clients_chronyd
        ;;
    logs)
        logs_chronyd
        ;;
    *)
        echo "Usage: $0 {start|stop|restart|status|sources|clients|logs}"
        echo ""
        echo "Commands:"
        echo "  start    - Start chronyd NTP server"
        echo "  stop     - Stop chronyd NTP server"
        echo "  restart  - Restart chronyd NTP server"
        echo "  status   - Show NTP server status and GPS sync"
        echo "  sources  - Show time sources (GPS reference clock)"
        echo "  clients  - Show connected NTP clients"
        echo "  logs     - Follow chronyd logs"
        echo ""
        echo "Example:"
        echo "  $0 start      # Start NTP server"
        echo "  $0 status     # Check GPS sync status"
        echo "  $0 clients    # See which devices are syncing"
        exit 1
        ;;
esac

exit $?
```

### Phase 5: Update Webserver Control Script
**Status**: Pending
**Estimated Time**: 1 hour

#### Changes to `webserver-ctl.sh`

Add Chrony management alongside Camera Daemon, go2rtc, and Tailscale.

**1. Add Chrony variables at top:**
```bash
CHRONY_CTL="/data/apps/chrony-ctl.sh"
```

**2. Start Chrony in `start_webserver()`:**
```bash
# After go2rtc starts (around line 113)

# Start Chrony NTP server if control script exists
if [ -x "$CHRONY_CTL" ]; then
    echo ""
    "$CHRONY_CTL" start
fi
```

**3. Stop Chrony in `stop_webserver()`:**
```bash
# Before camera daemon stops (around line 160)

# Stop Chrony NTP server if control script exists
if [ -x "$CHRONY_CTL" ]; then
    "$CHRONY_CTL" stop
    echo ""
fi
```

**4. Add Chrony status in `status_webserver()`:**
```bash
# After Tailscale status (around line 236)

# Show Chrony status if control script exists
if [ -x "$CHRONY_CTL" ]; then
    echo ""
    echo "=== Chrony NTP Server ==="
    "$CHRONY_CTL" status
fi
```

**5. Add Chrony monitoring in `monitor_services()`:**
```bash
# Add failure counter at top (around line 276)
CHRONY_FAILURES=0

# Add monitoring check in while loop (around line 412)

# Check Chrony NTP server if control script exists
if [ -x "$CHRONY_CTL" ]; then
    if ! "$CHRONY_CTL" status > /dev/null 2>&1; then
        CHRONY_FAILURES=$((CHRONY_FAILURES + 1))

        if [ "$CHRONY_FAILURES" -le "$MAX_FAILURES" ]; then
            log_monitor "CRASH DETECTED: Chrony not running (failure $CHRONY_FAILURES/$MAX_FAILURES)"
            log_monitor "Restarting Chrony..."

            "$CHRONY_CTL" start >> "$MONITOR_LOG" 2>&1

            if "$CHRONY_CTL" status > /dev/null 2>&1; then
                log_monitor "Chrony restarted successfully"
                CHRONY_FAILURES=0
            else
                log_monitor "ERROR: Failed to restart Chrony"
            fi
        else
            log_monitor "CRITICAL: Chrony failed $MAX_FAILURES times, continuing to monitor other services"
        fi
    else
        if [ "$CHRONY_FAILURES" -gt 0 ]; then
            log_monitor "Chrony recovered (was at $CHRONY_FAILURES failures)"
            CHRONY_FAILURES=0
        fi
    fi
fi
```

### Phase 6: Update Makefile
**Status**: Pending
**Estimated Time**: 1 hour

#### Add Chrony Targets to Makefile

**1. Add variables at top:**
```makefile
# Chrony NTP server settings
CHRONY_DIR = chrony-4.5-arm
CHRONYD_BINARY = $(CHRONY_DIR)/chronyd
CHRONYC_BINARY = $(CHRONY_DIR)/chronyc
CHRONYD_REMOTE_PATH = /data/apps/chronyd
CHRONYC_REMOTE_PATH = /data/apps/chronyc
CHRONY_CONFIG = chrony.conf
CHRONY_CONFIG_REMOTE = /data/config/chrony.conf
CHRONY_CTL_SCRIPT = chrony-ctl.sh
CHRONY_CTL_REMOTE = /data/apps/chrony-ctl.sh
```

**2. Update .PHONY targets:**
```makefile
.PHONY: ... deploy-chrony start-chrony stop-chrony status-chrony sources-chrony clients-chrony logs-chrony
```

**3. Add Chrony targets:**
```makefile
# Build Chrony for ARM
build-chrony:
	@echo "Building Chrony for ARM..."
	./build-chrony.sh
	@echo "✓ Chrony built: $(CHRONYD_BINARY), $(CHRONYC_BINARY)"

# Deploy Chrony to device
deploy-chrony: build-chrony
	@echo "Connecting to device at $(DEVICE_IP)..."
	adb connect $(DEVICE_IP)
	@echo "Pushing chronyd daemon to device..."
	adb push $(CHRONYD_BINARY) $(CHRONYD_REMOTE_PATH)
	adb shell "chmod +x $(CHRONYD_REMOTE_PATH)"
	@echo "Pushing chronyc CLI to device..."
	adb push $(CHRONYC_BINARY) $(CHRONYC_REMOTE_PATH)
	adb shell "chmod +x $(CHRONYC_REMOTE_PATH)"
	@echo "Pushing chrony configuration..."
	adb push $(CHRONY_CONFIG) $(CHRONY_CONFIG_REMOTE)
	@echo "Pushing chrony control script..."
	adb push $(CHRONY_CTL_SCRIPT) $(CHRONY_CTL_REMOTE)
	adb shell "chmod +x $(CHRONY_CTL_REMOTE)"
	@echo "Creating chrony state directory..."
	adb shell "mkdir -p /data/chrony"
	@echo "✓ Chrony deploy complete"
	@echo ""
	@echo "Next steps:"
	@echo "  1. Deploy webserver:     make deploy"
	@echo "  2. Start NTP server:     make start-chrony"
	@echo "  3. Check status:         make status-chrony"
	@echo "  4. View connected clients: make clients-chrony"

# Start Chrony NTP server
start-chrony:
	@echo "Starting Chrony NTP server on $(DEVICE_IP)..."
	adb connect $(DEVICE_IP)
	adb shell "$(CHRONY_CTL_REMOTE) start"

# Stop Chrony NTP server
stop-chrony:
	@echo "Stopping Chrony NTP server on $(DEVICE_IP)..."
	adb connect $(DEVICE_IP)
	adb shell "$(CHRONY_CTL_REMOTE) stop"

# Restart Chrony NTP server
restart-chrony:
	@echo "Restarting Chrony NTP server on $(DEVICE_IP)..."
	adb connect $(DEVICE_IP)
	adb shell "$(CHRONY_CTL_REMOTE) restart"

# Check Chrony status
status-chrony:
	@echo "Checking Chrony NTP server status on $(DEVICE_IP)..."
	adb connect $(DEVICE_IP)
	adb shell "$(CHRONY_CTL_REMOTE) status"

# Show time sources (GPS)
sources-chrony:
	@echo "Showing time sources on $(DEVICE_IP)..."
	adb connect $(DEVICE_IP)
	adb shell "$(CHRONY_CTL_REMOTE) sources"

# Show connected NTP clients
clients-chrony:
	@echo "Showing connected NTP clients on $(DEVICE_IP)..."
	adb connect $(DEVICE_IP)
	adb shell "$(CHRONY_CTL_REMOTE) clients"

# View Chrony logs
logs-chrony:
	@echo "Following Chrony logs from $(DEVICE_IP) (Ctrl+C to exit)..."
	adb connect $(DEVICE_IP)
	adb shell "$(CHRONY_CTL_REMOTE) logs"
```

### Phase 7: Create Build Script
**Status**: Pending
**Estimated Time**: 2-3 hours

#### Build Script

**File**: `build-chrony.sh`

```bash
#!/bin/bash
#
# Cross-compile Chrony for ARM v7
#

set -e

CHRONY_VERSION="4.5"
CHRONY_URL="https://chrony-project.org/releases/chrony-${CHRONY_VERSION}.tar.gz"
BUILD_DIR="chrony-${CHRONY_VERSION}-arm"
TOOLCHAIN="arm-linux-gnueabihf"

echo "Building Chrony ${CHRONY_VERSION} for ARM v7..."

# Check for ARM toolchain
if ! command -v ${TOOLCHAIN}-gcc &> /dev/null; then
    echo "ERROR: ARM toolchain not found"
    echo "Install with: sudo apt-get install gcc-arm-linux-gnueabihf"
    exit 1
fi

# Clean previous build
rm -rf chrony-${CHRONY_VERSION}
rm -rf ${BUILD_DIR}
mkdir -p ${BUILD_DIR}

# Download source if not present
if [ ! -f "chrony-${CHRONY_VERSION}.tar.gz" ]; then
    echo "Downloading Chrony ${CHRONY_VERSION}..."
    curl -L -o "chrony-${CHRONY_VERSION}.tar.gz" "${CHRONY_URL}"
fi

# Extract source
echo "Extracting source..."
tar xzf chrony-${CHRONY_VERSION}.tar.gz

# Build
cd chrony-${CHRONY_VERSION}

echo "Configuring for ARM..."
./configure \
    --host=${TOOLCHAIN} \
    --prefix=/usr/local \
    --disable-readline \
    --without-nss \
    --without-tomcrypt \
    --without-gnutls \
    --without-ntp-signd \
    --disable-sechash \
    --disable-cmdmon \
    CFLAGS="-static -Os" \
    LDFLAGS="-static"

echo "Building..."
make -j$(nproc)

echo "Copying binaries..."
cp chronyd ../${BUILD_DIR}/
cp chronyc ../${BUILD_DIR}/

cd ..

# Strip binaries
echo "Stripping binaries..."
${TOOLCHAIN}-strip ${BUILD_DIR}/chronyd
${TOOLCHAIN}-strip ${BUILD_DIR}/chronyc

# Check binary info
echo ""
echo "Build complete!"
echo "Output directory: ${BUILD_DIR}"
echo ""
file ${BUILD_DIR}/chronyd
file ${BUILD_DIR}/chronyc
echo ""
ls -lh ${BUILD_DIR}/

echo ""
echo "✓ Chrony built successfully"
```

Make executable:
```bash
chmod +x build-chrony.sh
```

### Phase 8: Testing & Validation
**Status**: Pending
**Estimated Time**: 2-3 hours

#### Test Plan

**1. GPS Time Sync Test**
```bash
# Deploy and start
make deploy
make deploy-chrony
make start-chrony

# Check GPS sync status
make status-chrony

# Expected output:
# Reference ID: GPS (GPS)
# Stratum: 1
# Root delay: 0.000000 seconds
```

**2. NTP Client Test (Linux/Mac)**
```bash
# Query rover time
ntpdate -q 192.168.11.1

# Expected output:
# server 192.168.11.1, stratum 1, offset 0.001234, delay 0.00890

# Configure persistent sync
sudo vi /etc/chrony/chrony.conf
# Add: server 192.168.11.1 iburst prefer

sudo systemctl restart chronyd
chronyc sources
```

**3. NTP Client Test (Windows)**
```powershell
# Configure rover as time source
w32tm /config /manualpeerlist:192.168.11.1 /syncfromflags:manual /update

# Force sync
w32tm /resync

# Check status
w32tm /query /status
w32tm /query /peers
```

**4. Multiple Clients Test**
```bash
# Connect 3+ devices to rover WiFi
# Run ntpdate on each:
ntpdate -q 192.168.11.1

# Check clients on rover:
make clients-chrony

# Expected: List of all client IPs
```

**5. GPS Loss Recovery Test**
```bash
# Block GPS signal (cover antenna)
# Wait 5 minutes
# Check chrony status:
make status-chrony

# Expected: Chrony continues serving (using drift file)

# Restore GPS signal
# Wait 5 minutes
# Check status again:
make status-chrony

# Expected: Re-synced to GPS
```

**6. Crash Recovery Test**
```bash
# Kill chronyd
adb shell "killall chronyd"

# Wait 10 seconds (monitoring interval)

# Check logs
adb shell "tail -20 /data/webserver-monitor.log"

# Expected: "CRASH DETECTED: Chrony not running"
# Expected: "Chrony restarted successfully"

# Verify running
make status-chrony
```

## File Structure

```
frodobot/
├── build-chrony.sh                          # Build script (new)
├── chrony.conf                              # Config file (new)
├── chrony-ctl.sh                            # Control script (new)
├── chrony-4.5-arm/                          # Build output (new)
│   ├── chronyd                              # NTP daemon
│   └── chronyc                              # CLI tool
├── gps.go                                   # Modified (SHM support)
├── webserver.go                             # Modified (init SHM)
├── webserver-ctl.sh                         # Modified (start/stop/monitor)
├── Makefile                                 # Modified (deploy targets)
├── startup-scripts/
│   └── power_lost_test.sh                   # No changes needed (automatic)
└── docs/
    └── chrony-ntp-implementation.md         # This document

# Deployed to device:
/data/apps/
├── chronyd                                  # NTP daemon binary
├── chronyc                                  # CLI tool binary
├── chrony-ctl.sh                            # Control script
├── webserver                                # Modified binary
└── webserver-ctl.sh                         # Modified script

/data/config/
└── chrony.conf                              # Configuration

/data/chrony/
├── chronyd.pid                              # Process ID
├── chrony.drift                             # Clock drift file
└── *.log                                    # Log files
```

## Dependencies

### Build Time
- ARM cross-compiler: `gcc-arm-linux-gnueabihf`
- Build tools: `make`, `curl`, `tar`
- Go 1.25+ (for webserver rebuild)

### Runtime (Device)
- GPS receiver on `/dev/ttyS2`
- Writable `/data/chrony/` directory
- UDP port 123 available
- System V shared memory support (kernel feature)

## Deployment Workflow

### Initial Setup
```bash
# 1. Build Chrony
./build-chrony.sh

# 2. Build and deploy webserver with SHM support
make build deploy

# 3. Deploy Chrony
make deploy-chrony

# 4. Start services (automatic via webserver-ctl.sh)
make restart
```

### Updates
```bash
# Update webserver only
make build deploy restart

# Update Chrony only
make build-chrony deploy-chrony restart-chrony

# Update all
make build build-chrony deploy deploy-chrony restart
```

### Monitoring
```bash
# Check all service status
make status

# Check NTP server specifically
make status-chrony

# View connected clients
make clients-chrony

# Watch GPS sync
make sources-chrony

# Follow logs
make logs-chrony
```

## Configuration Options

### Chrony Config Tuning

**Aggressive GPS tracking (best accuracy):**
```conf
refclock SHM 0 refid GPS precision 1e-4 offset 0.0 delay 0.0
maxsamples 64
minsamples 8
```

**Conservative (stable):**
```conf
refclock SHM 0 refid GPS precision 1e-3 offset 0.0 delay 0.0
maxsamples 16
minsamples 4
```

**Restrict client access:**
```conf
# Only allow specific subnet
allow 192.168.11.0/24
deny all
```

### Client Configuration Examples

**Ubuntu/Debian:**
```conf
# /etc/chrony/chrony.conf
server 192.168.11.1 iburst prefer minpoll 4 maxpoll 6
```

**macOS:**
```bash
sudo sntp -sS 192.168.11.1
```

**iOS/Android:**
Use third-party NTP apps:
- iOS: ClockSync, NTP Client
- Android: ClockSync, NTP Time

## Troubleshooting

### Chrony Not Starting
```bash
# Check logs
make logs-chrony

# Common issues:
# - Config file missing
# - Port 123 in use
# - No write access to /data/chrony/

# Manual start with verbose output
adb shell "/data/apps/chronyd -d -f /data/config/chrony.conf"
```

### GPS Not Syncing
```bash
# Check shared memory
adb shell "ipcs -m"
# Should see shared memory segment

# Check GPS status
adb shell "tail -50 /data/webserver.log | grep GPS"

# Check chrony sources
make sources-chrony
# GPS should show as available
```

### Clients Can't Connect
```bash
# Check firewall (shouldn't be one, but verify)
adb shell "iptables -L -n"

# Check chrony is listening
adb shell "netstat -ulnp | grep :123"
# Expected: chronyd listening on 0.0.0.0:123

# Test from client
ping 192.168.11.1        # Verify network
ntpdate -q 192.168.11.1  # Query time
```

### High Offset/Jitter
```bash
# Check GPS fix quality
# GPS should be RTK Fixed (quality 4) for best results

# Check refclock statistics
adb shell "/data/apps/chronyc sourcestats"

# Tune precision in chrony.conf if needed
# Change: precision 1e-3 → precision 1e-4
```

## Performance Metrics

### Expected Performance

| Metric | Value |
|--------|-------|
| GPS sync accuracy | ±50-200ns |
| Client accuracy (WiFi) | ±1-10ms |
| Client accuracy (LTE) | ±10-50ms |
| Memory usage | ~5MB (chronyd + logs) |
| CPU usage | <1% (idle), ~2% (active clients) |
| Startup time | <2 seconds |
| Max clients | 100+ (UDP stateless) |

### Monitoring Commands

```bash
# Real-time tracking
watch -n1 'adb shell "/data/apps/chronyc tracking"'

# Client activity
watch -n5 'adb shell "/data/apps/chronyc clients"'

# Resource usage
adb shell "top | grep chronyd"
```

## Security Considerations

### Network Security
- NTP runs on UDP :123 (unencrypted)
- Only allow trusted networks in `chrony.conf`
- Consider VPN (Tailscale) for remote NTP access

### Access Control
```conf
# Restrict to specific IPs
allow 192.168.11.0/24
deny all

# Or specific hosts
allow 192.168.11.50
allow 192.168.11.51
deny all
```

### Rate Limiting
```conf
# Limit query rate per client
ratelimit interval 3 burst 8
```

## Future Enhancements

### Phase 9: Web UI Integration (Optional)
- Add NTP status to dashboard
- Show connected clients
- Display GPS sync quality
- Stratum visualization

### Phase 10: Multi-Rover Time Sync (Optional)
- Configure rovers to sync with each other
- Mesh time synchronization
- Backup time sources

### Phase 11: PTP Support (Future Hardware)
- If hardware upgraded to support Ethernet + PTP
- Implement PTPd alongside Chrony
- Sub-microsecond synchronization

## References

- [Chrony Documentation](https://chrony-project.org/documentation.html)
- [Chrony FAQ](https://chrony-project.org/faq.html)
- [NTP Pool Project](https://www.ntppool.org/)
- [GPS Time Reference](https://www.nist.gov/pml/time-and-frequency-division/time-realization/gps-time-transfer)

## Implementation Checklist

- [ ] Phase 1: Cross-compile Chrony for ARM
  - [ ] Download Chrony source
  - [ ] Create build script
  - [ ] Test static build
  - [ ] Verify ARM compatibility
- [ ] Phase 2: Modify GPS code for shared memory
  - [ ] Add SHM structure definition
  - [ ] Implement initChronySHM()
  - [ ] Implement updateChronySHM()
  - [ ] Integrate with gpsReaderLoop
  - [ ] Test shared memory writes
- [ ] Phase 3: Create Chrony configuration
  - [ ] Write chrony.conf
  - [ ] Test configuration syntax
  - [ ] Tune precision parameters
- [ ] Phase 4: Create Chrony control script
  - [ ] Write chrony-ctl.sh
  - [ ] Implement start/stop/status
  - [ ] Test manual control
- [ ] Phase 5: Update webserver control script
  - [ ] Add Chrony start/stop hooks
  - [ ] Add monitoring support
  - [ ] Test integration
- [ ] Phase 6: Update Makefile
  - [ ] Add build-chrony target
  - [ ] Add deploy-chrony target
  - [ ] Add management targets
  - [ ] Test deployment
- [ ] Phase 7: Create build script
  - [ ] Write build-chrony.sh
  - [ ] Test cross-compilation
  - [ ] Verify binary size
- [ ] Phase 8: Testing & validation
  - [ ] Test GPS sync
  - [ ] Test Linux clients
  - [ ] Test Windows clients
  - [ ] Test multiple clients
  - [ ] Test GPS loss recovery
  - [ ] Test crash recovery
  - [ ] Load testing

## Timeline

| Phase | Duration | Cumulative |
|-------|----------|------------|
| 1. Cross-compile Chrony | 2-3 hours | 3h |
| 2. GPS SHM integration | 2-3 hours | 6h |
| 3. Configuration | 1 hour | 7h |
| 4. Control script | 2 hours | 9h |
| 5. Webserver updates | 1 hour | 10h |
| 6. Makefile updates | 1 hour | 11h |
| 7. Build script | 2-3 hours | 14h |
| 8. Testing | 2-3 hours | 17h |
| **Total** | **13-17 hours** | **~2 days** |

## Success Criteria

✓ Chrony builds successfully for ARM v7
✓ GPS time written to shared memory
✓ Chrony syncs to GPS (Stratum 1)
✓ NTP clients can query rover time
✓ Accuracy ≤ 10ms over WiFi
✓ Automatic crash recovery works
✓ Monitoring integration complete
✓ Documentation complete

## Conclusion

This implementation will transform the Frodobot rover into a GPS-synchronized Stratum 1 NTP server, enabling other devices to synchronize their clocks with GPS-level accuracy. The solution integrates seamlessly with the existing control scripts and monitoring system, requires no changes to hardware, and provides a standardized NTP interface compatible with all major platforms.
