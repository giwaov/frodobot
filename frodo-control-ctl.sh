#!/bin/sh
# Frodobot FRC Control Process Control Script
# Usage: frodo-control-ctl.sh {start|stop|restart|status|logs}

CONTROL_BIN="/data/apps/frodo-control"
PID_FILE="/data/apps/frodo-control.pid"
LOG_FILE="/data/frodo-control.log"
WEBSERVER_HOST="127.0.0.1"  # Use IP instead of localhost for uClibc compatibility
WEBSERVER_PORT="3000"

get_pid() {
    if [ -f "$PID_FILE" ]; then
        cat "$PID_FILE"
    fi
}

is_running() {
    PID=$(get_pid)
    if [ -n "$PID" ]; then
        if ps | grep -v grep | grep "^ *$PID " > /dev/null; then
            return 0
        else
            # PID file exists but process is dead
            rm -f "$PID_FILE"
            return 1
        fi
    fi
    return 1
}

start_control() {
    if is_running; then
        echo "Frodo control is already running (PID: $(get_pid))"
        return 1
    fi

    echo "Starting frodo control process..."

    # Check if webserver is running
    if ! curl -s http://$WEBSERVER_HOST:$WEBSERVER_PORT/api/status > /dev/null 2>&1; then
        echo "Warning: Webserver does not appear to be running"
        echo "  Start webserver first: /data/apps/webserver-ctl.sh start"
    fi

    # Check log file size and rotate if > 10MB
    if [ -f "$LOG_FILE" ]; then
        LOG_SIZE=$(wc -c < "$LOG_FILE" 2>/dev/null || echo 0)
        MAX_SIZE=$((10 * 1024 * 1024))

        if [ "$LOG_SIZE" -gt "$MAX_SIZE" ]; then
            echo "Log file exceeds 10MB, rotating..."
            tail -1000 "$LOG_FILE" > "${LOG_FILE}.tmp"
            mv "${LOG_FILE}.tmp" "$LOG_FILE"
        fi
    fi

    # Clear old log
    > "$LOG_FILE"

    # Start control process (detached from terminal)
    nohup "$CONTROL_BIN" "$WEBSERVER_HOST" "$WEBSERVER_PORT" >> "$LOG_FILE" 2>&1 </dev/null &

    # Save PID
    echo $! > "$PID_FILE"

    # Wait and check if started successfully
    sleep 2

    if is_running; then
        echo "Frodo control started successfully (PID: $(get_pid))"
        echo "Log: $LOG_FILE"
        return 0
    else
        echo "Failed to start frodo control. Check logs:"
        tail -20 "$LOG_FILE"
        rm -f "$PID_FILE"
        return 1
    fi
}

stop_control() {
    if ! is_running; then
        echo "Frodo control is not running"
        rm -f "$PID_FILE"
        return 0
    fi

    echo "Stopping frodo control..."
    PID=$(get_pid)

    # Send SIGTERM for graceful shutdown
    kill -TERM "$PID" 2>/dev/null

    # Wait up to 5 seconds for graceful shutdown
    for i in 1 2 3 4 5; do
        if ! is_running; then
            echo "Frodo control stopped"
            rm -f "$PID_FILE"
            return 0
        fi
        sleep 1
    done

    # Force kill if still running
    if is_running; then
        echo "Forcing shutdown..."
        kill -9 "$PID" 2>/dev/null
        sleep 1
    fi

    if ! is_running; then
        echo "Frodo control stopped"
        rm -f "$PID_FILE"
        return 0
    else
        echo "Failed to stop frodo control"
        return 1
    fi
}

status_control() {
    if is_running; then
        PID=$(get_pid)
        echo "Frodo control is running (PID: $PID)"

        # Show recent log entries
        echo ""
        echo "Recent log entries:"
        tail -10 "$LOG_FILE" 2>/dev/null || echo "No logs available"

        return 0
    else
        echo "Frodo control is not running"
        return 1
    fi
}

show_logs() {
    if [ -f "$LOG_FILE" ]; then
        tail -f "$LOG_FILE"
    else
        echo "No log file found at $LOG_FILE"
        return 1
    fi
}

# Main command handling
case "$1" in
    start)
        start_control
        ;;
    stop)
        stop_control
        ;;
    restart)
        stop_control
        sleep 1
        start_control
        ;;
    status)
        status_control
        ;;
    logs)
        show_logs
        ;;
    *)
        echo "Usage: $0 {start|stop|restart|status|logs}"
        echo ""
        echo "Commands:"
        echo "  start    - Start frodo control process"
        echo "  stop     - Stop frodo control process"
        echo "  restart  - Restart frodo control process"
        echo "  status   - Check status of frodo control"
        echo "  logs     - Follow log file (Ctrl+C to exit)"
        echo ""
        echo "Log file: $LOG_FILE"
        exit 1
        ;;
esac

exit $?
