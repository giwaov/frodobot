#!/bin/sh
#
# Tailscale VPN control script
# Provides secure mesh networking for remote robot access
#

TAILSCALED_BIN="/data/apps/tailscaled"
TAILSCALE_BIN="/data/apps/tailscale"
PID_FILE="/data/tailscale/tailscaled.pid"
STATE_DIR="/data/tailscale"
SOCKET="${STATE_DIR}/tailscaled.sock"
LOG_FILE="/data/tailscale.log"

# Ensure state directory exists
mkdir -p "$STATE_DIR"

start_tailscaled() {
    if [ -f "$PID_FILE" ] && kill -0 $(cat "$PID_FILE") 2>/dev/null; then
        echo "tailscaled is already running (PID: $(cat "$PID_FILE"))"
        return 0
    fi

    echo "Starting tailscaled..."

    # Start tailscaled daemon in userspace mode
    # --state: persistent state directory
    # --socket: unix socket for tailscale CLI to connect
    # --tun=userspace-networking: required because kernel lacks CONFIG_TUN support
    # Note: Userspace mode has limitations - use Tailscale Serve for exposing services
    "$TAILSCALED_BIN" \
        --state="${STATE_DIR}/tailscaled.state" \
        --socket="$SOCKET" \
        --tun=userspace-networking \
        >> "$LOG_FILE" 2>&1 &

    DAEMON_PID=$!
    echo $DAEMON_PID > "$PID_FILE"

    # Wait for socket to be ready
    for i in 1 2 3 4 5; do
        if [ -S "$SOCKET" ]; then
            echo "tailscaled started successfully (PID: $DAEMON_PID)"
            echo "Socket: $SOCKET"
            return 0
        fi
        sleep 1
    done

    echo "ERROR: tailscaled failed to create socket"
    return 1
}

stop_tailscaled() {
    if [ ! -f "$PID_FILE" ]; then
        echo "tailscaled is not running"
        return 0
    fi

    PID=$(cat "$PID_FILE")
    echo "Stopping tailscaled (PID: $PID)..."

    kill $PID 2>/dev/null

    # Wait for process to die
    for i in 1 2 3 4 5; do
        if ! kill -0 $PID 2>/dev/null; then
            rm -f "$PID_FILE"
            echo "tailscaled stopped"
            return 0
        fi
        sleep 1
    done

    # Force kill if still running
    kill -9 $PID 2>/dev/null
    rm -f "$PID_FILE"
    echo "tailscaled force stopped"
}

status_tailscaled() {
    if [ -f "$PID_FILE" ] && kill -0 $(cat "$PID_FILE") 2>/dev/null; then
        PID=$(cat "$PID_FILE")
        echo "tailscaled is running (PID: $PID)"

        # Show Tailscale status if CLI is available
        if [ -x "$TAILSCALE_BIN" ] && [ -S "$SOCKET" ]; then
            echo ""
            "$TAILSCALE_BIN" --socket="$SOCKET" status
        fi
        return 0
    else
        echo "tailscaled is not running"
        return 1
    fi
}

up_tailscale() {
    if [ ! -S "$SOCKET" ]; then
        echo "ERROR: tailscaled is not running. Start it first with: $0 start"
        return 1
    fi

    # Check if authkey is provided
    if echo "$@" | grep -q "\-\-authkey"; then
        echo "Bringing Tailscale up with auth key..."
    else
        echo "Bringing Tailscale up..."
        echo "You may need to authenticate in your browser"
    fi

    # Bring up Tailscale with:
    # --accept-routes: accept subnet routes from other nodes
    # --ssh: enable Tailscale SSH
    # --authkey: authentication key for headless setup (optional)
    "$TAILSCALE_BIN" --socket="$SOCKET" up \
        --accept-routes \
        --ssh \
        "$@"
}

down_tailscale() {
    if [ ! -S "$SOCKET" ]; then
        echo "ERROR: tailscaled is not running"
        return 1
    fi

    echo "Bringing Tailscale down..."
    "$TAILSCALE_BIN" --socket="$SOCKET" down
}

logs_tailscale() {
    if [ -f "$LOG_FILE" ]; then
        tail -f "$LOG_FILE"
    else
        echo "No log file found at $LOG_FILE"
    fi
}

case "$1" in
    start)
        start_tailscaled
        ;;
    stop)
        stop_tailscaled
        ;;
    restart)
        stop_tailscaled
        sleep 2
        start_tailscaled
        ;;
    status)
        status_tailscaled
        ;;
    up)
        shift
        up_tailscale "$@"
        ;;
    down)
        down_tailscale
        ;;
    logs)
        logs_tailscale
        ;;
    *)
        echo "Usage: $0 {start|stop|restart|status|up|down|logs}"
        echo ""
        echo "Commands:"
        echo "  start   - Start tailscaled daemon"
        echo "  stop    - Stop tailscaled daemon"
        echo "  restart - Restart tailscaled daemon"
        echo "  status  - Show tailscaled and Tailscale network status"
        echo "  up      - Connect to Tailscale network (authenticates if needed)"
        echo "  down    - Disconnect from Tailscale network"
        echo "  logs    - Follow tailscaled logs"
        echo ""
        echo "Example workflow:"
        echo "  $0 start          # Start the daemon"
        echo "  $0 up             # Connect and authenticate"
        echo "  $0 status         # Check connection"
        exit 1
esac

exit $?
