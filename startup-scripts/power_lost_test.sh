#!/bin/sh
# Custom startup script - runs at boot via S99_auto_reboot

echo "=== Custom Startup ==="

# IMMEDIATELY kill network manager to prevent it from disabling wlan0
# This must happen FIRST, before anything else
echo "Killing network manager IMMEDIATELY to preserve wlan0..."
killall net_manager.sh 2>/dev/null || true
/etc/init.d/S96NetManeger stop 2>/dev/null || true

# Double-check it's dead
sleep 1
killall -9 net_manager.sh 2>/dev/null || true

# Ensure wlan0 stays up
ifconfig wlan0 up 2>/dev/null || true

echo "Network manager disabled - all interfaces will stay up"

# Kill chisel tunnel (replaced by Tailscale)
echo "Disabling chisel tunnel..."
killall chisel.sh chisel 2>/dev/null || true

# CRITICAL: Kill frodobot services to prevent serial port conflicts
# The frodobot.sh script has a "while true" restart loop, so we must kill it
echo "Stopping frodobot services to free /dev/ttyS0..."
killall -9 frodobot.sh frodobot.bin frodobot-uart 2>/dev/null || true

# Brief verification with one retry (fast - only 1 second total)
sleep 0.5
if ps | grep -E 'frodobot\.(sh|bin)|frodobot-uart' | grep -v grep > /dev/null 2>&1; then
    echo "Frodobot respawned - killing again..."
    killall -9 frodobot.sh frodobot.bin frodobot-uart 2>/dev/null || true
    sleep 0.5
fi

# Fix system time (device clock resets to 2021 on boot, breaking SSL)
# Set to a valid time for certificate verification
echo "Setting system time..."
date -s "2026-01-01 00:00:00" >/dev/null 2>&1 || true

# Start Tailscale VPN for remote access
echo "Starting Tailscale VPN..."
if [ -x /data/apps/tailscale-ctl.sh ]; then
    /data/apps/tailscale-ctl.sh start >/dev/null 2>&1

    # Wait for daemon to start
    sleep 3

    # Authenticate and bring up the connection
    # Note: Uses reusable auth key configured in Tailscale admin console
    /data/apps/tailscale-ctl.sh up --authkey=tskey-auth-kMWHFdgTWw11CNTRL-JN9eZYBcA8E49J8c4PmY8EWiFP3Lqn26E >/dev/null 2>&1 &

    echo "Tailscale started"
else
    echo "Tailscale not installed, skipping..."
fi

# Load configuration
CONFIG_FILE="/data/config/server-mode.conf"
if [ -f "$CONFIG_FILE" ]; then
    . "$CONFIG_FILE"
else
    MODE="frodobot"
fi

echo "Server mode: $MODE"

if [ "$MODE" = "direct" ]; then
    echo "Starting in DIRECT mode - using webserver-ctl.sh with monitoring..."

    # Use the control script which handles everything properly:
    # - Stops frodobot services
    # - Disables network manager (redundant but safe)
    # - Rotates logs
    # - Manages PID file
    # - Monitors services and auto-restarts on crash
    /data/apps/webserver-ctl.sh start --monitor &

else
    echo "Starting in FRODOBOT mode - original services running"
    # Frodobot services already started by init scripts
fi

echo "=== Startup Complete ==="
