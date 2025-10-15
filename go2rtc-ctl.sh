#!/bin/sh
# go2rtc WebRTC Streaming Control Script
# Usage: go2rtc-ctl.sh {start|stop|restart|status|logs}

GO2RTC_BIN="/data/apps/go2rtc"
GO2RTC_CONFIG="/data/apps/go2rtc.yaml"
PID_FILE="/data/apps/go2rtc.pid"
LOG_FILE="/data/go2rtc.log"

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

start_go2rtc() {
    if is_running; then
        echo "go2rtc is already running (PID: $(get_pid))"
        return 1
    fi

    echo "Starting go2rtc..."

    # Check if config file exists
    if [ ! -f "$GO2RTC_CONFIG" ]; then
        echo "Error: Config file not found: $GO2RTC_CONFIG"
        return 1
    fi

    # Stop any existing go2rtc processes
    killall go2rtc 2>/dev/null || true
    sleep 1

    # Check log file size and rotate if > 10MB
    if [ -f "$LOG_FILE" ]; then
        LOG_SIZE=$(wc -c < "$LOG_FILE" 2>/dev/null || echo 0)
        MAX_SIZE=$((10 * 1024 * 1024))  # 10 MB in bytes

        if [ "$LOG_SIZE" -gt "$MAX_SIZE" ]; then
            echo "Log file exceeds 10MB, rotating..."
            # Keep last 1000 lines
            tail -1000 "$LOG_FILE" > "${LOG_FILE}.tmp"
            mv "${LOG_FILE}.tmp" "$LOG_FILE"
        fi
    fi

    # Start go2rtc (detached from terminal)
    nohup "$GO2RTC_BIN" -c "$GO2RTC_CONFIG" >> "$LOG_FILE" 2>&1 </dev/null &

    # Save PID
    echo $! > "$PID_FILE"

    # Wait a moment and check if it started successfully
    sleep 2

    if is_running; then
        echo "go2rtc started successfully (PID: $(get_pid))"
        echo "Log: $LOG_FILE"
        echo "WebUI: http://$(hostname):1984"
        echo "WebRTC streams:"
        echo "  Front HD: http://$(hostname):1984/stream.html?src=front-hd"
        echo "  Front SD: http://$(hostname):1984/stream.html?src=front-sd"
        echo "  Rear HD:  http://$(hostname):1984/stream.html?src=rear-hd"
        echo "  Rear SD:  http://$(hostname):1984/stream.html?src=rear-sd"
        return 0
    else
        echo "Failed to start go2rtc. Check logs:"
        tail -20 "$LOG_FILE"
        rm -f "$PID_FILE"
        return 1
    fi
}

stop_go2rtc() {
    if ! is_running; then
        echo "go2rtc is not running"
        rm -f "$PID_FILE"
        return 0
    fi

    PID=$(get_pid)
    echo "Stopping go2rtc (PID: $PID)..."

    kill "$PID" 2>/dev/null

    # Wait up to 5 seconds for graceful shutdown
    for i in 1 2 3 4 5; do
        if ! is_running; then
            echo "go2rtc stopped"
            rm -f "$PID_FILE"
            return 0
        fi
        sleep 1
    done

    # Force kill if still running
    echo "Forcing shutdown..."
    kill -9 "$PID" 2>/dev/null
    sleep 1

    if ! is_running; then
        echo "go2rtc stopped"
        rm -f "$PID_FILE"
        return 0
    else
        echo "Failed to stop go2rtc"
        return 1
    fi
}

status_go2rtc() {
    if is_running; then
        PID=$(get_pid)
        echo "go2rtc is running (PID: $PID)"

        # Check if HTTP API port 1984 is listening
        if netstat -tln 2>/dev/null | grep ':1984 ' > /dev/null; then
            echo "HTTP API listening on port 1984"
        else
            echo "Warning: HTTP API port 1984 not listening"
        fi

        # Check if WebRTC port 8555 is listening
        if netstat -tln 2>/dev/null | grep ':8555 ' > /dev/null; then
            echo "WebRTC listening on port 8555"
        else
            echo "Warning: WebRTC port 8555 not listening"
        fi

        # Show recent log entries
        echo ""
        echo "Recent log entries:"
        tail -5 "$LOG_FILE" 2>/dev/null || echo "No logs available"

        return 0
    else
        echo "go2rtc is not running"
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
        start_go2rtc
        ;;
    stop)
        stop_go2rtc
        ;;
    restart)
        stop_go2rtc
        sleep 2
        start_go2rtc
        ;;
    status)
        status_go2rtc
        ;;
    logs)
        show_logs
        ;;
    *)
        echo "Usage: $0 {start|stop|restart|status|logs}"
        echo ""
        echo "Commands:"
        echo "  start    - Start go2rtc WebRTC streaming server"
        echo "  stop     - Stop go2rtc"
        echo "  restart  - Restart go2rtc"
        echo "  status   - Check if go2rtc is running"
        echo "  logs     - Follow log file (Ctrl+C to exit)"
        echo ""
        echo "Examples:"
        echo "  $0 start    - Start go2rtc"
        echo "  $0 status   - Check status"
        echo "  $0 logs     - View logs"
        echo ""
        echo "WebUI: http://<device-ip>:1984"
        exit 1
        ;;
esac

exit $?
