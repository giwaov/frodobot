#!/bin/sh
#
# Chrony NTP server control script
# Provides GPS-synchronized time server for network clients
#

CHRONYD_BIN="/data/apps/chronyd"
CHRONYC_BIN="/data/apps/chronyc"
CONFIG_FILE="/data/config/chrony.conf"
PID_FILE="/data/chrony/chronyd.pid"
STATE_DIR="/data/chrony"
LOG_FILE="/data/chrony.log"

# Ensure state directory exists
mkdir -p "$STATE_DIR"

start_chronyd() {
    # Check if already running by process name (more reliable than PID file)
    EXISTING_PID=$(ps | grep '/data/apps/chronyd' | grep -v grep | awk '{print $1}' | head -1)

    if [ -n "$EXISTING_PID" ]; then
        echo "chronyd is already running (PID: $EXISTING_PID)"
        # Update PID file to match reality
        echo $EXISTING_PID > "$PID_FILE"
        return 0
    fi

    # Clean up stale PID file if process isn't running
    if [ -f "$PID_FILE" ]; then
        OLD_PID=$(cat "$PID_FILE")
        if ! kill -0 $OLD_PID 2>/dev/null; then
            echo "Removing stale PID file (PID $OLD_PID no longer exists)"
            rm -f "$PID_FILE"
        fi
    fi

    # Check if config exists
    if [ ! -f "$CONFIG_FILE" ]; then
        echo "ERROR: Config file not found at $CONFIG_FILE"
        return 1
    fi

    echo "Starting chronyd NTP server..."

    # Start chronyd daemon
    # -f: config file
    # -U: don't check for root (embedded system)
    # Note: chronyd daemonizes itself by default, no need for & operator
    "$CHRONYD_BIN" -U -f "$CONFIG_FILE" >> "$LOG_FILE" 2>&1

    # Wait for daemon to initialize and daemonize
    sleep 2

    # Find the actual chronyd PID (chronyd daemonizes, so we need to find it)
    DAEMON_PID=$(ps | grep '/data/apps/chronyd' | grep -v grep | awk '{print $1}' | head -1)

    if [ -n "$DAEMON_PID" ]; then
        echo $DAEMON_PID > "$PID_FILE"
        echo "chronyd started successfully (PID: $DAEMON_PID)"
        echo "NTP server listening on UDP :123"
        echo ""
        echo "GPS reference clock: SHM unit 0"
        echo "Log file: $LOG_FILE"
        return 0
    else
        echo "ERROR: chronyd failed to start"
        echo ""
        echo "Recent log entries:"
        tail -20 "$LOG_FILE" 2>/dev/null || echo "No log file available"
        rm -f "$PID_FILE"
        return 1
    fi
}

stop_chronyd() {
    if [ ! -f "$PID_FILE" ]; then
        echo "chronyd is not running"
        return 0
    fi

    PID=$(cat "$PID_FILE")
    echo "Stopping chronyd NTP server (PID: $PID)..."

    kill $PID 2>/dev/null

    # Wait for process to die
    for i in 1 2 3 4 5; do
        if ! kill -0 $PID 2>/dev/null; then
            rm -f "$PID_FILE"
            echo "chronyd stopped"
            return 0
        fi
        sleep 1
    done

    # Force kill if still running
    kill -9 $PID 2>/dev/null
    rm -f "$PID_FILE"
    echo "chronyd force stopped"
}

status_chronyd() {
    # Check if running by process name (more reliable than PID file)
    RUNNING_PID=$(ps | grep '/data/apps/chronyd' | grep -v grep | awk '{print $1}' | head -1)

    if [ -n "$RUNNING_PID" ]; then
        echo "chronyd is running (PID: $RUNNING_PID)"

        # Update PID file if it's wrong or missing
        if [ ! -f "$PID_FILE" ] || [ "$(cat "$PID_FILE")" != "$RUNNING_PID" ]; then
            echo "Updating PID file to match running process"
            echo $RUNNING_PID > "$PID_FILE"
        fi

        # Show status via chronyc
        if [ -x "$CHRONYC_BIN" ]; then
            echo ""
            echo "=== NTP Server Tracking ==="
            "$CHRONYC_BIN" tracking 2>/dev/null || echo "Tracking data unavailable"

            echo ""
            echo "=== Time Sources (GPS Reference Clock) ==="
            "$CHRONYC_BIN" sources 2>/dev/null || echo "Sources unavailable"

            echo ""
            echo "=== Connected NTP Clients ==="
            "$CHRONYC_BIN" clients 2>/dev/null || echo "No clients connected yet"
        fi
        return 0
    else
        echo "chronyd is not running"
        # Clean up stale PID file
        rm -f "$PID_FILE"
        return 1
    fi
}

sources_chronyd() {
    if [ ! -x "$CHRONYC_BIN" ]; then
        echo "ERROR: chronyc not found at $CHRONYC_BIN"
        return 1
    fi

    echo "=== Time Sources ==="
    "$CHRONYC_BIN" sources -v 2>/dev/null
    if [ $? -ne 0 ]; then
        echo "ERROR: Failed to query sources"
        echo "Is chronyd running? Check: $0 status"
        return 1
    fi
}

sourcestats_chronyd() {
    if [ ! -x "$CHRONYC_BIN" ]; then
        echo "ERROR: chronyc not found at $CHRONYC_BIN"
        return 1
    fi

    echo "=== Source Statistics ==="
    "$CHRONYC_BIN" sourcestats 2>/dev/null
    if [ $? -ne 0 ]; then
        echo "ERROR: Failed to query source statistics"
        echo "Is chronyd running? Check: $0 status"
        return 1
    fi
}

clients_chronyd() {
    if [ ! -x "$CHRONYC_BIN" ]; then
        echo "ERROR: chronyc not found at $CHRONYC_BIN"
        return 1
    fi

    echo "=== Connected NTP Clients ==="
    "$CHRONYC_BIN" clients 2>/dev/null
    if [ $? -ne 0 ]; then
        echo "ERROR: Failed to query clients"
        echo "Is chronyd running? Check: $0 status"
        return 1
    fi
}

logs_chronyd() {
    if [ -f "$LOG_FILE" ]; then
        tail -f "$LOG_FILE"
    else
        echo "No log file found at $LOG_FILE"
        return 1
    fi
}

case "$1" in
    start)
        start_chronyd
        ;;
    stop)
        stop_chronyd
        ;;
    restart)
        stop_chronyd
        sleep 2
        start_chronyd
        ;;
    status)
        status_chronyd
        ;;
    sources)
        sources_chronyd
        ;;
    sourcestats)
        sourcestats_chronyd
        ;;
    clients)
        clients_chronyd
        ;;
    logs)
        logs_chronyd
        ;;
    *)
        echo "Usage: $0 {start|stop|restart|status|sources|sourcestats|clients|logs}"
        echo ""
        echo "Commands:"
        echo "  start       - Start chronyd NTP server"
        echo "  stop        - Stop chronyd NTP server"
        echo "  restart     - Restart chronyd NTP server"
        echo "  status      - Show NTP server status and GPS sync"
        echo "  sources     - Show time sources (GPS reference clock)"
        echo "  sourcestats - Show source statistics and accuracy"
        echo "  clients     - Show connected NTP clients"
        echo "  logs        - Follow chronyd logs (Ctrl+C to exit)"
        echo ""
        echo "Examples:"
        echo "  $0 start      # Start GPS-synchronized NTP server"
        echo "  $0 status     # Check GPS sync status and server health"
        echo "  $0 clients    # See which devices are syncing time"
        echo "  $0 sources    # Verify GPS reference clock is working"
        echo ""
        echo "Client configuration:"
        echo "  Linux/Mac:  server 192.168.11.1 iburst prefer"
        echo "  Windows:    w32tm /config /manualpeerlist:192.168.11.1"
        exit 1
        ;;
esac

exit $?
