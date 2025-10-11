# Frodobot Web Server Makefile

# Device IP address - can be overridden with: make deploy DEVICE_IP=x.x.x.x
DEVICE_IP ?= 10.227.1.117

# Build settings
BINARY_NAME = webserver
ARM_BINARY = webserver-arm
REMOTE_PATH = /data/apps/webserver
LOG_PATH = /data/webserver.log

.PHONY: all build deploy restart logs status clean help direct api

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
	@echo "Pushing dashboard HTML..."
	adb push dashboard.html /data/apps/dashboard.html
	@echo "✓ Deploy complete"

# Restart the web server (MODE=direct or MODE=api)
restart:
	@echo "Restarting web server on $(DEVICE_IP)..."
	adb connect $(DEVICE_IP)
	adb shell "killall webserver || true"
	@sleep 1
	@if [ "$(MODE)" = "direct" ]; then \
		echo "Starting in DIRECT mode (stopping frodobot services)..."; \
		adb shell "killall frodobot.bin frodobot-uart || true"; \
		sleep 1; \
		adb shell "$(REMOTE_PATH) --direct > $(LOG_PATH) 2>&1 &"; \
	else \
		echo "Starting in API mode..."; \
		adb shell "$(REMOTE_PATH) > $(LOG_PATH) 2>&1 &"; \
	fi
	@sleep 1
	@echo "✓ Web server restarted"

# Deploy and restart in one step
update: deploy restart
	@echo "✓ Update complete - server running at http://$(DEVICE_IP):3000"

# Start in direct hardware mode
direct: deploy
	@echo "Starting in DIRECT hardware mode..."
	@$(MAKE) restart MODE=direct
	@echo "✓ Direct mode enabled - frodobot services stopped"

# Start in API mode (default)
api: deploy
	@echo "Starting in API mode..."
	@$(MAKE) restart MODE=api
	@echo "✓ API mode enabled"

# View logs
logs:
	@echo "Fetching logs from $(DEVICE_IP)..."
	adb connect $(DEVICE_IP)
	adb shell "cat $(LOG_PATH)"

# Check if server is running
status:
	@echo "Checking status on $(DEVICE_IP)..."
	adb connect $(DEVICE_IP)
	@adb shell "ps | grep webserver | grep -v grep" || echo "Web server not running"
	@echo ""
	@echo "Testing connection..."
	@curl -s http://$(DEVICE_IP):3000/api/status || echo "Server not responding"

# Stop the web server
stop:
	@echo "Stopping web server on $(DEVICE_IP)..."
	adb connect $(DEVICE_IP)
	adb shell "killall webserver || true"
	@echo "✓ Web server stopped"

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
	@echo "  restart      - Restart web server on device"
	@echo "  update       - Deploy and restart (recommended)"
	@echo "  direct       - Deploy and start in DIRECT hardware mode"
	@echo "  api          - Deploy and start in API mode (default)"
	@echo "  logs         - View web server logs"
	@echo "  status       - Check if server is running"
	@echo "  stop         - Stop web server"
	@echo "  clean        - Remove build files"
	@echo "  test-local   - Run server locally on Mac"
	@echo "  help         - Show this help"
	@echo ""
	@echo "Modes:"
	@echo "  API mode     - Uses frodobot.bin API (frodobot services running)"
	@echo "  DIRECT mode  - Reads hardware directly (stops frodobot services)"
	@echo ""
	@echo "Environment Variables:"
	@echo "  DEVICE_IP    - Device IP address (default: $(DEVICE_IP))"
	@echo "  MODE         - Server mode: 'direct' or 'api'"
	@echo ""
	@echo "Examples:"
	@echo "  make direct                    - Deploy in direct hardware mode"
	@echo "  make api                       - Deploy in API mode"
	@echo "  make restart MODE=direct       - Restart in direct mode"
	@echo "  make update                    - Build, deploy, and restart (API mode)"
	@echo "  make logs"
	@echo "  make status"
