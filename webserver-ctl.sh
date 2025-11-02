#!/bin/sh
# Frodobot Web Server, Camera Daemon, go2rtc, Tailscale & Chrony NTP Control Script
# Usage: webserver-ctl.sh {start|stop|restart|status|logs|monitor}

WEBSERVER_BIN="/data/apps/webserver"
PID_FILE="/data/apps/webserver.pid"
LOG_FILE="/data/webserver.log"
CAMERA_CTL="/data/apps/camera-daemon-ctl.sh"
GO2RTC_CTL="/data/apps/go2rtc-ctl.sh"
TAILSCALE_CTL="/data/apps/tailscale-ctl.sh"
TAILSCALE_AUTHKEY="tskey-auth-kMWHFdgTWw11CNTRL-JN9eZYBcA8E49J8c4PmY8EWiFP3Lqn26E"
CHRONY_CTL="/data/apps/chrony-ctl.sh"
CONTROL_CTL="/data/apps/frodo-control-ctl.sh"
MONITOR_LOG="/data/webserver-monitor.log"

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

start_webserver() {
    DEBUG_MODE="$1"

    if is_running; then
        echo "Web server is already running (PID: $(get_pid))"
        return 1
    fi

    if [ "$DEBUG_MODE" = "debug" ]; then
        echo "Starting web server in DEBUG mode..."
    else
        echo "Starting web server..."
    fi

    # Stop conflicting services to free serial port
    echo "Stopping frodobot services to free serial port..."
    killall frodobot.bin 2>/dev/null || true
    killall frodobot-uart 2>/dev/null || true
    killall frodobot.sh 2>/dev/null || true
    sleep 1

    # Disable network manager to keep all interfaces up when LTE connects
    # The system net_manager.sh automatically disables wlan0 when LTE gets an IP,
    # which breaks remote access. We want all interfaces to stay up.
    if [ -f "/etc/init.d/S96NetManeger" ]; then
        echo "Stopping network manager..."
        /etc/init.d/S96NetManeger stop >/dev/null 2>&1 || true
        killall net_manager.sh 2>/dev/null || true

        # Verify it's stopped
        if ps | grep net_manager.sh | grep -v grep >/dev/null 2>&1; then
            echo "Warning: network manager still running"
        fi
    fi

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

    # Start the web server (detached from terminal)
    if [ "$DEBUG_MODE" = "debug" ]; then
        nohup "$WEBSERVER_BIN" -debug >> "$LOG_FILE" 2>&1 </dev/null &
    else
        nohup "$WEBSERVER_BIN" >> "$LOG_FILE" 2>&1 </dev/null &
    fi

    # Save PID
    echo $! > "$PID_FILE"

    # Wait a moment and check if it started successfully
    sleep 2

    if is_running; then
        echo "Web server started successfully (PID: $(get_pid))"
        echo "Log: $LOG_FILE"
        echo "URL: http://$(hostname):3000"

        # Start Chrony NTP server FIRST (before other services that may need NTP)
        if [ -x "$CHRONY_CTL" ]; then
            echo ""
            "$CHRONY_CTL" start
            # Give chronyd time to initialize before starting services that use NTP
            sleep 1
        fi

        # Start Tailscale VPN (needs NTP for SSL cert validation)
        if [ -x "$TAILSCALE_CTL" ]; then
            echo ""
            echo "=== Starting Tailscale VPN ==="

            # Fix system time first (device clock resets to 2021, breaking SSL)
            date -s "2026-01-01 00:00:00" >/dev/null 2>&1 || true

            "$TAILSCALE_CTL" start

            # Wait for daemon to start
            sleep 2

            # Authenticate and connect
            if [ -n "$TAILSCALE_AUTHKEY" ]; then
                "$TAILSCALE_CTL" up --authkey="$TAILSCALE_AUTHKEY" >/dev/null 2>&1 &
                echo "Tailscale authentication in progress..."
            else
                echo "Warning: No auth key configured"
            fi
        fi

        # Start camera daemon if control script exists
        if [ -x "$CAMERA_CTL" ]; then
            echo ""
            "$CAMERA_CTL" start
        fi

        # Start go2rtc if control script exists
        if [ -x "$GO2RTC_CTL" ]; then
            echo ""
            "$GO2RTC_CTL" start
        fi

        # Start frodo-control if control script exists
        if [ -x "$CONTROL_CTL" ]; then
            echo ""
            "$CONTROL_CTL" start
        fi

        return 0
    else
        echo "Failed to start web server. Check logs:"
        tail -20 "$LOG_FILE"
        rm -f "$PID_FILE"
        return 1
    fi
}

stop_webserver() {
    # Stop frodo-control first if control script exists
    if [ -x "$CONTROL_CTL" ]; then
        echo "=== Stopping Frodo Control ==="
        "$CONTROL_CTL" stop
        echo ""
    fi

    # Stop Tailscale if control script exists
    if [ -x "$TAILSCALE_CTL" ]; then
        echo "=== Stopping Tailscale VPN ==="
        "$TAILSCALE_CTL" stop
        echo ""
    fi

    # Stop Chrony NTP server if control script exists
    if [ -x "$CHRONY_CTL" ]; then
        "$CHRONY_CTL" stop
        echo ""
    fi

    # Stop go2rtc if control script exists
    if [ -x "$GO2RTC_CTL" ]; then
        "$GO2RTC_CTL" stop
        echo ""
    fi

    # Stop camera daemon if control script exists
    if [ -x "$CAMERA_CTL" ]; then
        "$CAMERA_CTL" stop
        echo ""
    fi

    # Kill all webserver processes (simpler and more reliable than grep/awk)
    echo "Stopping web server..."
    killall -q webserver 2>/dev/null || true

    # Wait up to 3 seconds for graceful shutdown
    for i in 1 2 3; do
        if ! killall -q -0 webserver 2>/dev/null; then
            echo "Web server stopped"
            rm -f "$PID_FILE"
            return 0
        fi
        sleep 1
    done

    # Force kill if still running
    if killall -q -0 webserver 2>/dev/null; then
        echo "Forcing shutdown..."
        killall -q -9 webserver 2>/dev/null || true
        sleep 1
    fi

    # Final check
    if ! killall -q -0 webserver 2>/dev/null; then
        echo "Web server stopped"
        rm -f "$PID_FILE"
        return 0
    else
        echo "Failed to stop web server"
        return 1
    fi
}

status_webserver() {
    if is_running; then
        PID=$(get_pid)
        echo "Web server is running (PID: $PID)"

        # Try to get server status via API
        if command -v curl > /dev/null 2>&1; then
            echo ""
            curl -s http://localhost:3000/api/status 2>/dev/null | head -3 || true
        fi

        # Show recent log entries
        echo ""
        echo "Recent log entries:"
        tail -5 "$LOG_FILE" 2>/dev/null || echo "No logs available"
    else
        echo "Web server is not running"
    fi

    # Show camera daemon status if control script exists
    if [ -x "$CAMERA_CTL" ]; then
        echo ""
        echo "=== Camera Daemon ==="
        "$CAMERA_CTL" status
    fi

    # Show go2rtc status if control script exists
    if [ -x "$GO2RTC_CTL" ]; then
        echo ""
        echo "=== go2rtc WebRTC Streaming ==="
        "$GO2RTC_CTL" status
    fi

    # Show Tailscale status if control script exists
    if [ -x "$TAILSCALE_CTL" ]; then
        echo ""
        echo "=== Tailscale VPN ==="
        "$TAILSCALE_CTL" status
    fi

    # Show Chrony NTP server status if control script exists
    if [ -x "$CHRONY_CTL" ]; then
        echo ""
        echo "=== Chrony NTP Server ==="
        "$CHRONY_CTL" status
    fi

    # Show Frodo Control status if control script exists
    if [ -x "$CONTROL_CTL" ]; then
        echo ""
        echo "=== Frodo Control (FRC Controller) ==="
        "$CONTROL_CTL" status
    fi

    if is_running; then
        return 0
    else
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

# Monitor function - watches services and restarts them if they crash
monitor_services() {
    echo "Starting service monitor..."
    echo "Press Ctrl+C to stop monitoring"
    echo "Monitor log: $MONITOR_LOG"
    echo ""

    # Log function with timestamp
    log_monitor() {
        echo "$(date '+%Y-%m-%d %H:%M:%S') - $1" | tee -a "$MONITOR_LOG"
    }

    # Trap SIGINT and SIGTERM for clean exit
    trap 'log_monitor "Monitor stopped by user"; exit 0' INT TERM

    log_monitor "Service monitor started"

    # Track consecutive failures to prevent restart loops
    WEBSERVER_FAILURES=0
    CAMERA_FAILURES=0
    GO2RTC_FAILURES=0
    TAILSCALE_FAILURES=0
    CHRONY_FAILURES=0
    CONTROL_FAILURES=0
    MAX_FAILURES=5

    # Give services time to start during boot (wait 30 seconds before monitoring)
    # This prevents false failures during initial startup
    BOOT_GRACE_PERIOD=30
    log_monitor "Waiting ${BOOT_GRACE_PERIOD}s for services to stabilize after boot..."
    sleep $BOOT_GRACE_PERIOD
    log_monitor "Grace period complete - starting active monitoring"

    while true; do
        RESTART_NEEDED=0

        # Check webserver
        if ! is_running; then
            WEBSERVER_FAILURES=$((WEBSERVER_FAILURES + 1))

            if [ "$WEBSERVER_FAILURES" -le "$MAX_FAILURES" ]; then
                log_monitor "CRASH DETECTED: Web server not running (failure $WEBSERVER_FAILURES/$MAX_FAILURES)"
                log_monitor "Restarting web server..."

                start_webserver >> "$MONITOR_LOG" 2>&1

                # Wait a moment for service to stabilize
                sleep 3

                if is_running; then
                    log_monitor "Web server restarted successfully"
                    WEBSERVER_FAILURES=0
                else
                    log_monitor "ERROR: Failed to restart web server"
                fi
            else
                log_monitor "CRITICAL: Web server failed $MAX_FAILURES times, continuing to monitor other services"
                # Don't exit - keep monitoring other services
            fi
        else
            # Reset failure counter if running
            if [ "$WEBSERVER_FAILURES" -gt 0 ]; then
                log_monitor "Web server recovered (was at $WEBSERVER_FAILURES failures)"
                WEBSERVER_FAILURES=0
            fi
        fi

        # Check camera daemon if control script exists
        if [ -x "$CAMERA_CTL" ]; then
            if ! "$CAMERA_CTL" status > /dev/null 2>&1; then
                CAMERA_FAILURES=$((CAMERA_FAILURES + 1))

                if [ "$CAMERA_FAILURES" -le "$MAX_FAILURES" ]; then
                    log_monitor "CRASH DETECTED: Camera daemon not running (failure $CAMERA_FAILURES/$MAX_FAILURES)"
                    log_monitor "Restarting camera daemon..."

                    "$CAMERA_CTL" start >> "$MONITOR_LOG" 2>&1

                    if "$CAMERA_CTL" status > /dev/null 2>&1; then
                        log_monitor "Camera daemon restarted successfully"
                        CAMERA_FAILURES=0
                    else
                        log_monitor "ERROR: Failed to restart camera daemon"
                    fi
                else
                    log_monitor "CRITICAL: Camera daemon failed $MAX_FAILURES times, giving up"
                fi
            else
                if [ "$CAMERA_FAILURES" -gt 0 ]; then
                    CAMERA_FAILURES=0
                fi
            fi
        fi

        # Check go2rtc if control script exists
        if [ -x "$GO2RTC_CTL" ]; then
            if ! "$GO2RTC_CTL" status > /dev/null 2>&1; then
                GO2RTC_FAILURES=$((GO2RTC_FAILURES + 1))

                if [ "$GO2RTC_FAILURES" -le "$MAX_FAILURES" ]; then
                    log_monitor "CRASH DETECTED: go2rtc not running (failure $GO2RTC_FAILURES/$MAX_FAILURES)"
                    log_monitor "Restarting go2rtc..."

                    "$GO2RTC_CTL" start >> "$MONITOR_LOG" 2>&1

                    if "$GO2RTC_CTL" status > /dev/null 2>&1; then
                        log_monitor "go2rtc restarted successfully"
                        GO2RTC_FAILURES=0
                    else
                        log_monitor "ERROR: Failed to restart go2rtc"
                    fi
                else
                    log_monitor "CRITICAL: go2rtc failed $MAX_FAILURES times, giving up"
                fi
            else
                if [ "$GO2RTC_FAILURES" -gt 0 ]; then
                    GO2RTC_FAILURES=0
                fi
            fi
        fi

        # Check Tailscale if control script exists
        if [ -x "$TAILSCALE_CTL" ]; then
            if ! "$TAILSCALE_CTL" status > /dev/null 2>&1; then
                TAILSCALE_FAILURES=$((TAILSCALE_FAILURES + 1))

                if [ "$TAILSCALE_FAILURES" -le "$MAX_FAILURES" ]; then
                    log_monitor "CRASH DETECTED: Tailscale not running (failure $TAILSCALE_FAILURES/$MAX_FAILURES)"
                    log_monitor "Restarting Tailscale..."

                    # Fix system time first (device clock may have drifted)
                    date -s "2026-01-01 00:00:00" >> "$MONITOR_LOG" 2>&1 || true

                    "$TAILSCALE_CTL" start >> "$MONITOR_LOG" 2>&1
                    sleep 3

                    # Re-authenticate
                    if [ -n "$TAILSCALE_AUTHKEY" ]; then
                        "$TAILSCALE_CTL" up --authkey="$TAILSCALE_AUTHKEY" >> "$MONITOR_LOG" 2>&1 &
                    fi

                    # Wait for connection to establish
                    sleep 5

                    if "$TAILSCALE_CTL" status > /dev/null 2>&1; then
                        log_monitor "Tailscale restarted successfully"
                        TAILSCALE_FAILURES=0
                    else
                        log_monitor "ERROR: Failed to restart Tailscale"
                    fi
                else
                    log_monitor "CRITICAL: Tailscale failed $MAX_FAILURES times, continuing to monitor other services"
                    # Don't give up - keep monitoring other services
                fi
            else
                if [ "$TAILSCALE_FAILURES" -gt 0 ]; then
                    log_monitor "Tailscale recovered (was at $TAILSCALE_FAILURES failures)"
                    TAILSCALE_FAILURES=0
                fi
            fi
        fi

        # Check Chrony NTP server if control script exists
        if [ -x "$CHRONY_CTL" ]; then
            if ! "$CHRONY_CTL" status > /dev/null 2>&1; then
                CHRONY_FAILURES=$((CHRONY_FAILURES + 1))

                if [ "$CHRONY_FAILURES" -le "$MAX_FAILURES" ]; then
                    log_monitor "CRASH DETECTED: Chrony NTP server not running (failure $CHRONY_FAILURES/$MAX_FAILURES)"
                    log_monitor "Restarting Chrony..."

                    "$CHRONY_CTL" start >> "$MONITOR_LOG" 2>&1

                    if "$CHRONY_CTL" status > /dev/null 2>&1; then
                        log_monitor "Chrony restarted successfully"
                        CHRONY_FAILURES=0
                    else
                        log_monitor "ERROR: Failed to restart Chrony"
                    fi
                else
                    log_monitor "CRITICAL: Chrony failed $MAX_FAILURES times, continuing to monitor other services"
                fi
            else
                if [ "$CHRONY_FAILURES" -gt 0 ]; then
                    log_monitor "Chrony recovered (was at $CHRONY_FAILURES failures)"
                    CHRONY_FAILURES=0
                fi
            fi
        fi

        # Check Frodo Control (FRC controller) if control script exists
        if [ -x "$CONTROL_CTL" ]; then
            if ! "$CONTROL_CTL" status > /dev/null 2>&1; then
                CONTROL_FAILURES=$((CONTROL_FAILURES + 1))

                if [ "$CONTROL_FAILURES" -le "$MAX_FAILURES" ]; then
                    log_monitor "CRASH DETECTED: Frodo Control not running (failure $CONTROL_FAILURES/$MAX_FAILURES)"
                    log_monitor "Restarting Frodo Control..."

                    "$CONTROL_CTL" start >> "$MONITOR_LOG" 2>&1

                    # Wait a moment for service to stabilize
                    sleep 3

                    if "$CONTROL_CTL" status > /dev/null 2>&1; then
                        log_monitor "Frodo Control restarted successfully"
                        CONTROL_FAILURES=0
                    else
                        log_monitor "ERROR: Failed to restart Frodo Control"
                    fi
                else
                    log_monitor "CRITICAL: Frodo Control failed $MAX_FAILURES times, continuing to monitor other services"
                fi
            else
                if [ "$CONTROL_FAILURES" -gt 0 ]; then
                    log_monitor "Frodo Control recovered (was at $CONTROL_FAILURES failures)"
                    CONTROL_FAILURES=0
                fi
            fi
        fi

        # Check every 10 seconds
        sleep 10
    done
}

# Main command handling
case "$1" in
    start)
        if [ "$2" = "--monitor" ]; then
            start_webserver
            if [ $? -eq 0 ]; then
                sleep 2
                monitor_services
            else
                echo "Failed to start services, not starting monitor"
                exit 1
            fi
        else
            start_webserver
        fi
        ;;
    debug)
        start_webserver debug
        ;;
    stop)
        stop_webserver
        ;;
    restart)
        stop_webserver
        sleep 1
        # Preserve debug mode if passed as second argument
        if [ "$2" = "debug" ]; then
            start_webserver debug
        else
            start_webserver
        fi
        ;;
    status)
        status_webserver
        ;;
    logs)
        show_logs
        ;;
    monitor)
        # Start monitor without restarting services
        echo "Monitoring existing services..."
        monitor_services
        ;;
    *)
        echo "Usage: $0 {start|debug|stop|restart|status|logs|monitor}"
        echo ""
        echo "Commands:"
        echo "  start           - Start all services (webserver, camera, go2rtc, Tailscale, Chrony, frodo-control)"
        echo "  start --monitor - Start services and monitor for crashes (auto-restart)"
        echo "  debug           - Start web server in DEBUG mode (verbose logging)"
        echo "  stop            - Stop all services (frodo-control, Tailscale, Chrony, go2rtc, camera, webserver)"
        echo "  restart         - Restart all services"
        echo "  restart debug   - Restart all services in DEBUG mode"
        echo "  status          - Check status of all services"
        echo "  logs            - Follow web server log file (Ctrl+C to exit)"
        echo "  monitor         - Monitor existing services and restart on crash"
        echo ""
        echo "Examples:"
        echo "  $0 start           - Start all services"
        echo "  $0 start --monitor - Start services with automatic crash recovery"
        echo "  $0 debug           - Start in debug mode"
        echo "  $0 restart         - Restart all services"
        echo "  $0 restart debug   - Restart all services in debug mode"
        echo "  $0 status          - Check status of all services"
        echo "  $0 logs            - View web server logs"
        echo "  $0 monitor         - Monitor running services for crashes"
        echo ""
        echo "Service logs:"
        echo "  Web server:    /data/webserver.log"
        echo "  Frodo Control: /data/frodo-control.log"
        echo "  Camera daemon: /data/camera-daemon.log"
        echo "  go2rtc:        /data/go2rtc.log"
        echo "  Tailscale:     /data/tailscale.log"
        echo "  Chrony:        /data/chrony.log"
        echo "  Monitor:       /data/webserver-monitor.log"
        exit 1
        ;;
esac

exit $?
