#!/bin/bash

# Test script for survive-server
# Builds Docker container with chrony and runs test client

set -e

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(cd "$SCRIPT_DIR/../../" && pwd)"

# Colors
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
BLUE='\033[0;34m'
NC='\033[0m' # No Color

print_header() {
    echo ""
    echo -e "${BLUE}========================================${NC}"
    echo -e "${BLUE}$1${NC}"
    echo -e "${BLUE}========================================${NC}"
    echo ""
}

print_success() {
    echo -e "${GREEN}✓${NC} $1"
}

print_error() {
    echo -e "${RED}✗${NC} $1"
}

print_info() {
    echo -e "${YELLOW}ℹ${NC} $1"
}

# Parse arguments
KEEP_RUNNING=0
SERVER_HOST="localhost"  # Use localhost with --network host on Linux
SERVER_PORT=9000
BUILD_ONLY=0

while [[ $# -gt 0 ]]; do
    case $1 in
        --keep-running)
            KEEP_RUNNING=1
            shift
            ;;
        --host)
            SERVER_HOST="$2"
            shift 2
            ;;
        --port)
            SERVER_PORT="$2"
            shift 2
            ;;
        --build-only)
            BUILD_ONLY=1
            shift
            ;;
        --help)
            echo "Usage: $0 [options]"
            echo ""
            echo "Options:"
            echo "  --keep-running    Keep container running after test"
            echo "  --host <host>     Server host (default: host.docker.internal)"
            echo "  --port <port>     Server port (default: 9000)"
            echo "  --build-only      Only build the Docker image, don't run test"
            echo "  --help            Show this help"
            echo ""
            echo "Examples:"
            echo "  $0                                    # Run test against localhost:9000"
            echo "  $0 --host 192.168.1.100 --port 9000  # Run test against specific host"
            echo "  $0 --keep-running                     # Keep container running for debugging"
            echo "  $0 --build-only                       # Just build the image"
            exit 0
            ;;
        *)
            print_error "Unknown option: $1"
            exit 1
            ;;
    esac
done

print_header "SURVIVE-SERVER TEST SUITE"

echo "Configuration:"
echo "  Project root: $PROJECT_ROOT"
echo "  Test directory: $SCRIPT_DIR"
echo "  Server: $SERVER_HOST:$SERVER_PORT"
echo "  Keep running: $KEEP_RUNNING"
echo ""

# Check if Docker is installed
if ! command -v docker &> /dev/null; then
    print_error "Docker is not installed"
    exit 1
fi
print_success "Docker is installed"

# Check if survive-server is built
SURVIVE_SERVER="$PROJECT_ROOT/survive-server/build/survive-server"
if [ ! -f "$SURVIVE_SERVER" ]; then
    print_error "survive-server not built at: $SURVIVE_SERVER"
    echo "  Run: make build-survive-server"
    exit 1
fi
print_success "survive-server binary found"

# Build Docker image
print_header "Building Docker Image"

cd "$SCRIPT_DIR"
docker build -t survive-test:latest .

if [ $? -eq 0 ]; then
    print_success "Docker image built successfully"
else
    print_error "Docker build failed"
    exit 1
fi

if [ $BUILD_ONLY -eq 1 ]; then
    print_info "Build-only mode, exiting"
    exit 0
fi

# Check if survive-server is running
print_header "Checking Server Status"

if ! pgrep -f "survive-server" > /dev/null; then
    print_info "survive-server is not running"
    echo ""
    read -p "Start survive-server now? (y/n) " -n 1 -r
    echo ""
    if [[ $REPLY =~ ^[Yy]$ ]]; then
        print_info "Starting survive-server..."
        cd "$PROJECT_ROOT"
        ./survive-server-ctl.sh start
        sleep 3

        if pgrep -f "survive-server" > /dev/null; then
            print_success "survive-server started"
        else
            print_error "Failed to start survive-server"
            exit 1
        fi
    else
        print_error "Cannot run test without survive-server"
        exit 1
    fi
else
    print_success "survive-server is running"
fi

# Run Docker container with test
print_header "Running Test Container"

echo "Starting Docker container..."
echo "  Image: survive-test:latest"
echo "  Network: host (to access host.docker.internal)"
echo "  Environment:"
echo "    SERVER_HOST=$SERVER_HOST"
echo "    SERVER_PORT=$SERVER_PORT"
echo "    KEEP_RUNNING=$KEEP_RUNNING"
echo ""

# Remove old container if exists
docker rm -f survive-test-runner 2>/dev/null || true

# Run container
docker run --rm \
    --name survive-test-runner \
    --network host \
    -e SERVER_HOST="$SERVER_HOST" \
    -e SERVER_PORT="$SERVER_PORT" \
    -e KEEP_RUNNING="$KEEP_RUNNING" \
    survive-test:latest

EXIT_CODE=$?

# Print result
print_header "Test Result"

if [ $EXIT_CODE -eq 0 ]; then
    print_success "Test PASSED"
    exit 0
else
    print_error "Test FAILED (exit code: $EXIT_CODE)"
    exit 1
fi
