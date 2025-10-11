# Frodobot Web Server Makefile

# Device IP address - can be overridden with: make deploy DEVICE_IP=x.x.x.x
DEVICE_IP ?= 10.227.1.117

# Build settings
BINARY_NAME = webserver
ARM_BINARY = webserver-arm
REMOTE_PATH = /data/apps/webserver
LOG_PATH = /data/webserver.log

.PHONY: all build deploy restart logs tail status stop clean help start update

# Default target
all: build

# Build for ARM v7
build:
	@echo "Building for ARM v7..."
	GOOS=linux GOARCH=arm GOARM=7 go build -o $(ARM_BINARY) webserver.go ucp.go gps.go ahrs.go
	@echo "✓ Build complete: $(ARM_BINARY)"

# Deploy to device
deploy: build
	@echo "Connecting to device at $(DEVICE_IP)..."
	adb connect $(DEVICE_IP)
	@echo "Pushing binary to device..."
	adb push $(ARM_BINARY) $(REMOTE_PATH)
	adb shell "chmod +x $(REMOTE_PATH)"
	@echo "Pushing control script..."
	adb push webserver-ctl.sh /data/apps/webserver-ctl.sh
	adb shell "chmod +x /data/apps/webserver-ctl.sh"
	@echo "Pushing dashboard HTML..."
	adb push dashboard.html /data/apps/dashboard.html
	@echo "✓ Deploy complete"

# Restart the web server
restart:
	@echo "Restarting web server on $(DEVICE_IP)..."
	adb connect $(DEVICE_IP)
	@echo "Stopping any running instances..."
	-@adb shell "killall webserver" 2>/dev/null || true
	@sleep 1
	adb shell "/data/apps/webserver-ctl.sh start"

# Deploy and restart in one step (recommended)
update: deploy restart
	@echo "✓ Update complete - server running at http://$(DEVICE_IP):3000"

# Deploy and start the web server
start: deploy restart
	@echo "✓ Web server deployed and started"

# View logs
logs:
	@echo "Fetching logs from $(DEVICE_IP)..."
	adb connect $(DEVICE_IP)
	adb shell "cat $(LOG_PATH)"

# Follow logs in real-time
tail:
	@echo "Following logs from $(DEVICE_IP) (Ctrl+C to exit)..."
	adb connect $(DEVICE_IP)
	adb shell "/data/apps/webserver-ctl.sh logs"

# Check if server is running
status:
	@echo "Checking status on $(DEVICE_IP)..."
	adb connect $(DEVICE_IP)
	adb shell "/data/apps/webserver-ctl.sh status"

# Stop the web server
stop:
	@echo "Stopping web server on $(DEVICE_IP)..."
	adb connect $(DEVICE_IP)
	adb shell "/data/apps/webserver-ctl.sh stop"

# Clean local build files
clean:
	@echo "Cleaning build files..."
	rm -f $(ARM_BINARY)
	@echo "✓ Clean complete"

# Test locally (Mac version)
test-local:
	@echo "Building and running locally..."
	go run webserver.go

# Show help
help:
	@echo "Frodobot Web Server - Makefile Commands"
	@echo ""
	@echo "Usage: make [target] [DEVICE_IP=x.x.x.x]"
	@echo ""
	@echo "Targets:"
	@echo "  build        - Build ARM binary"
	@echo "  deploy       - Build and deploy to device"
	@echo "  start        - Deploy and start web server"
	@echo "  restart      - Restart web server on device"
	@echo "  update       - Deploy and restart (recommended)"
	@echo "  logs         - View web server logs (snapshot)"
	@echo "  tail         - Follow web server logs in real-time"
	@echo "  status       - Check if server is running"
	@echo "  stop         - Stop web server"
	@echo "  clean        - Remove build files"
	@echo "  test-local   - Run server locally on Mac"
	@echo "  help         - Show this help"
	@echo ""
	@echo "Environment Variables:"
	@echo "  DEVICE_IP    - Device IP address (default: $(DEVICE_IP))"
	@echo ""
	@echo "Examples:"
	@echo "  make start     - Deploy and start web server"
	@echo "  make update    - Build, deploy, and restart"
	@echo "  make restart   - Restart web server"
	@echo "  make logs      - View logs snapshot"
	@echo "  make tail      - Follow logs in real-time"
	@echo "  make status    - Check server status"
