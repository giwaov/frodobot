# RTK GPS Implementation on Earth Rover Mini+

**Date**: October 11, 2025
**Device**: Earth Rover Mini+ (Frodobot)
**GPS Module**: Quectel LC29HDA
**Status**: ✅ **Fully Implemented with NTRIP Client**

---

## Table of Contents

1. [Hardware Overview](#hardware-overview)
2. [Current RTK Implementation](#current-rtk-implementation)
3. [NTRIP Protocol](#ntrip-protocol)
4. [Configuration](#configuration)
5. [Supported NTRIP Services](#supported-ntrip-services)
6. [Integration Architecture](#integration-architecture)
7. [Monitoring RTK Status](#monitoring-rtk-status)
8. [API Endpoints](#api-endpoints)
9. [Future Enhancements](#future-enhancements)
10. [Troubleshooting](#troubleshooting)

---

## Hardware Overview

### GPS Module: Quectel LC29HDA

**Specifications:**
- **Model**: LC29HDA
- **Features**: Dual-frequency GNSS, RTK-capable
- **Accuracy**:
  - Standard: 2.5m CEP (Circular Error Probable)
  - RTK Fixed: 1cm + 1ppm CEP
  - RTK Float: 25cm + 1ppm CEP
- **Supported Constellations**: GPS, GLONASS, Galileo, BeiDou, QZSS
- **Update Rate**: Up to 20Hz
- **Cold Start**: ~26s
- **RTK Convergence**: ~10s (with good corrections)

**Serial Interface:**
- **Port**: `/dev/ttyS2`
- **Baud Rate**: 115200
- **Protocol**: NMEA0183 (output), RTCM3 (input for corrections)
- **Data Bits**: 8
- **Parity**: None
- **Stop Bits**: 1

**NMEA Sentences Output:**
- `$GNGGA` - Global Positioning System Fix Data (includes fix quality)
- `$GNRMC` - Recommended Minimum Navigation Information
- `$GNGSV` - GNSS Satellites in View
- `$GNGSA` - GNSS DOP and Active Satellites
- `$GNVTG` - Course Over Ground and Ground Speed
- `$GNGLL` - Geographic Position - Latitude/Longitude

**Fix Quality Indicators (GGA sentence):**
- `0` = Invalid
- `1` = GPS fix (SPS) - ±5-10m accuracy
- `2` = DGPS fix - ±1-3m accuracy
- `4` = RTK fixed - ±2cm accuracy
- `5` = RTK float - ±10-50cm accuracy
- `6` = Estimated (dead reckoning)

---

## Current RTK Implementation

### Webserver with Integrated NTRIP Client

The custom Go webserver now includes a full-featured NTRIP client for receiving RTK correction data.

**Implementation Files:**
- `gps.go` - GPS serial port reader, NMEA parser
- `ntrip.go` - NTRIP client implementation
- `rtk_config.go` - RTK configuration management and presets
- `webserver.go` - HTTP/WebSocket endpoints for RTK control

### RTK Workflow

```
┌─────────────────────────────────────────────────────────────────┐
│                        RTK Workflow                              │
└─────────────────────────────────────────────────────────────────┘

1. [Startup]
   └─> GPS reader opens /dev/ttyS2 (read/write mode)
   └─> Load RTK config from /data/rtk_config.json
   └─> Initialize NTRIP client if enabled

2. [NTRIP Connection]
   └─> NTRIPClient connects to configured caster (e.g., rtk.geodnet.com:2101)
   └─> Authenticates with HTTP Basic Auth
   └─> Subscribes to mountpoint (e.g., "AUTO")

3. [Position Sharing]
   └─> GPS reader parses GGA sentences (current rover position)
   └─> Generate formatted GGA with current lat/lon/alt
   └─> Send GGA to NTRIP caster every 10 seconds
   └─> Tells caster our location for nearest base selection

4. [Correction Reception]
   └─> NTRIP caster sends RTCM3 binary corrections
   └─> Parse RTCM3 frames using go-gnss/rtcm library
   └─> Extract base station info from messages 1005/1006

5. [Injection]
   └─> Write RTCM3 data directly to /dev/ttyS2
   └─> LC29HDA receives corrections in real-time
   └─> Typical rate: 1-5 RTCM messages/second

6. [RTK Solution]
   └─> GPS computes RTK-corrected position
   └─> GGA fix_quality updates to 4 (RTK fixed) or 5 (RTK float)
   └─> Position accuracy improves to centimeter-level
   └─> Dashboard displays RTK status and base station distance
```

### Key Features Implemented

✅ **NTRIP Client**
- TCP connection with HTTP Basic Auth
- Automatic reconnection on disconnect
- Configurable reconnect intervals

✅ **GGA Position Updates**
- Generate NMEA GGA sentences from current GPS position
- Periodic transmission to caster (configurable interval)
- Proper NMEA checksum calculation

✅ **RTCM3 Processing**
- Parse RTCM3 messages using `github.com/go-gnss/rtcm/rtcm3`
- Extract base station position from messages 1005/1006
- Convert ECEF coordinates to lat/lon/alt
- Calculate distance to base station using Haversine formula

✅ **GPS Data Injection**
- Write RTCM3 corrections to GPS serial port
- Share serial port between GPS reader and NTRIP client
- Thread-safe serial port access with mutex

✅ **Configuration Management**
- JSON configuration file: `/data/rtk_config.json`
- Service presets (GeodNet, RTK2Go, Emlid, Custom)
- Hot-reload configuration via API

✅ **Status Monitoring**
- Real-time connection status
- Bytes received and message rate
- Base station location and distance
- Last error tracking

✅ **Dashboard Integration**
- RTK fix quality indicator (color-coded)
- Base station distance display
- Horizontal position error (HPE) in meters
- GPS signal strength from SNR values

---

## NTRIP Protocol

**NTRIP** (Networked Transport of RTCM via Internet Protocol) is the standard protocol for streaming RTCM corrections over the internet.

### Protocol Overview

**Connection Flow:**
```http
GET /MOUNTPOINT HTTP/1.1
Host: caster.example.com
User-Agent: NTRIP frodobot/1.0
Ntrip-Version: Ntrip/2.0
Authorization: Basic base64(username:password)
Accept: */*
Connection: close

```

**Server Response:**
```http
HTTP/1.1 200 OK
Content-Type: gnss/data
```

Then the server streams RTCM3 binary data continuously.

**GGA Position Updates:**
Client periodically sends GGA sentences to inform the caster of current position:
```
$GNGGA,123519.00,3723.2475,N,12158.3416,W,4,13,1.00,9.6,M,0.0,M,1.0,0031*4E
```

### RTCM3 Messages

Common RTCM3 message types for RTK:

| Message | Description | Purpose |
|---------|-------------|---------|
| 1005 | Station coordinates XYZ (no antenna height) | Base station position |
| 1006 | Station coordinates XYZ (with antenna height) | Base station position |
| 1077 | GPS MSM7 | Full GPS observables |
| 1087 | GLONASS MSM7 | Full GLONASS observables |
| 1097 | Galileo MSM7 | Full Galileo observables |
| 1127 | BeiDou MSM7 | Full BeiDou observables |
| 1230 | GLONASS code-phase biases | Correction data |

---

## Configuration

### Configuration File

**Location**: `/data/rtk_config.json`

**Format:**
```json
{
  "enabled": true,
  "service": "geodnet",
  "host": "rtk.geodnet.com",
  "port": 2101,
  "mountpoint": "AUTO",
  "username": "your_email@example.com",
  "password": "your_password",
  "gga_interval_seconds": 10,
  "reconnect_interval_seconds": 30
}
```

**Fields:**
- `enabled` - Enable/disable NTRIP client
- `service` - Service identifier (for display only)
- `host` - NTRIP caster hostname
- `port` - NTRIP caster port (typically 2101)
- `mountpoint` - Base station mountpoint (use "AUTO" for automatic selection)
- `username` - NTRIP authentication username
- `password` - NTRIP authentication password
- `gga_interval_seconds` - How often to send position updates (5-30 seconds)
- `reconnect_interval_seconds` - Delay before reconnecting after disconnect (10-60 seconds)

### Managing Configuration

**Via API:**
```bash
# Get current configuration
curl http://192.168.4.1:3000/api/rtk-config

# Update configuration
curl -X POST http://192.168.4.1:3000/api/rtk-config \
  -H "Content-Type: application/json" \
  -d '{
    "enabled": true,
    "service": "geodnet",
    "host": "rtk.geodnet.com",
    "port": 2101,
    "mountpoint": "AUTO",
    "username": "your_email",
    "password": "your_password",
    "gga_interval_seconds": 10,
    "reconnect_interval_seconds": 30
  }'
```

**Via File:**
```bash
# Edit directly on device
adb shell "vi /data/rtk_config.json"

# Or push from local machine
cat rtk_config.json | adb shell "cat > /data/rtk_config.json"

# Restart server to apply changes
make restart
```

---

## Supported NTRIP Services

### 1. GeodNet (Recommended)

**Configuration:**
```json
{
  "enabled": true,
  "service": "geodnet",
  "host": "rtk.geodnet.com",
  "port": 2101,
  "mountpoint": "AUTO",
  "username": "your_email",
  "password": "your_password",
  "gga_interval_seconds": 10,
  "reconnect_interval_seconds": 30
}
```

**Details:**
- **Website**: https://geodnet.com
- **Cost**: $50-100/year subscription
- **Coverage**: Global network of base stations
- **Accuracy**: 1-2 cm horizontal, 2-3 cm vertical
- **Mountpoint "AUTO"**: Automatically selects nearest base station

**Advantages:**
- Global coverage
- High reliability
- Automatic base station selection
- Good for mobile applications
- Large base station network

**Disadvantages:**
- Requires paid subscription
- Account required

### 2. RTK2Go (Free)

**Configuration:**
```json
{
  "enabled": true,
  "service": "rtk2go",
  "host": "rtk2go.com",
  "port": 2101,
  "mountpoint": "YOUR_MOUNTPOINT",
  "username": "your_email",
  "password": "none",
  "gga_interval_seconds": 10,
  "reconnect_interval_seconds": 30
}
```

**Details:**
- **Website**: http://rtk2go.com
- **Cost**: FREE (donation-supported)
- **Coverage**: Global, community-driven
- **Registration**: Required for mountpoint access

**Finding Mountpoints:**
- Browse: http://rtk2go.com:2101 (web interface)
- Choose mountpoint near your location

**Advantages:**
- Free to use
- Large community
- Good coverage in populated areas

**Disadvantages:**
- Quality varies by region
- Must manually select mountpoint
- Some areas have limited coverage

### 3. Emlid Caster

**Configuration:**
```json
{
  "enabled": true,
  "service": "emlid",
  "host": "caster.emlid.com",
  "port": 2101,
  "mountpoint": "YOUR_MOUNTPOINT",
  "username": "your_username",
  "password": "your_password",
  "gga_interval_seconds": 10,
  "reconnect_interval_seconds": 30
}
```

**Details:**
- **Website**: https://emlid.com
- **Cost**: Free tier available (limited hours/month)
- **Coverage**: Global
- **Registration**: Required

**Advantages:**
- Free tier for testing
- Robotics-friendly
- Good documentation

**Disadvantages:**
- Limited free hours
- Must register account

### 4. Custom NTRIP Caster

Use any NTRIP caster by providing connection details:

```json
{
  "enabled": true,
  "service": "custom",
  "host": "your.ntrip.server",
  "port": 2101,
  "mountpoint": "MOUNT",
  "username": "user",
  "password": "pass",
  "gga_interval_seconds": 10,
  "reconnect_interval_seconds": 30
}
```

**Examples:**
- Government services (CORS networks)
- Private base stations
- Corporate NTRIP servers

---

## Integration Architecture

### Webserver with RTK Support (Current Implementation)

```
┌─────────────────────────────────────────────────────────────────┐
│              Webserver with Integrated RTK                       │
└─────────────────────────────────────────────────────────────────┘

                    ┌──────────────────────┐
                    │   NTRIP Caster       │
                    │  (GeodNet/RTK2Go)    │
                    └──────────┬───────────┘
                               │ TCP
                               │ RTCM3 Corrections
                               ▼
    ┌──────────────────────────────────────────────────────────┐
    │              webserver (Go Application)                  │
    │                                                           │
    │  ┌────────────────────────────────────────────────────┐  │
    │  │          GPS + NTRIP Handler                       │  │
    │  │                                                     │  │
    │  │  [GPS Reader Thread] (gps.go)                      │  │
    │  │   • Opens /dev/ttyS2 (read/write)                 │  │
    │  │   • Parses NMEA (GGA, RMC, GSV, etc.)             │  │
    │  │   • Extracts position, satellites, SNR            │  │
    │  │   • Calculates HPE from HDOP                       │  │
    │  │                                                     │  │
    │  │  [NTRIP Client Thread] (ntrip.go)                  │  │
    │  │   • Connects to NTRIP caster                       │  │
    │  │   • Sends GGA every 10 seconds                     │  │
    │  │   • Receives RTCM3 stream                          │  │
    │  │   • Parses messages 1005/1006                      │  │
    │  │   • Writes RTCM3 to /dev/ttyS2                     │  │
    │  │   • Calculates base station distance               │  │
    │  │                                                     │  │
    │  │  [Configuration API] (rtk_config.go)               │  │
    │  │   • GET/POST /api/rtk-config                       │  │
    │  │   • GET /api/rtk-status                            │  │
    │  │   • GET /api/rtk-presets                           │  │
    │  │   • Persists to /data/rtk_config.json             │  │
    │  └────────────┬───────────────────────────────────────┘  │
    └───────────────┼──────────────────────────────────────────┘
                    │ NMEA (read) + RTCM3 (write)
                    ▼
            ┌───────────────────┐
            │   /dev/ttyS2      │
            │  (Serial Port)    │
            └─────────┬─────────┘
                      │ NMEA (output) + RTCM3 (input)
                      ▼
            ┌───────────────────┐
            │  LC29HDA GPS      │
            │  • Receives RTCM3 │
            │  • Computes RTK   │
            │  • Outputs NMEA   │
            │  • RTK mode       │
            └───────────────────┘
                      │
                      ▼
            ┌───────────────────────────┐
            │   Dashboard (TypeScript)  │
            │  • RTK status indicator   │
            │  • Base station distance  │
            │  • Position accuracy      │
            │  • 3D visualization       │
            └───────────────────────────┘
```

**Benefits:**
- ✅ Full control over RTK configuration
- ✅ Use any NTRIP service (free or paid)
- ✅ Monitor RTK fix status in dashboard
- ✅ Switch services without restarting
- ✅ No dependency on proprietary binaries
- ✅ Web-based configuration UI
- ✅ Real-time status monitoring

---

## Monitoring RTK Status

### Via API

**Check RTK Connection Status:**
```bash
curl http://192.168.4.1:3000/api/rtk-status
```

**Response:**
```json
{
  "connected": true,
  "enabled": true,
  "host": "rtk.geodnet.com",
  "port": 2101,
  "mountpoint": "AUTO",
  "bytes_received": 1234567,
  "rtcm_message_rate": 3.2,
  "base_station_lat": 37.7749,
  "base_station_lon": -122.4194,
  "base_station_alt": 52.3,
  "base_station_dist": 12.4,
  "base_station_id": "1234",
  "base_station_found": true,
  "last_connected": "2025-10-11T12:34:56Z",
  "last_error": ""
}
```

**Check GPS Position and Fix Quality:**
```bash
curl http://192.168.4.1:3000/data
```

**Response (relevant fields):**
```json
{
  "latitude": 37.7749,
  "longitude": -122.4194,
  "altitude": 52.3,
  "satellites": 12,
  "fix_quality": 4,
  "hdop": 0.7,
  "hpe": 0.021,
  "gps_signal": 85.5,
  "avg_snr": 42.3
}
```

### Via Server Logs

**Watch logs in real-time:**
```bash
make tail
```

**Look for:**
```
NTRIP client started
Connecting to NTRIP caster: rtk.geodnet.com:2101/AUTO
Connected to NTRIP caster: rtk.geodnet.com:2101/AUTO
GGA sent to caster: $GNGGA,123519.00,3723.2475,N,12158.3416,W,1,13,1.00,9.6,M,0.0,M,,*4E
NTRIP: Received and injected 100 RTCM messages (3.2 msg/s)
Base station found! ID=1234, Location: 37.774900°N, -122.419400°W, Altitude: 52.3m, Distance: 12.4 km
```

### Via Dashboard

The web dashboard displays:
- **RTK Status Badge**: Green (RTK Fixed), Yellow (RTK Float), Orange (DGPS), Red (GPS), Gray (No Fix)
- **Position Accuracy**: HPE in mm/cm/m with smart unit conversion
- **Base Station Distance**: In kilometers
- **GPS Signal Strength**: 0-100% based on average SNR

---

## API Endpoints

### RTK Configuration

#### `GET /api/rtk-config`
Retrieve current RTK configuration.

**Response:**
```json
{
  "enabled": true,
  "service": "geodnet",
  "host": "rtk.geodnet.com",
  "port": 2101,
  "mountpoint": "AUTO",
  "username": "user@example.com",
  "password": "********",
  "gga_interval_seconds": 10,
  "reconnect_interval_seconds": 30
}
```

#### `POST /api/rtk-config`
Update RTK configuration and restart NTRIP client.

**Request:**
```json
{
  "enabled": true,
  "service": "rtk2go",
  "host": "rtk2go.com",
  "port": 2101,
  "mountpoint": "YourMount",
  "username": "user@example.com",
  "password": "none",
  "gga_interval_seconds": 10,
  "reconnect_interval_seconds": 30
}
```

**Response:**
```json
{
  "success": true,
  "config": {...}
}
```

#### `GET /api/rtk-status`
Get current NTRIP connection status and base station info.

See "Monitoring RTK Status" section for response format.

#### `GET /api/rtk-presets`
Get list of predefined service configurations.

**Response:**
```json
[
  {
    "name": "GeodNet",
    "notes": "Requires subscription - automatic base station selection",
    "config": {
      "host": "rtk.geodnet.com",
      "port": 2101,
      "mountpoint": "AUTO",
      ...
    }
  },
  {
    "name": "RTK2Go",
    "notes": "Free - requires registration and mountpoint selection",
    "config": {...}
  },
  ...
]
```

### GPS Data

#### `GET /data`
Returns current sensor data including GPS with RTK status.

**Relevant GPS Fields:**
- `fix_quality` - 0=Invalid, 1=GPS, 2=DGPS, 4=RTK Fixed, 5=RTK Float
- `hpe` - Horizontal Position Error in meters
- `gps_signal` - GPS signal strength 0-100%
- `satellites` - Number of satellites in use
- `hdop` - Horizontal Dilution of Precision

#### `WS /ws?hz=10`
Real-time WebSocket stream with GPS and RTK data.

---

## Future Enhancements

### Phase 1: Enhanced Monitoring

**Dashboard Improvements:**
1. **RTK Quality Chart**
   - Graph fix quality over time
   - Show RTK convergence process
   - Display time to fix

2. **Base Station Map**
   - Show rover and base station on map
   - Visualize baseline distance
   - Multiple base station support

3. **Satellite Skyplot**
   - Show satellite positions
   - Color-code by SNR
   - Identify weak satellites

**Effort**: 1-2 days
**Benefit**: Better insight into RTK performance

---

### Phase 2: Advanced Features

1. **Multi-Service Failover**
   - Automatically switch between services
   - Priority order: Primary → Secondary → Standard GPS
   - Health monitoring and automatic failback

2. **RTK Accuracy Logging**
   - Record fix quality over time
   - Generate accuracy reports
   - Export to CSV/JSON

3. **Base Station Mode**
   - Configure rover as NTRIP base station
   - Stream corrections to other rovers
   - Share local base station

4. **Assisted GNSS (A-GNSS)**
   - Download almanac/ephemeris data
   - Faster cold start times
   - Reduced TTFF (Time To First Fix)

5. **CORS Network Support**
   - Integrate with government CORS networks
   - Automatic mountpoint discovery
   - Regional service optimization

**Effort**: 1-2 weeks
**Benefit**: Production-grade RTK system

---

## Troubleshooting

### RTK Not Achieving Fix

**Symptoms:**
- GPS stays at fix quality 1 (standard GPS)
- No RTK Float or Fixed status
- Base station distance shows 0 or incorrect value

**Solutions:**

1. **Check NTRIP connection:**
   ```bash
   curl http://192.168.4.1:3000/api/rtk-status
   ```
   - Verify `connected: true`
   - Check `last_error` field for issues
   - Confirm `bytes_received` is increasing

2. **Verify credentials:**
   - Check username/password in configuration
   - Test credentials on service website
   - Verify mountpoint is correct for your region

3. **Check GPS position:**
   ```bash
   curl http://192.168.4.1:3000/data | jq '.fix_quality, .satellites'
   ```
   - Ensure GPS has valid position (fix_quality > 0)
   - Need 8+ satellites for RTK
   - NTRIP requires valid position to select base station

4. **Monitor RTCM injection:**
   ```bash
   make tail | grep -i ntrip
   ```
   - Should see "NTRIP: Received and injected X RTCM messages"
   - Typical rate: 1-5 messages/second
   - Check `rtcm_message_rate` in status

5. **Base station distance:**
   - RTK works best within 10-20 km of base station
   - Check `base_station_dist` in status
   - Use service with nearer base stations if > 30 km
   - Consider alternative service in your region

6. **GPS module configuration:**
   - LC29HDA should support RTK by default
   - Check antenna has clear sky view
   - Verify antenna connection

7. **Allow convergence time:**
   - RTK fix can take 30-60 seconds
   - First fix after power-on takes longer
   - Wait for "RTK float" before expecting "RTK fixed"

### NTRIP Connection Fails

**Symptoms:**
- `connected: false` in status
- `last_error` shows connection issues
- No RTCM messages received

**Solutions:**

1. **Test network connectivity:**
   ```bash
   adb shell "ping -c 3 rtk.geodnet.com"
   ```

2. **Verify firewall/NAT:**
   - NTRIP uses TCP port 2101
   - Check router allows outbound connections
   - Try from different network

3. **Test credentials manually:**
   ```bash
   # Test from development machine
   echo -ne "GET /AUTO HTTP/1.1\r\nHost: rtk.geodnet.com\r\nUser-Agent: Test\r\nAuthorization: Basic $(echo -n 'user:pass' | base64)\r\n\r\n" | nc rtk.geodnet.com 2101
   ```

4. **Check service status:**
   - Visit service website
   - Check for outages or maintenance
   - Verify account is active

### Serial Port Issues

**Error**: `Device or resource busy` when opening `/dev/ttyS2`

**Cause**: Another process is using the GPS serial port

**Solution:**
```bash
# Check what's using the port
adb shell "lsof /dev/ttyS2"

# Stop conflicting services
adb shell "killall frodobot.bin frodobot-uart"

# Restart webserver
make restart
```

### GPS Not Receiving Data

**Symptoms:**
- Latitude/longitude always 0
- No satellites
- fix_quality = 0

**Solutions:**

1. **Check GPS serial port:**
   ```bash
   adb shell "cat /dev/ttyS2"
   # Should see NMEA sentences like $GNGGA,...
   # Press Ctrl+C to exit
   ```

2. **Verify antenna connection:**
   - Check GPS antenna is connected
   - Move to area with clear view of sky
   - GPS needs 4+ satellites for position

3. **Check GPS power:**
   - Ensure GPS module has power
   - Look for GPS LED indicator
   - Try power cycle device

4. **Check for errors in logs:**
   ```bash
   make tail | grep -i gps
   ```

### Low RTCM Message Rate

**Symptoms:**
- `rtcm_message_rate` < 1.0 msg/s
- Slow convergence to RTK fix
- Intermittent RTK quality

**Solutions:**

1. **Check base station distance:**
   - Farther base = less frequent corrections
   - Try closer base station if available

2. **Network bandwidth:**
   - Verify stable internet connection
   - Check for packet loss
   - Try lower `gga_interval_seconds`

3. **Caster performance:**
   - Some free services have rate limits
   - Try commercial service for comparison

---

## References

### Documentation
- **LC29HDA Datasheet**: Available from Quectel
- **NMEA0183 Standard**: https://en.wikipedia.org/wiki/NMEA_0183
- **RTCM3 Specification**: RTCM SC-104 Standard
- **NTRIP Protocol**: https://igs.bkg.bund.de/ntrip/
- **go-gnss/rtcm Library**: https://github.com/go-gnss/rtcm

### NTRIP Services
- **GeodNet**: https://geodnet.com
- **RTK2Go**: http://rtk2go.com
- **Emlid Caster**: https://emlid.com

### Tools
- **SNIP NTRIP Caster** (Windows): Test NTRIP connections
- **RTKLIB**: Open-source RTK processing
- **u-center** (Windows): GPS configuration tool
- **gpsd**: Linux GPS daemon

### Code Libraries Used
- **github.com/go-gnss/rtcm/rtcm3**: RTCM3 message parsing
- **github.com/adrianmo/go-nmea**: NMEA sentence parsing
- **github.com/tarm/serial**: Serial port communication

---

## Summary

The Earth Rover Mini+ now has a fully functional RTK GPS system with:

✅ **Integrated NTRIP Client**
- Connects to any NTRIP caster
- Automatic reconnection
- Configurable via API or web UI

✅ **Multiple Service Support**
- GeodNet (commercial)
- RTK2Go (free)
- Emlid Caster
- Custom NTRIP casters

✅ **Real-time Monitoring**
- RTK fix status in dashboard
- Base station position and distance
- Position accuracy (HPE)
- Connection status and statistics

✅ **Configuration Management**
- JSON configuration file
- Service presets
- Hot-reload without restart

✅ **Production Ready**
- Automatic error recovery
- Comprehensive logging
- Thread-safe implementation
- Tested with multiple services

**Typical Performance:**
- RTK Fix Accuracy: ±2 cm horizontal
- Convergence Time: 30-60 seconds
- Base Station Distance: Best under 20 km
- RTCM Message Rate: 1-5 msg/s
- Update Rate: 1 Hz (GPS position)

This provides complete control over the RTK system while maintaining the quality and reliability of centimeter-level positioning.
