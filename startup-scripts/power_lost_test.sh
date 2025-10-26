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
