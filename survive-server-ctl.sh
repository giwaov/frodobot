#!/bin/bash

# survive-server control script
# Manages the libsurvive position server

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
BUILD_DIR="$SCRIPT_DIR/survive-server/build"
BINARY="$BUILD_DIR/survive-server"
PID_FILE="/tmp/survive-server.pid"
LOG_FILE="/tmp/survive-server.log"

# Default configuration
PORT=9000
VERBOSITY=100

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m' # No Color

print_status() {
    echo -e "${GREEN}[STATUS]${NC} $1"
}

print_error() {
    echo -e "${RED}[ERROR]${NC} $1"
}

print_warning() {
    echo -e "${YELLOW}[WARNING]${NC} $1"
}

check_binary() {
    if [ ! -f "$BINARY" ]; then
        print_error "Binary not found at $BINARY"
        echo "Run 'make build-survive-server' to build it"
        return 1
    fi
    return 0
}

is_running() {
    if [ -f "$PID_FILE" ]; then
        PID=$(cat "$PID_FILE")
        if ps -p "$PID" > /dev/null 2>&1; then
            return 0
        else
            rm -f "$PID_FILE"
            return 1
        fi
    fi
    return 1
}

start_server() {
    if is_running; then
        print_warning "Server is already running (PID $(cat $PID_FILE))"
        return 0
    fi

    check_binary || return 1

    print_status "Starting survive-server on port $PORT..."

    # Start server in background
    nohup "$BINARY" --port "$PORT" --v "$VERBOSITY" "$@" > "$LOG_FILE" 2>&1 &
    PID=$!
    echo $PID > "$PID_FILE"

    # Wait a moment and check if it's still running
    sleep 2
    if is_running; then
        print_status "Server started successfully (PID $PID)"
        print_status "Logs: $LOG_FILE"
        return 0
    else
        print_error "Server failed to start"
        print_error "Check logs at $LOG_FILE"
        rm -f "$PID_FILE"
        return 1
    fi
}

stop_server() {
    if ! is_running; then
        print_warning "Server is not running"
        return 0
    fi

    PID=$(cat "$PID_FILE")
    print_status "Stopping survive-server (PID $PID)..."

    kill -TERM "$PID"

    # Wait for graceful shutdown (max 10 seconds)
    for i in {1..10}; do
        if ! ps -p "$PID" > /dev/null 2>&1; then
            print_status "Server stopped successfully"
            rm -f "$PID_FILE"
            return 0
        fi
        sleep 1
    done

    # Force kill if still running
    print_warning "Server did not stop gracefully, forcing..."
    kill -KILL "$PID" 2>/dev/null
    rm -f "$PID_FILE"
    print_status "Server stopped"
}

restart_server() {
    stop_server
    sleep 1
    start_server "$@"
}

status() {
    if is_running; then
        PID=$(cat "$PID_FILE")
        print_status "Server is running (PID $PID)"

        # Get process info
        echo ""
        echo "Process info:"
        ps -p "$PID" -o pid,ppid,cmd,%mem,%cpu,etime

        # Check listening port
        echo ""
        echo "Listening on:"
        netstat -tlnp 2>/dev/null | grep "$PID" || ss -tlnp 2>/dev/null | grep "$PID"

        # Show recent log lines
        echo ""
        echo "Recent log entries:"
        tail -n 10 "$LOG_FILE"
    else
        print_warning "Server is not running"
        return 1
    fi
}

show_logs() {
    if [ ! -f "$LOG_FILE" ]; then
        print_warning "Log file not found at $LOG_FILE"
        return 1
    fi

    if [ "$1" == "-f" ] || [ "$1" == "--follow" ]; then
        tail -f "$LOG_FILE"
    else
        tail -n 50 "$LOG_FILE"
    fi
}

test_connection() {
    local host="${1:-localhost}"
    local port="${2:-$PORT}"

    print_status "Testing connection to $host:$port..."

    if timeout 5 bash -c "cat < /dev/null > /dev/tcp/$host/$port" 2>/dev/null; then
        print_status "Connection successful!"
        return 0
    else
        print_error "Connection failed"
        return 1
    fi
}

case "$1" in
    start)
        shift
        start_server "$@"
        ;;
    stop)
        stop_server
        ;;
    restart)
        shift
        restart_server "$@"
        ;;
    status)
        status
        ;;
    logs)
        shift
        show_logs "$@"
        ;;
    test)
        shift
        test_connection "$@"
        ;;
    *)
        echo "Usage: $0 {start|stop|restart|status|logs|test} [options]"
        echo ""
        echo "Commands:"
        echo "  start [libsurvive-options]  Start the server"
        echo "  stop                        Stop the server"
        echo "  restart [libsurvive-options] Restart the server"
        echo "  status                      Show server status"
        echo "  logs [-f|--follow]          Show logs"
        echo "  test [host] [port]          Test connection to server"
        echo ""
        echo "Examples:"
        echo "  $0 start"
        echo "  $0 start --force-calibrate"
        echo "  $0 status"
        echo "  $0 logs -f"
        echo "  $0 test localhost 9000"
        exit 1
        ;;
esac

exit $?
