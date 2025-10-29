# Time Synchronization System

## Overview

The Frodobot rover implements a dual-layer GPS-based time synchronization system:

1. **Initial System Time Sync** - One-time correction at startup
2. **Chrony NTP Server** - Continuous time discipline + network time server

This architecture ensures the rover's system clock is accurate and provides GPS-disciplined time to other devices on the network.

## Architecture

```
┌─────────────────────────────────────────────────────────────────┐
│                         GPS Receiver                             │
│                  (NMEA sentences every 1 second)                 │
└────────────────────────────┬────────────────────────────────────┘
                             │
                   ┌─────────▼─────────┐
                   │   gps.go Parser   │
                   │  (RMC sentences)  │
                   └─────────┬─────────┘
                             │
              ┌──────────────┴──────────────┐
              │                             │
    ┌─────────▼──────────┐      ┌──────────▼───────────┐
    │ syncSystemTimeFromGPS()   │  updateChronySHM()    │
    │  (ONE-TIME SYNC)    │      │  (CONTINUOUS FEED)   │
    └─────────┬──────────┘      └──────────┬───────────┘
              │                             │
    ┌─────────▼──────────┐      ┌──────────▼───────────┐
    │  settimeofday()    │      │  System V Shared Mem │
    │  Set system clock  │      │  (SHM key 0x4e545030)│
    │  (5 min delay)     │      │                      │
    └────────────────────┘      └──────────┬───────────┘
                                           │
                                ┌──────────▼───────────┐
                                │   chronyd daemon     │
                                │  (Chrony NTP Server) │
                                └──────────┬───────────┘
                                           │
                        ┌──────────────────┴──────────────────┐
                        │                                     │
              ┌─────────▼──────────┐              ┌──────────▼───────────┐
              │ System Clock       │              │ NTP Server (UDP 123) │
              │ Discipline         │              │ Serves time to       │
              │ (gradual adj.)     │              │ network clients      │
              └────────────────────┘              └──────────────────────┘
```

## System Components

### 1. Initial System Time Sync (`syncSystemTimeFromGPS`)

**Location**: `gps.go:186-223`

**Purpose**: Performs one-time system clock correction at rover startup.

**Behavior**:
- Waits **5 minutes** from process start to collect best GPS fix quality
- Tracks the best fix quality received during the wait period
- After 5 minutes, sets system time using `settimeofday()` syscall
- **Never syncs again** - one-time operation per process

**Why 5 minutes?**
- GPS fix quality improves after satellites are acquired
- RTK corrections may arrive during this period
- Ensures we get the most accurate initial time

**Code Flow**:
```go
if tempGPS.TimeValid && gps.FixQuality > 0 {
    syncSystemTimeFromGPS(tempGPS.GPSTime, gps.FixQuality)  // Once at 5min mark
    updateChronySHM(tempGPS.GPSTime, gps.FixQuality)        // Every second
}
```

### 2. Chrony NTP Server

**Purpose**: Continuous time discipline + network time distribution.

**Key Files**:
- `chronyd` - NTP server daemon (binary)
- `chronyc` - Command-line monitoring client
- `/data/config/chrony.conf` - Configuration file
- `/data/apps/chrony-ctl.sh` - Service control script
- `/data/chrony/` - Log and state files

**Features**:
- **Stratum 1 NTP Server** - Direct GPS reference clock
- **Shared Memory Interface** - GPS time via System V SHM
- **Clock Discipline** - Gradual system clock adjustments
- **Network Distribution** - Serves time via NTP (UDP port 123)
- **Command Monitoring** - chronyc interface (UDP port 323)

### 3. Shared Memory Communication

**Mechanism**: System V shared memory (IPC)

**SHM Segment Details**:
- **Key**: `0x4e545030` ('NTP0')
- **Size**: 80 bytes
- **Permissions**: 0600 (rw-------)
- **Attachments**: 2 (webserver + chronyd)

**Structure** (gps.go:63-77):
```go
type chronySHMSegment struct {
    mode                  int32  // 0 = invalid, 1 = valid
    count                 int32  // incremented on each update
    clockTimeStampSec     int32  // GPS time seconds
    clockTimeStampUSec    int32  // GPS time microseconds
    receiveTimeStampSec   int32  // System time seconds
    receiveTimeStampUSec  int32  // System time microseconds
    leap                  int32  // leap second indicator
    precision             int32  // time precision in nanoseconds
    nsamples              int32  // number of samples
    valid                 int32  // validity flag
    clockTimeStampNSec    int32  // GPS time nanoseconds
    receiveTimeStampNSec  int32  // System time nanoseconds
    dummy                 [8]int32 // padding (80 bytes total)
}
```

**Update Frequency**: Every 1 second (with each GPS RMC sentence)

**Precision Values** (based on GPS fix quality):
- RTK Fixed (quality 4): 50 nanoseconds
- RTK Float (quality 5): 100 nanoseconds
- DGPS (quality 2): 500 nanoseconds
- Standard GPS (quality 1): 1 millisecond

## Configuration

### Chrony Configuration File

**Location**: `/data/config/chrony.conf`

**Key Settings**:

```conf
# GPS reference clock via shared memory
refclock SHM 0 refid GPS precision 1e-3 offset 0.0 delay 0.0

# Network access control
allow 192.168.11.0/24   # WiFi AP clients
allow 10.0.0.0/8        # Private networks
allow 100.64.0.0/10     # Tailscale VPN

# Stratum 1 server configuration
local stratum 1
minsources 1

# Files
driftfile /data/chrony/chrony.drift
pidfile /data/chrony/chronyd.pid
logdir /data/chrony

# Logging
log measurements statistics tracking refclocks

# Rate limiting
ratelimit interval 3 burst 8 leak 2

# Command monitoring
cmdport 323
bindcmdaddress 127.0.0.1
bindcmdaddress ::1
```

### Build Configuration

**Location**: `build-chrony.sh`

**Compile Options**:
```bash
./configure \
    --prefix=/usr/local \
    --disable-readline \      # No readline dependency
    --without-nss \           # No NSS crypto
    --without-tomcrypt \      # No tomcrypt
    --without-gnutls \        # No GNUTLS
    --disable-sechash \       # No secure hash
    --disable-privdrop        # No privilege dropping (embedded)
    # --disable-cmdmon removed to enable chronyc monitoring
```

**Cross-compilation for ARM v7**:
```bash
CC="arm-linux-gnueabihf-gcc"
CFLAGS="-static -Os"
LDFLAGS="-static"
```

## Monitoring and Commands

### Makefile Targets

```bash
# Build and deploy
make build-chrony          # Cross-compile Chrony for ARM
make deploy-chrony         # Deploy to device via adb

# Service control
make start-chrony          # Start chronyd daemon
make stop-chrony           # Stop chronyd daemon
make status-chrony         # Show detailed status

# Monitoring
make sources-chrony        # Show GPS reference clock status
make clients-chrony        # Show connected NTP clients
make logs-chrony           # View chronyd logs
```

### chronyc Commands (on device)

```bash
# Connect to device
adb shell

# Time sources
/data/apps/chronyc sources       # Show reference clock status
/data/apps/chronyc sourcestats   # Show source statistics

# System status
/data/apps/chronyc tracking      # Show system clock status
/data/apps/chronyc activity      # Show daemon activity

# Client connections
/data/apps/chronyc clients       # Show connected NTP clients

# Advanced
/data/apps/chronyc serverstats   # Show server statistics
/data/apps/chronyc rtcdata       # Show RTC data (if available)
```

### Service Control Script

**Location**: `/data/apps/chrony-ctl.sh`

```bash
# Start/stop/restart
/data/apps/chrony-ctl.sh start
/data/apps/chrony-ctl.sh stop
/data/apps/chrony-ctl.sh restart

# Status and monitoring
/data/apps/chrony-ctl.sh status    # Full status report
/data/apps/chrony-ctl.sh sources   # GPS reference status
/data/apps/chrony-ctl.sh clients   # Connected clients
/data/apps/chrony-ctl.sh logs      # View recent logs
```

### Log Files

**Location**: `/data/chrony/`

```bash
# Real-time GPS measurements
cat /data/chrony/refclocks.log

# System tracking statistics
cat /data/chrony/tracking.log

# General statistics
cat /data/chrony/statistics.log

# Measurement data
cat /data/chrony/measurements.log
```

### Shared Memory Inspection

```bash
# View all shared memory segments
adb shell "ipcs -m"

# Expected output:
# key        shmid  owner  perms  bytes  nattch  status
# 0x4e545030 3      root   600    80     2

# Check attachments (should be 2: webserver + chronyd)
```

## Network Integration

### NTP Server

**Port**: UDP 123
**Bind Address**: 0.0.0.0 (all interfaces)
**Stratum Level**: 1 (GPS reference)

**Client Configuration** (other devices):

Linux/macOS:
```bash
# One-time sync
sudo ntpdate 192.168.11.1

# Or add to /etc/chrony/chrony.conf (or /etc/ntp.conf)
server 192.168.11.1 iburst prefer
```

Windows:
```powershell
# PowerShell (as Administrator)
w32tm /config /manualpeerlist:192.168.11.1 /syncfromflags:manual /reliable:yes /update
w32tm /resync
```

### Command Monitoring Port

**Port**: UDP 323
**Bind Address**: 127.0.0.1 (localhost only)
**Access**: Local only (security)

## Service Lifecycle

### Startup Integration

**Location**: `webserver-ctl.sh`

Chrony is integrated into the webserver control script:

```bash
# Startup sequence
1. Tailscale VPN
2. Chrony NTP Server  ← Starts with webserver
3. go2rtc
4. Camera daemon
5. Web server
```

**Code** (webserver-ctl.sh:138-142):
```bash
# Start Chrony NTP server if control script exists
if [ -x "$CHRONY_CTL" ]; then
    echo ""
    "$CHRONY_CTL" start
fi
```

### Automatic Monitoring

**Location**: `webserver-ctl.sh` monitor loop

**Check Interval**: Every 10 seconds
**Max Failures**: 5
**Action**: Automatic restart on crash

**Code** (webserver-ctl.sh:435-461):
```bash
# Check Chrony NTP server if control script exists
if [ -x "$CHRONY_CTL" ]; then
    if ! "$CHRONY_CTL" status > /dev/null 2>&1; then
        CHRONY_FAILURES=$((CHRONY_FAILURES + 1))

        if [ "$CHRONY_FAILURES" -le "$MAX_FAILURES" ]; then
            log_monitor "CRASH DETECTED: Chrony not running"
            log_monitor "Restarting Chrony..."
            "$CHRONY_CTL" start >> "$MONITOR_LOG" 2>&1

            if "$CHRONY_CTL" status > /dev/null 2>&1; then
                log_monitor "Chrony restarted successfully"
                CHRONY_FAILURES=0
            fi
        fi
    fi
fi
```

## Performance and Accuracy

### Expected Accuracy

**GPS without PPS signal**:
- Initial offset: ±10-50 milliseconds
- Converged accuracy: ±1-5 milliseconds (after several minutes)
- Jitter: ±3-10 milliseconds

**Over Network** (WiFi/LTE):
- WiFi: ±1-10 milliseconds
- LTE: ±10-50 milliseconds

### Convergence Time

- **Initial sync**: 5 minutes (waiting for best GPS fix)
- **Clock discipline**: 15-30 minutes (Chrony convergence)
- **Full stability**: 1-2 hours

### System Load

- **chronyd CPU**: <1% (idle), ~2-5% (active sync)
- **Memory**: ~1 MB (static binary)
- **Binary Size**: 642 KB (chronyd), 514 KB (chronyc)

## Troubleshooting

### Check if chronyd is running

```bash
adb shell "ps | grep chronyd"
# Should show: /data/apps/chronyd -U -f /data/config/chrony.conf
```

### Check ports are listening

```bash
adb shell "netstat -ln | grep -E ':(123|323)'"
# Expected:
# udp  0  0  0.0.0.0:123      0.0.0.0:*     (NTP server)
# udp  0  0  127.0.0.1:323    0.0.0.0:*     (chronyc monitoring)
```

### Check shared memory segment

```bash
adb shell "ipcs -m | grep 0x4e545030"
# Expected:
# 0x4e545030  3  root  600  80  2
#                              ↑ Should be 2 (webserver + chronyd)
```

### Check GPS reference clock

```bash
make sources-chrony
# Expected output:
# #* GPS   Stratum 0   Poll 4   Reach 17   LastRx <20
#  ↑ asterisk (*) means GPS is selected as best source
```

### Common Issues

#### 1. "Could not get user/group ID of root"

**Cause**: Old binary without `-U` flag support
**Solution**: Rebuild Chrony from patched source
```bash
make build-chrony deploy-chrony
```

#### 2. "shmget() failed : Invalid argument"

**Cause**: SHM structure size mismatch
**Solution**: Verify structure is 80 bytes (fixed in current version)
```bash
adb shell "ipcs -m | grep 0x4e545030"  # Should show 80 bytes
```

#### 3. GPS showing "Stratum 0, Reach 0"

**Cause**: No GPS time data in shared memory yet
**Solution**: Wait for GPS fix, check webserver is running
```bash
adb shell "ps | grep webserver"  # Verify webserver is running
```

#### 4. "506 Cannot talk to daemon"

**Cause**: Command monitoring disabled or port not listening
**Solution**: Rebuild with CMDMON enabled (current default)
```bash
# Check if port 323 is listening
adb shell "netstat -ln | grep 323"
```

#### 5. No NTP clients connecting

**Cause**: Firewall blocking port 123
**Solution**: Check allow rules in chrony.conf
```bash
adb shell "cat /data/config/chrony.conf | grep allow"
```

### Debug Logs

```bash
# View all Chrony logs
adb shell "cat /data/chrony/refclocks.log"   # GPS measurements
adb shell "cat /data/chrony/tracking.log"    # System tracking
adb shell "cat /data/chrony/statistics.log"  # Statistics

# Follow logs in real-time
adb shell "tail -f /data/chrony/refclocks.log"
```

### Testing NTP Server

From development machine:
```bash
# Using Python (always available)
python3 -c "
import socket, struct, time
s = socket.socket(socket.AF_INET, socket.SOCK_DGRAM)
s.settimeout(5)
s.sendto(b'\x1b' + 47 * b'\0', ('192.168.11.1', 123))
data, _ = s.recvfrom(1024)
print(f'NTP Server responding, Stratum: {data[1]}')
"

# Using ntpdate (if available)
ntpdate -q 192.168.11.1

# Using chronyc from another machine
chronyc -h 192.168.11.1 sources
```

## Technical Implementation Details

### Patched Chrony Source

**Location**: `lib/chrony/main.c:605-621`

The Chrony source was patched to support embedded uClibc systems:

```c
/* Patch for embedded systems: skip user lookup when user_check is disabled (-U flag) */
if (user_check) {
    pw = getpwnam(user);
    if (!pw)
        LOG_FATAL("Could not get user/group ID of %s", user);
} else {
    /* When user check is disabled, run as root (UID/GID 0) */
    pw = getpwuid(0);
    if (!pw) {
        /* If getpwuid fails on embedded system, create a fake passwd struct */
        static struct passwd fake_pw;
        fake_pw.pw_uid = 0;
        fake_pw.pw_gid = 0;
        pw = &fake_pw;
        LOG(LOGS_INFO, "User check disabled, running as UID/GID 0");
    }
}
```

This allows Chrony to run on systems where NSS (Name Service Switch) is unavailable.

### Go GPS Integration

**Location**: `gps.go:272-323`

The GPS parser feeds Chrony every second:

```go
func updateChronySHM(gpsTime time.Time, fixQuality int) {
    if chronySHM == nil {
        return
    }

    // Only update if GPS has valid fix
    if fixQuality == 0 {
        chronySHM.mode = 0
        chronySHM.valid = 0
        return
    }

    systemTime := time.Now()

    // Atomic update sequence
    chronySHM.count++
    chronySHM.mode = 0   // Invalid during update
    chronySHM.valid = 0

    // Set GPS clock timestamp
    chronySHM.clockTimeStampSec = int32(gpsTime.Unix())
    chronySHM.clockTimeStampUSec = int32(gpsTime.Nanosecond() / 1000)
    chronySHM.clockTimeStampNSec = int32(gpsTime.Nanosecond() % 1000)

    // Set system receive timestamp
    chronySHM.receiveTimeStampSec = int32(systemTime.Unix())
    chronySHM.receiveTimeStampUSec = int32(systemTime.Nanosecond() / 1000)
    chronySHM.receiveTimeStampNSec = int32(systemTime.Nanosecond() % 1000)

    // Set precision based on GPS fix quality
    switch fixQuality {
    case 4: chronySHM.precision = 50       // RTK Fixed: 50ns
    case 5: chronySHM.precision = 100      // RTK Float: 100ns
    case 2: chronySHM.precision = 500      // DGPS: 500ns
    default: chronySHM.precision = 1000000 // GPS: 1ms
    }

    chronySHM.nsamples = 1
    chronySHM.mode = 1   // Mark valid
    chronySHM.valid = 1
}
```

## References

- [Chrony Documentation](https://chrony-project.org/documentation.html)
- [Chrony SHM Refclock](https://chrony-project.org/doc/4.5/chrony.conf.html#refclock)
- [NTP Protocol (RFC 5905)](https://tools.ietf.org/html/rfc5905)
- [System V Shared Memory](https://man7.org/linux/man-pages/man2/shmget.2.html)

## Version History

- **v1.0** - Initial implementation with patched Chrony 4.5
- Dual-layer GPS sync architecture
- System V shared memory integration
- Full chronyc monitoring support
- Automatic service monitoring and restart
