# Time Synchronization Quick Reference

## Common Commands

### Service Control (Makefile)

```bash
make build-chrony          # Build Chrony for ARM
make deploy-chrony         # Deploy to device
make start-chrony          # Start NTP server
make stop-chrony           # Stop NTP server
make status-chrony         # Full status report
make sources-chrony        # GPS reference status
make clients-chrony        # Connected clients
make logs-chrony           # View logs
```

### On-Device Commands (via adb)

```bash
# Service control
adb shell "/data/apps/chrony-ctl.sh start"
adb shell "/data/apps/chrony-ctl.sh stop"
adb shell "/data/apps/chrony-ctl.sh status"

# Monitoring
adb shell "/data/apps/chronyc sources"      # GPS reference clock
adb shell "/data/apps/chronyc tracking"     # System clock status
adb shell "/data/apps/chronyc sourcestats"  # Reference statistics
adb shell "/data/apps/chronyc clients"      # Connected NTP clients
adb shell "/data/apps/chronyc activity"     # Daemon activity
```

### Log Files

```bash
# Real-time GPS measurements
adb shell "tail -f /data/chrony/refclocks.log"

# System tracking statistics
adb shell "tail -f /data/chrony/tracking.log"

# General statistics
adb shell "cat /data/chrony/statistics.log"
```

## Quick Diagnostics

### Is chronyd running?

```bash
adb shell "ps | grep chronyd"
# Should show: /data/apps/chronyd -U -f /data/config/chrony.conf
```

### Are ports listening?

```bash
adb shell "netstat -ln | grep -E ':(123|323)'"
# Expected:
# udp  0  0  0.0.0.0:123      0.0.0.0:*     (NTP server)
# udp  0  0  127.0.0.1:323    0.0.0.0:*     (chronyc)
```

### Is GPS reference working?

```bash
make sources-chrony
# Look for: #* GPS    (asterisk means GPS is selected)
```

### Is shared memory attached?

```bash
adb shell "ipcs -m | grep 0x4e545030"
# Should show: 0x4e545030  X  root  600  80  2
#                                         ↑ Should be 2
```

## Client Configuration

### Linux/macOS

**One-time sync:**
```bash
sudo ntpdate 192.168.11.1
```

**Persistent (Chrony):**
Edit `/etc/chrony/chrony.conf`:
```conf
server 192.168.11.1 iburst prefer
```

**Persistent (ntpd):**
Edit `/etc/ntp.conf`:
```conf
server 192.168.11.1 iburst prefer
```

### Windows

**Command Prompt (as Administrator):**
```cmd
w32tm /config /manualpeerlist:192.168.11.1 /syncfromflags:manual /reliable:yes /update
w32tm /resync
```

**Verify:**
```cmd
w32tm /query /status
w32tm /query /peers
```

## Test NTP Server

### Using Python (always available)

```bash
python3 << 'EOF'
import socket, struct, time
s = socket.socket(socket.AF_INET, socket.SOCK_DGRAM)
s.settimeout(5)
s.sendto(b'\x1b' + 47 * b'\0', ('192.168.11.1', 123))
data, _ = s.recvfrom(1024)
print(f'✅ NTP Server responding, Stratum: {data[1]}')
EOF
```

### Using ntpdate (if available)

```bash
ntpdate -q 192.168.11.1
```

### Using chronyc

```bash
chronyc -h 192.168.11.1 sources
```

## Configuration Files

### Main Config
- **File**: `/data/config/chrony.conf`
- **Edit**: `adb push chrony.conf /data/config/chrony.conf`
- **Restart**: `make restart-chrony`

### Key Settings

```conf
# GPS reference clock (shared memory)
refclock SHM 0 refid GPS precision 1e-3

# Network access control
allow 192.168.11.0/24   # WiFi AP
allow 10.0.0.0/8        # Private networks
allow 100.64.0.0/10     # Tailscale VPN

# Stratum 1 server
local stratum 1
minsources 1

# Command monitoring
cmdport 323
bindcmdaddress 127.0.0.1
```

## Common Issues

### "Could not get user/group ID of root"

**Fix**: Rebuild Chrony (already patched):
```bash
make build-chrony deploy-chrony
make restart-chrony
```

### GPS showing "Reach 0"

**Check**: Webserver is running (feeds GPS data):
```bash
adb shell "ps | grep webserver"
```

### No clients connecting

**Check**: Firewall/network rules, verify allow list:
```bash
adb shell "cat /data/config/chrony.conf | grep allow"
```

### chronyc "Cannot talk to daemon"

**Check**: Port 323 is listening:
```bash
adb shell "netstat -ln | grep 323"
```

If missing, rebuild with CMDMON enabled (current default).

## Monitoring Interpretations

### chronyc sources output

```
#* GPS    Stratum 0   Poll 4   Reach 17   LastRx 10   +1234us[+5678us] +/- 3456us
│└ Selected  └ Direct     └ 16s    └ OK       └ 10s ago  └ Offset  └ Uncertainty
└ Local ref   reference                                   (adj/meas)
```

**Symbols**:
- `*` = Currently selected source
- `#` = Local reference clock
- `+` = Combined source
- `-` = Not combined
- `?` = Unusable
- `x` = False ticker

### chronyc tracking output

```
Stratum         : 1        ← Direct GPS reference
System time     : 0.000003 seconds fast  ← Very accurate!
RMS offset      : 0.000047 seconds       ← 47 microseconds
Frequency       : 2.392 ppm slow         ← Clock drift
Update interval : 16.2 seconds           ← Sample rate
```

**Good values**:
- Stratum: 1 (GPS) or 2 (synced to stratum 1)
- System time offset: < 10ms
- RMS offset: < 100µs (after convergence)
- Update interval: 8-64 seconds

## Performance Metrics

### Expected Accuracy

**GPS without PPS**:
- Initial: ±10-50ms
- Converged: ±1-5ms
- Jitter: ±3-10ms

**Over Network**:
- WiFi: ±1-10ms
- LTE: ±10-50ms

### Convergence Time

- Initial sync: 5 minutes (waiting for GPS)
- Clock discipline: 15-30 minutes
- Full stability: 1-2 hours

### Resource Usage

- CPU: <1% idle, ~2-5% active
- Memory: ~1 MB
- Binary: 642 KB (chronyd), 514 KB (chronyc)

## Full Documentation

For complete documentation, architecture details, troubleshooting, and technical implementation:

👉 **[docs/time-synchronization.md](time-synchronization.md)**
