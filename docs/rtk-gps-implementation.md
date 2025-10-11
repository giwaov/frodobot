# RTK GPS Implementation on Earth Rover Mini+

**Date**: October 11, 2025
**Device**: Earth Rover Mini+ (Frodobot)
**GPS Module**: Quectel LC29HDA

---

## Table of Contents

1. [Hardware Overview](#hardware-overview)
2. [Current RTK Implementation](#current-rtk-implementation)
3. [NTRIP Protocol](#ntrip-protocol)
4. [GeodNet Configuration](#geodnet-configuration)
5. [Alternative NTRIP Services](#alternative-ntrip-services)
6. [Integration Architecture](#integration-architecture)
7. [Monitoring RTK Status](#monitoring-rtk-status)
8. [Future Enhancements](#future-enhancements)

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
- `1` = GPS fix (SPS)
- `2` = DGPS fix
- `4` = RTK fixed
- `5` = RTK float
- `6` = Estimated (dead reckoning)

---

## Current RTK Implementation

### Software Architecture

The RTK functionality is implemented in the proprietary Frodobot system:

**Binary Components:**
1. **`/usr/bin/frodobot-uart`**
   - Manages GPS serial communication on `/dev/ttyS2`
   - Initializes LC29HDA module
   - Configures NMEA sentence output rates

2. **`/usr/bin/frodobot.bin`**
   - Main application binary
   - Contains NTRIP client implementation (`libntrip`)
   - Fetches RTK credentials from cloud API
   - Manages RTK corrections injection

**Startup Flow:**
```bash
/usr/bin/frodobot.sh
  ├─> /usr/bin/frodobot-uart /dev/ttyS2  # Initialize GPS
  └─> /usr/bin/frodobot.bin              # Main app with RTK
```

### RTK Workflow

```
┌─────────────────────────────────────────────────────────────────┐
│                        RTK Workflow                              │
└─────────────────────────────────────────────────────────────────┘

1. [Startup]
   └─> frodobot-uart opens /dev/ttyS2
   └─> Configures LC29HDA NMEA output

2. [Token Retrieval]
   └─> frodobot.bin calls Ec2x::RTKTokenGet()
   └─> HTTP GET: https://18.138.252.173/api/geodnet/token/
   └─> Returns: {host, port, mountpoint, username, password}

3. [NTRIP Connection]
   └─> NtripClient::Run() connects to rtk.geodnet.com:2101
   └─> Authenticates with credentials
   └─> Subscribes to mountpoint "AUTO"

4. [Position Sharing]
   └─> Parse GGA sentence from GPS (current position)
   └─> GGAFrameGenerate() creates formatted GGA
   └─> Send GGA to NTRIP caster (tells server our location)

5. [Correction Reception]
   └─> NTRIP caster sends RTCM3 corrections for nearest base
   └─> Corrections received via TCP stream

6. [Injection]
   └─> Write RTCM3 data to /dev/ttyS2
   └─> LC29HDA processes corrections

7. [RTK Solution]
   └─> GPS outputs RTK-corrected position in NMEA
   └─> GGA fix_quality = 4 (RTK fixed) or 5 (RTK float)
```

### Key Functions (Reverse Engineered)

From binary analysis of `/usr/bin/frodobot.bin`:

```cpp
// Initialize RTK with token credentials
lc29h::InitRTK(rtk_token* token);

// Finalize/cleanup RTK connection
lc29h::FinalRTK();

// NTRIP client operations
NtripClient::Run();                    // Start NTRIP client
NtripClient::Stop();                   // Stop NTRIP client
NtripClient::set_gga_buffer(string);   // Set GGA position string

// Utility functions
GGAFrameGenerate(lat, lon, alt, string*);  // Generate GGA sentence
BccCheckSumCompareForGGA(const char*);     // Validate GGA checksum
Base64Decode(string, string*);             // Decode base64 (for auth)
```

---

## NTRIP Protocol

**NTRIP** (Networked Transport of RTCM via Internet Protocol) is the standard protocol for streaming RTCM corrections over the internet.

### Protocol Overview

**Connection Flow:**
```http
GET /MOUNTPOINT HTTP/1.1
Host: caster.example.com
User-Agent: NTRIP Client
Authorization: Basic base64(username:password)
Ntrip-Version: Ntrip/2.0
Accept: */*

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
| 1005 | Station coordinates XYZ | Base station position |
| 1077 | GPS MSM7 | Full GPS observables |
| 1087 | GLONASS MSM7 | Full GLONASS observables |
| 1097 | Galileo MSM7 | Full Galileo observables |
| 1127 | BeiDou MSM7 | Full BeiDou observables |
| 1230 | GLONASS code-phase biases | Correction data |

---

## GeodNet Configuration

### Current Setup (from logs)

**Credentials:**
```json
{
  "host": "rtk.geodnet.com",
  "port": 2101,
  "mountpoint": "AUTO",
  "username": "frodobots",
  "password": "geodnet2025"
}
```

**Resolved IP**: `13.56.117.10`

**Token Refresh**: Every ~30 seconds

**Log Evidence:**
```
[20251011 17:55:15.714] [info] [ec2x.cc:318] RTK token {"host":"rtk.geodnet.com","port":2101,"mountpoint":"AUTO","username":"frodobots","password":"geodnet2025"}
[20251011 17:55:15.784] [info] [ec2x.cc:351] rtk ip 13.56.117.10 port 2101 mountpoint AUTO user frodobots passwd geodnet2025
[20251011 17:55:15.784] [info] [ec2x.cc:356] rtk token is valid.
```

### GeodNet Service Details

**Provider**: GeodNet (https://geodnet.com)
**Type**: Commercial NTRIP caster
**Coverage**: Global network of base stations
**Accuracy**: 1-2 cm horizontal, 2-3 cm vertical
**Cost**: Typically $50-100/month (Frodobots has enterprise account)
**Mountpoint "AUTO"**: Automatically selects nearest base station based on GGA position

**Advantages:**
- Global coverage
- High reliability
- Automatic base station selection
- Good for mobile applications

**Disadvantages:**
- Requires subscription
- Centrally managed (credentials from Frodobots API)
- No local configuration control

---

## Alternative NTRIP Services

### Free Services

#### 1. RTK2Go
- **Service**: `rtk2go.com:2101`
- **Cost**: FREE (donation-supported)
- **Coverage**: Global, community-driven
- **Registration**: Required for mountpoint access
- **Quality**: Varies by region
- **Best for**: Testing, hobby projects, areas with good community coverage

**Example Configuration:**
```json
{
  "host": "rtk2go.com",
  "port": 2101,
  "mountpoint": "MyMountpoint",
  "username": "user@email.com",
  "password": "none"
}
```

**Finding Mountpoints:**
- Browse: http://rtk2go.com:2101 (web interface)
- Sourcetable: `telnet rtk2go.com 2101` then send `GET / HTTP/1.0`

#### 2. Emlid Caster
- **Service**: `caster.emlid.com:2101`
- **Cost**: Free tier available
- **Coverage**: Global
- **Registration**: Required
- **Best for**: Robotics, drones, educational use

#### 3. Government Services (USA)

**NOAA CORS Network:**
- **Service**: Various state-level casters
- **Cost**: FREE
- **Coverage**: United States
- **Accuracy**: 1-3 cm

**Examples:**
- California CRTN: `crtn.dot.ca.gov:2101`
- Ohio ODOT: `rtk.dot.state.oh.us:2101`
- Florida FLAN: `rtk.fdot.gov:2101`

### Commercial Services

#### 1. Trimble VRS Now
- **Cost**: $1000+/year
- **Coverage**: Regional/Global
- **Accuracy**: Sub-centimeter
- **Features**: Virtual Reference Station, high reliability

#### 2. SwiftNav Skylark
- **Service**: `skylark.swiftnav.com`
- **Cost**: Subscription
- **Coverage**: Global
- **Type**: PPP-RTK (Precise Point Positioning)
- **Best for**: Wide-area mobile applications

#### 3. Point One Navigation
- **Service**: `polaris.pointonenav.com`
- **Cost**: Subscription
- **Coverage**: USA, Europe
- **Type**: OSR (Observed State Representation)
- **Best for**: Autonomous vehicles

---

## Integration Architecture

### Current System (Frodobot Binary)

```
┌─────────────────────────────────────────────────────────────────┐
│                         Current Architecture                     │
└─────────────────────────────────────────────────────────────────┘

                    ┌──────────────────────┐
                    │   Cloud API          │
                    │ (Frodobots Backend)  │
                    └──────────┬───────────┘
                               │ HTTPS
                               │ (RTK Credentials)
                               ▼
    ┌──────────────────────────────────────────────────────────┐
    │              frodobot.bin (Main Application)             │
    │  ┌────────────────────────────────────────────────────┐  │
    │  │            NTRIP Client (libntrip)                 │  │
    │  │  • Connects to GeodNet                             │  │
    │  │  • Sends GGA position                              │  │
    │  │  • Receives RTCM3 corrections                      │  │
    │  └────────────┬───────────────────────────────────────┘  │
    └───────────────┼──────────────────────────────────────────┘
                    │ Write RTCM3 to serial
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
            └───────────────────┘
```

### Your Webserver (Current State)

```
┌─────────────────────────────────────────────────────────────────┐
│                  Your Webserver Architecture                     │
└─────────────────────────────────────────────────────────────────┘

    ┌──────────────────────────────────────────────────────────┐
    │              webserver (Your Go Application)             │
    │  ┌────────────────────────────────────────────────────┐  │
    │  │            GPS Reader (gps.go)                     │  │
    │  │  • Opens /dev/ttyS2 (conflicts with frodobot!)    │  │
    │  │  • Reads NMEA sentences                            │  │
    │  │  • Parses GNGGA for position                       │  │
    │  │  • No RTK injection (read-only)                    │  │
    │  └────────────────────────────────────────────────────┘  │
    └──────────────────────────────────────────────────────────┘
                      │
                      ▼ Read-only
            ┌───────────────────┐
            │   /dev/ttyS2      │
            └─────────┬─────────┘
                      ▼
            ┌───────────────────┐
            │  LC29HDA GPS      │
            │  (Standard mode)  │
            └───────────────────┘
```

**Note**: Currently, your webserver and frodobot cannot run simultaneously because they both need exclusive access to `/dev/ttyS2`.

### Proposed Enhancement: Add NTRIP to Webserver

```
┌─────────────────────────────────────────────────────────────────┐
│            Enhanced Webserver with RTK Support                   │
└─────────────────────────────────────────────────────────────────┘

    ┌──────────────────────────────────────────────────────────┐
    │              webserver (Enhanced)                        │
    │                                                           │
    │  ┌────────────────────────────────────────────────────┐  │
    │  │          GPS + NTRIP Handler (NEW)                 │  │
    │  │                                                     │  │
    │  │  [GPS Reader Thread]                               │  │
    │  │   • Opens /dev/ttyS2 (read/write)                 │  │
    │  │   • Parses NMEA (GGA, RMC, GSV, etc.)             │  │
    │  │   • Extracts current position                      │  │
    │  │                                                     │  │
    │  │  [NTRIP Client Thread] (NEW)                       │  │
    │  │   • Connects to configurable NTRIP caster         │  │
    │  │   • Sends GGA every 5-10 seconds                   │  │
    │  │   • Receives RTCM3 stream                          │  │
    │  │   • Writes RTCM3 to /dev/ttyS2                     │  │
    │  │                                                     │  │
    │  │  [Configuration API] (NEW)                         │  │
    │  │   • GET/POST /api/rtk-config                       │  │
    │  │   • Persists to /data/rtk_config.json             │  │
    │  └────────────┬───────────────────────────────────────┘  │
    └───────────────┼──────────────────────────────────────────┘
                    │ NMEA (read) + RTCM3 (write)
                    ▼
            ┌───────────────────┐
            │   /dev/ttyS2      │
            └─────────┬─────────┘
                      ▼
            ┌───────────────────┐
            │  LC29HDA GPS      │
            │  • RTK mode       │
            └───────────────────┘
```

**Benefits:**
- Full control over RTK configuration
- Use any NTRIP service (free or paid)
- Monitor RTK fix status in dashboard
- Switch services without restarting
- No dependency on Frodobot binary

---

## Monitoring RTK Status

### View Current Logs

```bash
# View RTK token fetches
adb shell "grep -i 'RTK token' /var/log/frodobots.log | tail -20"

# View NTRIP connection status
adb shell "grep -i 'ntrip' /var/log/frodobots.log | tail -20"

# Monitor GPS output in real-time
adb shell "cat /dev/ttyS2"
```

### Check Fix Quality

**GGA Sentence Format:**
```
$GNGGA,HHMMSS.ss,LLLL.LL,N,YYYYY.YY,W,Q,NN,H.H,AAA.A,M,GGG.G,M,S.S,RRRR*CC

Q = Fix Quality:
  0 = Invalid
  1 = GPS fix (SPS)
  2 = DGPS fix
  4 = RTK fixed  ← Best accuracy (cm-level)
  5 = RTK float  ← Good accuracy (dm-level)
```

**Example RTK Fixed:**
```
$GNGGA,175515.00,3723.24750,N,12158.34162,W,4,13,1.00,9.6,M,0.0,M,1.0,0031*4E
                                              ^ Fix quality = 4 (RTK fixed)
```

### Parse NMEA in Your Webserver

Current implementation in `gps.go` already parses GGA:

```go
// Extract fix quality from GGA sentence
parts := strings.Split(sentence, ",")
if len(parts) > 6 {
    fixQuality, _ := strconv.Atoi(parts[6])
    // 4 = RTK fixed, 5 = RTK float
}
```

**Dashboard Enhancement:**
Add RTK fix indicator:
- Green: RTK Fixed (quality = 4)
- Yellow: RTK Float (quality = 5)
- Orange: DGPS (quality = 2)
- Red: Standard GPS (quality = 1)
- Gray: No fix (quality = 0)

---

## Future Enhancements

### Phase 1: RTK Status Monitoring (Easy)

**Add to existing webserver without NTRIP client:**

1. **Parse fix quality from GGA**
   - Already partially implemented in `gps.go`
   - Extract quality field from GGA sentence

2. **Dashboard UI indicator**
   - Add RTK status badge to dashboard
   - Color-coded: Green (RTK fixed), Yellow (RTK float), Orange (DGPS), Red (GPS)

3. **API endpoint**
   - `GET /api/gps-status` returns fix quality, satellite count, HDOP

**Effort**: 1-2 hours
**Benefit**: Visibility into RTK status while using Frodobot's NTRIP

---

### Phase 2: NTRIP Client Implementation (Moderate)

**Add full NTRIP client to webserver:**

1. **NTRIP Client in Go**
   - Connect to configurable NTRIP caster
   - Authenticate with credentials
   - Stream RTCM3 corrections

2. **GGA Generator**
   - Format current position as GGA sentence
   - Send to NTRIP caster every 5-10 seconds

3. **RTCM3 Injection**
   - Write received RTCM3 data to GPS serial port
   - Buffer and forward corrections

4. **Configuration API**
   - `GET/POST /api/rtk-config`
   - Store: host, port, mountpoint, username, password
   - Persist to `/data/rtk_config.json`

5. **Dashboard UI**
   - RTK configuration page
   - Select service (dropdown: GeodNet, RTK2Go, Custom)
   - Connection status monitor
   - Data rate indicators

**Effort**: 1-2 days
**Benefit**: Full RTK control, use any NTRIP service

**Go Libraries:**
- `github.com/adrianmo/go-nmea` - NMEA parser
- Custom NTRIP client (HTTP + streaming)
- `github.com/tarm/serial` - Already using for GPS

---

### Phase 3: Advanced Features (Complex)

1. **Base Station Mode**
   - Configure rover as NTRIP base station
   - Stream corrections to other rovers

2. **Multi-Service Failover**
   - Automatically switch between services
   - Fallback: GeodNet → RTK2Go → Standard GPS

3. **RTK Accuracy Logging**
   - Record fix quality over time
   - Generate accuracy reports

4. **Assisted GNSS (A-GNSS)**
   - Download almanac/ephemeris data
   - Faster cold start times

---

## Configuration Files

### Location

Configuration would be stored in:
```
/data/rtk_config.json
```

### Example Configuration

```json
{
  "enabled": true,
  "service": "rtk2go",
  "host": "rtk2go.com",
  "port": 2101,
  "mountpoint": "MyBaseName",
  "username": "user@example.com",
  "password": "none",
  "gga_interval_seconds": 10,
  "reconnect_interval_seconds": 30
}
```

### Presets

Could include service presets in webserver:

```json
{
  "presets": {
    "geodnet": {
      "host": "rtk.geodnet.com",
      "port": 2101,
      "mountpoint": "AUTO",
      "username": "",
      "password": "",
      "notes": "Requires subscription"
    },
    "rtk2go": {
      "host": "rtk2go.com",
      "port": 2101,
      "mountpoint": "",
      "username": "email@example.com",
      "password": "none",
      "notes": "Free - requires registration"
    },
    "emlid": {
      "host": "caster.emlid.com",
      "port": 2101,
      "mountpoint": "",
      "username": "",
      "password": "",
      "notes": "Free tier available"
    }
  }
}
```

---

## References

### Documentation
- **LC29HDA Datasheet**: Available from Quectel
- **NMEA0183 Standard**: https://en.wikipedia.org/wiki/NMEA_0183
- **RTCM3 Specification**: RTCM SC-104 Standard
- **NTRIP Protocol**: https://igs.bkg.bund.de/ntrip/

### Tools
- **SNIP NTRIP Caster** (Windows): Test NTRIP connections
- **RTKLIB**: Open-source RTK processing
- **u-center** (Windows): GPS configuration tool
- **gpsd**: Linux GPS daemon

### Code Examples
- **go-nmea**: https://github.com/adrianmo/go-nmea
- **NTRIP client examples**: Various GitHub repos
- **RTKLIB source**: https://github.com/tomojitakasu/RTKLIB

---

## Troubleshooting

### RTK Not Achieving Fix

**Check:**
1. **Base station distance**: Should be < 50km for best results
2. **Sky visibility**: Need clear view of 8+ satellites
3. **Correction data**: Verify RTCM3 is being received
4. **Mountpoint**: Check correct mountpoint for your location
5. **Convergence time**: Allow 30-60 seconds for RTK fix

**Commands:**
```bash
# Check if GPS is receiving data
adb shell "timeout 5 cat /dev/ttyS2"

# Check satellite count in GGA
adb shell "cat /dev/ttyS2 | grep GGA | head -10"

# Monitor frodobot RTK status
adb shell "tail -f /var/log/frodobots.log | grep -i rtk"
```

### Serial Port Conflicts

**Error**: `Device or resource busy` when opening `/dev/ttyS2`

**Cause**: Both webserver and frodobot trying to access GPS

**Solution**:
```bash
# Stop frodobot service
adb shell "killall frodobot.bin frodobot-uart"

# Or restart frodobot to release port
adb shell "/etc/init.d/S99frodobot restart"
```

### NTRIP Connection Issues

**Symptoms**: No RTK fix, connection timeouts

**Debug:**
1. Verify credentials are correct
2. Check network connectivity
3. Test with `telnet` or `curl`
4. Try different mountpoint

**Test NTRIP manually:**
```bash
# Test connection (from development machine)
echo -ne "GET /MOUNTPOINT HTTP/1.1\r\nHost: rtk2go.com\r\nUser-Agent: NTRIP Test\r\nAuthorization: Basic $(echo -n 'user:pass' | base64)\r\n\r\n" | nc rtk2go.com 2101
```

---

## Conclusion

The Earth Rover Mini+ has a capable RTK GPS system using the LC29HDA module and GeodNet corrections. The current implementation is tightly integrated with the proprietary Frodobot binary, fetching credentials from a cloud API.

**Current Limitations:**
- Centrally managed credentials
- Single NTRIP service (GeodNet)
- No local configuration control
- Cannot run alongside custom webserver

**Recommended Path Forward:**
1. **Short-term**: Add RTK status monitoring to dashboard
2. **Medium-term**: Implement NTRIP client in webserver
3. **Long-term**: Full RTK configuration UI with service selection

This would provide complete control over the RTK system while maintaining the quality and reliability of centimeter-level positioning.
