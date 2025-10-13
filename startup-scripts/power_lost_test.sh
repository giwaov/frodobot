#!/bin/sh
# Custom startup script - runs at boot via S99_auto_reboot

echo "=== Custom Startup ==="

# Load configuration
CONFIG_FILE="/data/config/server-mode.conf"
if [ -f "$CONFIG_FILE" ]; then
    . "$CONFIG_FILE"
else
    MODE="frodobot"
fi

echo "Server mode: $MODE"

if [ "$MODE" = "direct" ]; then
    echo "Starting in DIRECT mode - using webserver-ctl.sh..."
    
    # Use the control script which handles everything properly:
    # - Stops frodobot services
    # - Disables network manager
    # - Rotates logs
    # - Manages PID file
    /data/apps/webserver-ctl.sh start
    
else
    echo "Starting in FRODOBOT mode - original services running"
    # Frodobot services already started by init scripts
fi

echo "=== Startup Complete ==="
