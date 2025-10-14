#!/bin/sh
# Frodo Camera Daemon Control Script
# Usage: camera-daemon-ctl.sh {start|stop|restart|status|logs}

CAMERA_BIN="/data/apps/camera-daemon"
PID_FILE="/data/apps/camera-daemon.pid"
LOG_FILE="/data/camera-daemon.log"

# GOP (Group of Pictures) configuration
# Lower GOP = lower latency but higher bandwidth
# Higher GOP = higher latency but lower bandwidth
# GOP=5  -> 0.17s latency, +40% bandwidth (ultra-low latency)
# GOP=15 -> 0.50s latency, +15% bandwidth (low latency)
# GOP=30 -> 1.00s latency, baseline (medium)
# GOP=50 -> 1.67s latency, -10% bandwidth (default, lowest bandwidth)
GOP=${GOP:-50}

# Default camera configuration
SENSOR_0_ARGS="-s 0 -W 1920 -H 1080 -w 720 -h 576 -f 30 -g $GOP -r 0"
SENSOR_1_ARGS="-s 1 -W 1920 -H 1080 -w 720 -h 576 -f 30 -g $GOP -r 0"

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

start_camera() {
    if is_running; then
        echo "Camera daemon is already running (PID: $(get_pid))"
        return 1
    fi

    echo "Starting camera daemon..."

    # Stop conflicting camera processes
    echo "Stopping conflicting camera services..."
    killall sample_demo_dual_camera 2>/dev/null || true
    killall camera-daemon 2>/dev/null || true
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

    # Clear old log file
    > "$LOG_FILE"

    # Start the camera daemon (detached from terminal)
    nohup "$CAMERA_BIN" $SENSOR_0_ARGS $SENSOR_1_ARGS >> "$LOG_FILE" 2>&1 </dev/null &

    # Save PID
    echo $! > "$PID_FILE"

    # Wait a moment and check if it started successfully
    sleep 3

    if is_running; then
        echo "Camera daemon started successfully (PID: $(get_pid))"
        echo "Log: $LOG_FILE"
        echo "RTSP streams:"
        echo "  Front Main: rtsp://$(hostname):554/live/0"
        echo "  Front Sub:  rtsp://$(hostname):554/live/1"
        echo "  Rear Main:  rtsp://$(hostname):554/live/2"
        echo "  Rear Sub:   rtsp://$(hostname):554/live/3"
        return 0
    else
        echo "Failed to start camera daemon. Check logs:"
        tail -20 "$LOG_FILE"
        rm -f "$PID_FILE"
        return 1
    fi
}

stop_camera() {
    if ! is_running; then
        echo "Camera daemon is not running"
        rm -f "$PID_FILE"
        return 0
    fi

    PID=$(get_pid)
    echo "Stopping camera daemon (PID: $PID)..."

    kill "$PID" 2>/dev/null

    # Wait up to 5 seconds for graceful shutdown
    for i in 1 2 3 4 5; do
        if ! is_running; then
            echo "Camera daemon stopped"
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
        echo "Camera daemon stopped"
        rm -f "$PID_FILE"
        return 0
    else
        echo "Failed to stop camera daemon"
        return 1
    fi
}

status_camera() {
    if is_running; then
        PID=$(get_pid)
        echo "Camera daemon is running (PID: $PID)"
        echo "Configuration: GOP=$GOP (keyframe every $(awk "BEGIN {printf \"%.2f\", $GOP/30}")s @ 30fps)"

        # Check if RTSP port 554 is listening
        if netstat -tln 2>/dev/null | grep ':554 ' > /dev/null; then
            echo "RTSP server listening on port 554"
        else
            echo "Warning: RTSP port 554 not listening"
        fi

        # Show recent log entries
        echo ""
        echo "Recent log entries:"
        tail -5 "$LOG_FILE" 2>/dev/null || echo "No logs available"

        return 0
    else
        echo "Camera daemon is not running"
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
        start_camera
        ;;
    stop)
        stop_camera
        ;;
    restart)
        stop_camera
        sleep 2
        start_camera
        ;;
    status)
        status_camera
        ;;
    logs)
        show_logs
        ;;
    *)
        echo "Usage: $0 {start|stop|restart|status|logs}"
        echo ""
        echo "Commands:"
        echo "  start    - Start camera daemon"
        echo "  stop     - Stop camera daemon"
        echo "  restart  - Restart camera daemon"
        echo "  status   - Check if camera daemon is running"
        echo "  logs     - Follow log file (Ctrl+C to exit)"
        echo ""
        echo "Examples:"
        echo "  $0 start              - Start camera daemon with default GOP (50)"
        echo "  GOP=15 $0 restart     - Restart with low latency (GOP=15)"
        echo "  GOP=5 $0 restart      - Restart with ultra-low latency (GOP=5)"
        echo "  $0 status             - Check status"
        echo "  $0 logs               - View logs"
        echo ""
        echo "GOP Settings:"
        echo "  GOP=5  -> 0.17s latency (ultra-low, +40% bandwidth)"
        echo "  GOP=15 -> 0.50s latency (low, +15% bandwidth)"
        echo "  GOP=30 -> 1.00s latency (medium)"
        echo "  GOP=50 -> 1.67s latency (default, lowest bandwidth)"
        exit 1
        ;;
esac

exit $?
