# Communications & Network Configuration

This document describes the network configuration and communications setup for the Frodobot rover, including WiFi interfaces and the LTE modem.

## Network Interfaces

The device has 4 network interfaces:

### 1. wlan0 - WiFi Client Interface
- **Purpose**: Connects to external WiFi networks
- **Current IP**: 10.227.1.117 (example)
- **Status**: Active when connected
- **Configuration**: `/userdata/wpa_supplicant.conf`
- **Driver**: nl80211

### 2. p2p0 - WiFi Access Point (Hotspot)
- **Purpose**: Provides direct connection to rover
- **IP Address**: 192.168.11.1 (static)
- **SSID**: `frodobot_<device_id>` (auto-generated from `/userdata/device_id`)
- **Default Password**: `12345678`
- **DHCP Range**: 192.168.11.50 - 192.168.11.150
- **Configuration**: `/etc/hostapd.conf` (copied to `/tmp/hostapd.conf` at runtime)

### 3. wwan0 - LTE/Cellular Modem Interface
- **Purpose**: Cellular data connection
- **Hardware**: Quectel EG25-G modem
- **Status**: Interface exists but requires configuration to activate
- **Configuration**: `/userdata/lte.env` (must be created)

### 4. lo - Loopback
- **IP Address**: 127.0.0.1
- **Purpose**: Standard loopback interface

## WiFi Configuration

### WiFi Access Point (Hotspot) Setup

The rover broadcasts a WiFi access point for direct connection.

**Configuration File**: `/etc/hostapd.conf`

**Key Settings**:
```conf
interface=p2p0
driver=nl80211
hw_mode=g              # 2.4GHz
channel=5
auth_algs=1
wpa=2
wpa_key_mgmt=WPA-PSK
rsn_pairwise=CCMP
wpa_passphrase=12345678
ssid=frodobots_v6      # Overwritten by device_id
```

**Dynamic Configuration**:
- The SSID is dynamically set from `/userdata/device_id` at startup
- Format: `frodobot_<last_3_chars_of_device_id>`
- Example: Device ID `frodobot_fetojj` → SSID `frodobot_ojj`

**DHCP/DNS Service**: dnsmasq
- Configuration: `/etc/dnsmasq.conf`
- Listens on: 192.168.11.1
- DHCP range: 192.168.11.50 - 192.168.11.150
- DNS forwarding to: 8.8.8.8 (Google DNS)

**Init Script**: `/etc/init.d/S82hostapd`

**Startup Sequence**:
1. Copy `/etc/hostapd.conf` to `/tmp/hostapd.conf`
2. Read device ID and update SSID in config
3. Start hostapd in background
4. Configure p2p0 interface with static IP
5. Start dnsmasq for DHCP/DNS

### WiFi Client (Station Mode) Setup

The rover can connect to external WiFi networks as a client.

**Configuration File**: `/userdata/wpa_supplicant.conf`

**Format**:
```conf
ctrl_interface=/var/run/wpa_supplicant
update_config=1

network={
    ssid="YourNetworkName"
    psk="YourPassword"
}

# For open networks:
network={
    ssid="OpenNetwork"
    key_mgmt=NONE
}
```

**Init Script**: `/etc/init.d/S85wpa`

**DHCP Client**: udhcpc
- Init script: `/etc/init.d/S88udhcpc`
- Automatically obtains IP address via DHCP

**Changing WiFi Network**:

Method 1 - Via web interface:
1. Connect to rover's hotspot (frodobot_xxx)
2. Navigate to http://192.168.11.1
3. Enter SSID and password in web form

Method 2 - Manual configuration:
```bash
# Edit config file
adb shell
vi /userdata/wpa_supplicant.conf

# Restart wpa_supplicant
killall wpa_supplicant
wpa_supplicant -D nl80211 -i wlan0 -c /userdata/wpa_supplicant.conf -B

# Obtain IP address
udhcpc -i wlan0
```

## LTE Modem Configuration

### Hardware Details

**Modem**: Quectel EG25-G
- **Connection**: USB (high-speed)
- **Driver**: qmi_wwan_q
- **Mode**: RawIP mode
- **Serial Ports**:
  - `/dev/ttyUSB0` - AT command port (primary)
  - `/dev/ttyUSB1` - AT command port (auxiliary)
  - `/dev/ttyUSB2` - AT command port (debug)
  - `/dev/ttyUSB3` - AT command port (NMEA GPS)
- **QMI Control Device**: `/dev/cdc-wdm0`
- **Network Interface**: wwan0

**Kernel Messages**:
```
[   14.785339] option 1-1:1.0: GSM modem (1-port) converter detected
[   14.786205] usb 1-1: GSM modem (1-port) converter now attached to ttyUSB0
[   14.817261] qmi_wwan_q 1-1:1.4: cdc-wdm0: USB WDM device
[   14.817864] qmi_wwan_q 1-1:1.4: Quectel EG25-G work on RawIP mode
[   14.819615] qmi_wwan_q 1-1:1.4 wwan0: register 'qmi_wwan_q'...
```

### Software Configuration

**Management Tool**: `/usr/bin/quectel-CM` (Quectel Connection Manager v1.6.0.24)

**Init Script**: `/etc/init.d/S48quectel`
- Calls `/usr/bin/quectel.sh` to manage connection

**quectel.sh** (`/usr/bin/quectel.sh`):
```bash
#!/bin/sh

while true; do
  ARGS=$(cat /userdata/lte.env)
  /usr/bin/quectel-CM $ARGS
  sleep 5
done
```

### Enabling the LTE Modem

The LTE modem requires a configuration file that is currently missing:

**Configuration File**: `/userdata/lte.env`

This file should contain command-line arguments for `quectel-CM`.

**quectel-CM Usage**:
```
Usage: quectel-CM [options]
-s [apn [user password auth]]    Set APN credentials (auth: 1=PAP, 2=CHAP)
-p pincode                        Verify SIM card PIN if locked
-i interface                      Specify network interface
-4                                Setup IPv4 data call (default)
-6                                Setup IPv6 data call
-n pdn                            Specify PDN number (default 1)
-v                                Verbose mode for debugging
```

**Configuration Examples**:

Minimal (auto-detect APN):
```bash
adb shell "echo '' > /userdata/lte.env"
```

With APN only:
```bash
adb shell "echo '-s your_apn' > /userdata/lte.env"
```

With full credentials:
```bash
adb shell "echo '-s apn_name username password 1' > /userdata/lte.env"
```

With verbose logging:
```bash
adb shell "echo '-s your_apn -v' > /userdata/lte.env"
```

**Restart the LTE service**:
```bash
adb shell "/etc/init.d/S48quectel restart"
```

## Network Priority & Failover

### Network Manager

**Script**: `/usr/bin/net_manager.sh`
**Init Script**: `/etc/init.d/S96NetManeger`

This script implements automatic failover between WiFi and LTE:

```bash
#!/bin/sh

while true; do
    wwan0_ip=$(ifconfig wwan0 | grep "inet " | awk '{print $2}')

    if [ -n "$wwan0_ip" ]; then
        echo "wwan0 has IP ($wwan0_ip). Disabling wlan0..."
        ifconfig wlan0 down
    else
        echo "wwan0 does not have IP. Checking again in 120 seconds."
    fi

    sleep 120
done
```

**Behavior**:
- Checks every 120 seconds if wwan0 (LTE) has an IP address
- If LTE is active → disables wlan0 (WiFi client)
- If LTE is inactive → keeps wlan0 active
- WiFi AP (p2p0) remains active regardless

**Priority**: LTE > WiFi Client

The access point (p2p0) is always available for direct connection to the rover.

## Startup Sequence

Init scripts execute in numerical order at boot:

1. **S48quectel** - Start LTE modem manager (currently inactive due to missing config)
2. **S82hostapd** - Start WiFi access point on p2p0
3. **S85wpa** - Start WiFi client on wlan0
4. **S88udhcpc** - Start DHCP client for wlan0
5. **S96NetManeger** - Start network priority monitor

## Routing & DNS

### Default Routes

When WiFi is active:
```
Destination     Gateway         Genmask         Flags Iface
0.0.0.0         10.227.1.1      0.0.0.0         UG    wlan0
10.227.1.0      0.0.0.0         255.255.255.0   U     wlan0
192.168.11.0    0.0.0.0         255.255.255.0   U     p2p0
```

### DNS Configuration

**Resolver**: `/etc/resolv.conf`

Typical DNS servers:
- 8.8.8.8 (Google)
- 8.8.4.4 (Google)
- 223.5.5.5 (Alibaba)
- Gateway DNS (from DHCP)

## Diagnostic Commands

### Check Network Interfaces
```bash
adb shell "ifconfig"
```

### Check Running Network Services
```bash
adb shell "ps | grep -E 'hostapd|wpa_supplicant|dnsmasq|quectel'"
```

### Check Routing Table
```bash
adb shell "route -n"
```

### Check WiFi Connection Status
```bash
adb shell "wpa_cli status"
```

### Check LTE Modem Detection
```bash
adb shell "dmesg | grep -E 'usb|modem|qmi'"
```

### View Network Logs
```bash
adb shell "cat /data/webserver.log | grep -i network"
```

### Manual LTE Connection Test
```bash
adb shell
# Create config
echo "-s your_apn -v" > /userdata/lte.env

# Start connection (foreground for testing)
quectel-CM -s your_apn -v

# Check interface status
ifconfig wwan0
```

## Configuration Files Reference

| Purpose | Location | Writable |
|---------|----------|----------|
| WiFi AP config | `/etc/hostapd.conf` | No (ROM) |
| WiFi AP runtime | `/tmp/hostapd.conf` | Yes (tmpfs) |
| WiFi client config | `/userdata/wpa_supplicant.conf` | Yes |
| LTE modem config | `/userdata/lte.env` | Yes (must create) |
| Device ID | `/userdata/device_id` | Yes |
| DHCP/DNS config | `/etc/dnsmasq.conf` | No (ROM) |
| DHCP/DNS runtime | `/tmp/dnsmasq.conf` | Yes (tmpfs) |
| Init scripts | `/etc/init.d/S*` | No (ROM) |

## Security Considerations

### WiFi Access Point
- **Default password is weak**: Change from `12345678` to a stronger password in `/etc/hostapd.conf`
- **No client isolation**: All clients can see each other
- **Open management interface**: Web interface at 192.168.11.1 has no authentication

### WiFi Client
- **Plaintext password storage**: Passwords stored in `/userdata/wpa_supplicant.conf` are in plaintext (PSK hash would be better)
- **Persistent across reboots**: Stored in `/userdata` partition

### LTE Connection
- **No PIN protection**: SIM card PIN verification disabled by default
- **Credentials in plaintext**: APN credentials stored in `/userdata/lte.env`

## Troubleshooting

### WiFi Client Not Connecting

1. Check configuration:
```bash
adb shell "cat /userdata/wpa_supplicant.conf"
```

2. Check wpa_supplicant is running:
```bash
adb shell "ps | grep wpa_supplicant"
```

3. Restart WiFi:
```bash
adb shell "/etc/init.d/S85wpa restart"
adb shell "/etc/init.d/S88udhcpc restart"
```

4. Check logs:
```bash
adb shell "dmesg | grep wlan"
```

### Access Point Not Visible

1. Check hostapd is running:
```bash
adb shell "ps | grep hostapd"
```

2. Check p2p0 interface:
```bash
adb shell "ifconfig p2p0"
```

3. Restart AP:
```bash
adb shell "/etc/init.d/S82hostapd restart"
```

### LTE Modem Not Connecting

1. Verify hardware detection:
```bash
adb shell "dmesg | grep -i quectel"
adb shell "ls -l /dev/ttyUSB* /dev/cdc-wdm*"
```

2. Check config file exists:
```bash
adb shell "cat /userdata/lte.env"
```

3. Test connection manually:
```bash
adb shell
killall quectel.sh
quectel-CM -s your_apn -v
```

4. Check interface status:
```bash
adb shell "ifconfig wwan0"
```

## Future Improvements

### Potential Enhancements
1. **Secure web interface**: Add authentication to configuration portal
2. **WiFi password management**: Web interface for changing AP password
3. **Connection status API**: WebSocket or REST API for network status
4. **Automatic APN detection**: Database of carrier APNs
5. **VPN support**: OpenVPN or WireGuard for secure remote access
6. **Bandwidth monitoring**: Track data usage per interface
7. **Connection fallback logic**: More sophisticated failover (ping test, speed test)
8. **Multiple WiFi network profiles**: Priority-ordered list of networks
9. **mDNS/Bonjour**: Auto-discovery on local networks (frodobot.local)
10. **Network diagnostics endpoint**: Built-in ping, traceroute, speed test

## Related Files

- `webserver.go` - Web server that provides configuration interface on port 3000
- `websocket.go` - WebSocket handlers for real-time data streaming
- Documentation in earth-rover-mini wiki (Chinese): `earth-rover-mini/wiki/docs/zh/06-2-WIFI-模组入网.md`
