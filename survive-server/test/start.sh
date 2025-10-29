#!/bin/bash
set -e

echo "======================================"
echo "SURVIVE-SERVER TEST CONTAINER"
echo "======================================"
echo ""

# Start chrony NTP server
echo "[CHRONY] Starting NTP server..."
chronyd -d -x &
CHRONY_PID=$!
echo "[CHRONY] Started with PID $CHRONY_PID"
sleep 2

# Show chrony status
echo "[CHRONY] Status:"
chronyc tracking 2>/dev/null || echo "Chrony not fully initialized yet"
echo ""

# Show network info
echo "[NETWORK] Container IP address:"
hostname -I
echo ""

# Get server host from environment or use default
# With --network host on Linux, use localhost to access host services
SERVER_HOST=${SERVER_HOST:-localhost}
SERVER_PORT=${SERVER_PORT:-9000}

echo "[CLIENT] Will connect to $SERVER_HOST:$SERVER_PORT"
echo "[CLIENT] Waiting 5 seconds for server to be ready..."
sleep 5
echo ""

# Run test client
python3 /test/client.py "$SERVER_HOST" "$SERVER_PORT"
EXIT_CODE=$?

# Keep container running if requested
if [ "$KEEP_RUNNING" = "1" ]; then
    echo ""
    echo "[CONTAINER] Keeping container running (KEEP_RUNNING=1)..."
    echo "[CONTAINER] Press Ctrl+C to stop"
    tail -f /dev/null
fi

exit $EXIT_CODE
