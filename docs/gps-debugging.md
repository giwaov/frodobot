# GPS Debugging and Troubleshooting

This document details GPS debugging procedures, common issues, and solutions for the Frodobot webserver GPS implementation.

## Table of Contents
1. [GPS System Overview](#gps-system-overview)
2. [Common Issues](#common-issues)
3. [Debugging Procedures](#debugging-procedures)
4. [Case Study: Silent GPS Reader Failure](#case-study-silent-gps-reader-failure)
5. [Monitoring and Logging](#monitoring-and-logging)

## GPS System Overview

### Hardware Setup
- **GPS Module**: Multi-constellation GNSS receiver (GPS, GLONASS, Galileo, BeiDou)
- **Serial Port**: `/dev/ttyS2` at 115200 baud
- **Protocol**: NMEA 0183 for position output, RTCM3 for RTK corrections input
- **Shared Port**: Same port used for reading NMEA and writing RTCM corrections

### Data Flow
```
GPS Module → /dev/ttyS2 → GPS Reader Goroutine → currentGPS (shared data)
                              ↓
                         State Estimator
                              ↓
                    WebSocket Stream → Dashboard

NTRIP Caster → RTCM Corrections → /dev/ttyS2 → GPS Module
```

### GPS Fix Quality Levels
| Fix Quality | Accuracy | Description |
|------------|----------|-------------|
| 0 | N/A | Invalid/No fix |
| 1 | ±5-10m | Standard GPS |
| 2 | ±1-3m | DGPS (Differential) |
| 4 | ±2cm | RTK Fixed (best) |
| 5 | ±10-50cm | RTK Float |

## Common Issues

### 1. Dashboard Shows "--" or Invalid GPS Data

**Symptoms:**
- Dashboard displays `Lat: --`, `Lon: --`
- GPS Fix shows "Invalid"
- Satellites count shows 0
- GPS Signal may show a percentage (indicating partial functionality)

**Possible Causes:**
- GPS reader goroutine crashed silently
- Serial port scanner stopped without logging error
- GPS hardware not sending data
- GPS in cold start (normal for first 30-60 seconds)

**See:** [Case Study: Silent GPS Reader Failure](#case-study-silent-gps-reader-failure)

### 2. GPS Stuck in Cold Start

**Symptoms:**
- Fix quality remains at 0 for extended period (>2 minutes)
- GSV sentences show satellites with SNR values
- No valid GGA position

**Causes:**
- Poor sky view (indoors, under cover, urban canyon)
- Antenna disconnected or damaged
- Insufficient time elapsed (cold start takes 30-60s outdoors)

**Solutions:**
1. Move rover outdoors with clear sky view
2. Wait 1-2 minutes for satellite acquisition
3. Check antenna connection
4. Verify GPS module power LED

### 3. GPS Coordinates Are Zero (0.000000, 0.000000)

**Symptoms:**
- Latitude and longitude both show exactly 0.000000
- Fix quality = 0
- May have logged "State estimator initialized at lat=0.000000, lon=0.000000"

**Causes:**
- GPS initialized before acquiring first fix
- State estimator captured invalid initial position
- GPS reader started but no valid NMEA sentences received

**Solutions:**
- This is normal during startup - wait for fix acquisition
- Check logs for "GPS fix quality changed: -1 → 1" indicating fix acquired
- If stuck >2 minutes, see "GPS Stuck in Cold Start" above

### 4. RTK Not Achieving Fixed Status

**Symptoms:**
- GPS stays at fix quality 1 (standard GPS)
- Never progresses to quality 4 (RTK Fixed) or 5 (RTK Float)
- NTRIP connected and sending corrections

**Causes:**
- Base station too far away (>30km)
- Insufficient correction data duration (needs ~5 minutes)
- GPS module doesn't support RTK
- Poor satellite geometry

**Solutions:**
1. Check base station distance: `curl http://IP:3000/api/rtk-status`
2. Verify RTK-capable GPS module
3. Wait 5-10 minutes for RTK convergence
4. Ensure good sky view (same as standard GPS)

## Debugging Procedures

### Step 1: Check GPS Hardware

Verify GPS module is sending data on serial port:

```bash
# Read raw NMEA sentences from GPS
adb shell "timeout 3 cat /dev/ttyS2"

# Expected output:
# $GNGGA,021615.000,4005.588631,N,08251.054572,W,1,06,2.13,318.792,M,-33.199,M,,*42
# $GNRMC,021615.000,A,4005.588631,N,08251.054572,W,0.105,004.73,141025,,,A,V*21
# $GPGSV,2,1,08,02,,,21,07,43,174,29,13,21,286,28,17,46,249,27,1*5E
```

**What to look for:**
- **GGA sentences**: Position data (lat/lon/alt)
- **RMC sentences**: Heading and speed
- **GSV sentences**: Satellite signal strength (SNR)
- **Non-empty lat/lon fields**: Valid fix (e.g., `4005.588631,N,08251.054572,W`)
- **Empty lat/lon fields**: No fix yet (e.g., `,,,,0,00`)

### Step 2: Check Webserver GPS Logs

Review GPS-related log messages:

```bash
# Check GPS startup and status
adb shell "grep -i 'GPS\|State estimator' /data/webserver.log | tail -20"

# Expected on successful startup:
# GPS reader started on /dev/ttyS2
# GPS fix quality changed: -1 → 1 (sats=15, lat=40.093245, lon=-82.850728)
# State estimator initialized at lat=40.093245, lon=-82.850728 (fix quality 1)
```

**Key log messages:**
- `GPS reader started on /dev/ttyS2` - Reader initialized successfully
- `GPS fix quality changed: -1 → 1` - Fix acquired (NEW in improved version)
- `GPS update: fix=1, sats=12, lat=X, lon=Y` - Periodic updates every 30s (NEW)
- `State estimator initialized at lat=X, lon=Y` - State estimator ready
- `GPS reader error: <error>` - Scanner encountered error (NEW)
- `GPS reader exited (EOF or port closed)` - Reader terminated (NEW)
- `GPS reader goroutine CRASHED: <panic>` - Goroutine panic (NEW)

### Step 3: Check GPS Data API

Query current GPS status via REST API:

```bash
curl http://IP:3000/data 2>/dev/null | python3 -m json.tool | grep -A 10 gps
```

**Expected output with valid fix:**
```json
{
  "gps_signal": 55.0,
  "latitude": 40.093245,
  "longitude": -82.850728,
  "altitude": 302.5,
  "satellites": 15,
  "fix_quality": 1,
  "hdop": 1.0,
  "hpe": 5.0
}
```

### Step 4: Check WebSocket Stream

The dashboard receives GPS data via WebSocket, not REST API. To debug WebSocket data:

```bash
# Check if WebSocket clients are connected
adb shell "grep 'WebSocket client' /data/webserver.log | tail -5"

# Expected output:
# WebSocket client connected, streaming at 10.0 Hz
```

### Step 5: Verify System Uptime

GPS cold start requires time. Check how long system has been running:

```bash
adb shell "uptime"

# If uptime < 2 minutes, cold start in progress (normal)
# If uptime > 5 minutes with no fix, investigate further
```

### Step 6: Test NMEA Parsing Locally

If GPS hardware sends data but webserver shows no position:

```go
// Create test file: test_gps_parse.go
package main

import (
    "fmt"
    "log"
    "github.com/adrianmo/go-nmea"
)

func main() {
    // Test with actual NMEA sentence from rover
    sentence := "$GNGGA,022236.000,4005.594479,N,08251.043256,W,1,12,1.76,302.415,M,-33.199,M,,*42"

    s, err := nmea.Parse(sentence)
    if err != nil {
        log.Fatalf("Parse error: %v", err)
    }

    gga := s.(nmea.GGA)
    fmt.Printf("Lat: %.6f, Lon: %.6f, Fix: %s, Sats: %d\n",
        gga.Latitude, gga.Longitude, gga.FixQuality, gga.NumSatellites)
}
```

Run with: `go run test_gps_parse.go`

## Case Study: Silent GPS Reader Failure

### Problem Description

**Symptoms observed:**
- Dashboard showed GPS Signal = 55% (good)
- Dashboard showed Satellites = 0, Lat/Lon = "--", Fix = Invalid
- GPS hardware was sending valid NMEA sentences with 12-15 satellites locked
- Webserver logs showed only initial startup message, no subsequent GPS updates
- System had been running 8+ minutes (well past cold start time)

**What was happening:**
The GPS reader goroutine was silently stopping after the initial GGA sentence during cold start (when fix quality = 0). No errors were logged, making the issue invisible.

### Root Cause

The GPS reader implementation (gps.go:161-252) had several weaknesses:

1. **No error checking** on `scanner.Err()` - If the scanner encountered an error and exited the read loop, no log message was generated
2. **Silent failures** - Goroutine could crash (panic) without any indication
3. **No liveness monitoring** - After initial startup log, no periodic updates to confirm reader was still running
4. **No update tracking** - Impossible to tell if GGA sentences were being processed

The most likely scenario: Scanner encountered an error reading from `/dev/ttyS2` and exited the `for scanner.Scan()` loop without logging anything.

### Solution Implemented

Enhanced GPS reader with comprehensive error handling and monitoring (gps.go:170-278):

#### 1. Panic Recovery
```go
go func() {
    defer func() {
        if r := recover(); r != nil {
            log.Printf("GPS reader goroutine CRASHED: %v", r)
            buf := make([]byte, 4096)
            n := runtime.Stack(buf, false)
            log.Printf("GPS reader stack trace:\n%s", buf[:n])
        }
    }()
    // ... reader code ...
}()
```

**Benefit:** Catches goroutine panics and logs full stack trace for debugging

#### 2. Update Tracking and Logging
```go
updateCount := 0
lastLogTime := time.Now()
lastFixQuality := -1

// In GGA parsing:
updateCount++

// Log fix quality changes
if gps.FixQuality != lastFixQuality {
    log.Printf("GPS fix quality changed: %d → %d (sats=%d, lat=%.6f, lon=%.6f)",
        lastFixQuality, gps.FixQuality, gps.Satellites, gps.Latitude, gps.Longitude)
    lastFixQuality = gps.FixQuality
}

// Periodic updates (every 30s when fix valid)
if time.Since(lastLogTime) > 30*time.Second && gps.FixQuality > 0 {
    log.Printf("GPS update: fix=%d, sats=%d, lat=%.6f, lon=%.6f, HDOP=%.2f (%.0f updates/30s)",
        gps.FixQuality, gps.Satellites, gps.Latitude, gps.Longitude, gps.HDOP,
        float64(updateCount)*30.0/time.Since(lastLogTime).Seconds())
    lastLogTime = time.Now()
    updateCount = 0
}
```

**Benefits:**
- **Immediate fix acquisition feedback** - Logs when GPS transitions from no fix to valid fix
- **Liveness monitoring** - Periodic updates confirm reader is still processing data
- **Update rate tracking** - Shows GGA sentence processing rate for performance monitoring
- **State change detection** - Logs all fix quality transitions (0→1, 1→4 for RTK, etc.)

#### 3. Scanner Error Checking
```go
// After scanner.Scan() loop exits:
if err := scanner.Err(); err != nil {
    log.Printf("GPS reader error: %v", err)
} else {
    log.Printf("GPS reader exited (EOF or port closed)")
}
```

**Benefit:** Always logs why scanner stopped, whether error or normal termination

### Verification

After deploying the fix:

```bash
# Logs now show clear GPS lifecycle:
2021/01/01 12:15:49 GPS reader started on /dev/ttyS2
2021/01/01 12:15:50 GPS fix quality changed: -1 → 1 (sats=15, lat=40.093245, lon=-82.850728)
2021/01/01 12:15:50 State estimator initialized at lat=40.093245, lon=-82.850728 (fix quality 1)
```

**Results:**
- ✅ GPS acquired fix within 1 second of startup
- ✅ Fix quality change logged immediately
- ✅ Dashboard shows valid coordinates
- ✅ 14-15 satellites locked (excellent signal)
- ✅ State estimator initialized with valid position
- ✅ RTK corrections being received and injected

### Lessons Learned

1. **Always check scanner.Err()** after loop exit - Errors don't automatically propagate
2. **Add panic recovery to all long-running goroutines** - Silent crashes are hard to debug
3. **Log state transitions** - Critical for understanding system behavior
4. **Implement liveness monitoring** - Periodic heartbeats confirm background tasks are running
5. **Track update rates** - Performance metrics help identify bottlenecks

## Monitoring and Logging

### GPS Log Messages (After Enhancement)

**Startup:**
```
GPS reader started on /dev/ttyS2
```

**Fix Acquisition:**
```
GPS fix quality changed: -1 → 1 (sats=15, lat=40.093245, lon=-82.850728)
State estimator initialized at lat=40.093245, lon=-82.850728 (fix quality 1)
```

**Periodic Updates (every 30s when fix valid):**
```
GPS update: fix=1, sats=14, lat=40.093241, lon=-82.850721, HDOP=1.76 (30 updates/30s)
```

**RTK Fix Acquisition:**
```
GPS fix quality changed: 1 → 5 (sats=16, lat=40.093245, lon=-82.850728)  # RTK Float
GPS fix quality changed: 5 → 4 (sats=16, lat=40.093245, lon=-82.850728)  # RTK Fixed
```

**Errors:**
```
GPS reader error: read /dev/ttyS2: input/output error
GPS reader exited (EOF or port closed)
GPS reader goroutine CRASHED: runtime error: invalid memory address
```

### Recommended Monitoring

**1. Startup Verification (first 60 seconds):**
```bash
# Should see GPS reader start and fix acquisition within 1-2 minutes
adb shell "grep 'GPS' /data/webserver.log | tail -5"
```

**2. Fix Quality Monitoring:**
```bash
# Track fix quality transitions (especially for RTK)
adb shell "grep 'GPS fix quality changed' /data/webserver.log"
```

**3. Update Rate Monitoring:**
```bash
# Check periodic updates to confirm continuous operation
adb shell "grep 'GPS update:' /data/webserver.log | tail -5"
```

**4. Error Detection:**
```bash
# Look for GPS errors or crashes
adb shell "grep -i 'GPS.*error\|GPS.*crashed\|GPS.*exited' /data/webserver.log"
```

### Performance Metrics

**Expected GPS Update Rates:**
- **GGA sentences**: 1 Hz (once per second)
- **RMC sentences**: 1 Hz (once per second)
- **GSV sentences**: ~0.2 Hz (once per 5 seconds, varies by constellation)

**Expected Fix Acquisition Times:**
- **Cold start**: 30-60 seconds (outdoors, clear sky)
- **Warm start**: 10-20 seconds (recent almanac data)
- **Hot start**: 1-5 seconds (recent position and time)

**Expected RTK Convergence:**
- **RTK Float**: 1-5 minutes after RTCM corrections start
- **RTK Fixed**: 5-15 minutes after RTCM corrections start
- Depends on: satellite geometry, base station distance, correction quality

## Reference

### Related Files
- `gps.go:161-278` - GPS reader implementation with error handling
- `ntrip.go` - NTRIP client for RTK corrections
- `websocket.go:54-145` - GPS data exposure via WebSocket
- `estimation/state_estimator.go` - State estimation with GPS fusion

### Related Documentation
- [RTK GPS Implementation](rtk-gps-implementation.md)
- [README.md](../README.md) - GPS troubleshooting section

### External Resources
- [NMEA 0183 Specification](https://www.nmea.org/content/STANDARDS/NMEA_0183_Standard)
- [go-nmea Library](https://github.com/adrianmo/go-nmea)
- [RTCM 3 Standard](https://rtcm.myshopify.com/collections/differential-global-navigation-satellite-dgnss-standards)
