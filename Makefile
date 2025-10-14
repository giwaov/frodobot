# Frodobot Web Server Makefile

# Device IP address - can be overridden with: make deploy DEVICE_IP=x.x.x.x
DEVICE_IP ?= 10.227.1.117

# Build settings
BINARY_NAME = webserver
ARM_BINARY = webserver-arm
REMOTE_PATH = /data/apps/webserver
LOG_PATH = /data/webserver.log

# Version information
VERSION := 1.0.0
BUILD_TIME := $(shell date -u '+%Y-%m-%d_%H:%M:%S_UTC')
GIT_HASH := $(shell git rev-parse --short HEAD 2>/dev/null || echo "no-git")

# Build flags
LDFLAGS := -X 'main.Version=$(VERSION)' -X 'main.BuildTime=$(BUILD_TIME)' -X 'main.GitHash=$(GIT_HASH)'

.PHONY: all build build-client deploy update-client restart logs tail status stop clean help start update

# Default target
all: build

# Build client (TypeScript -> single HTML files)
build-client:
	@echo "Building client from TypeScript..."
	cd client && yarn build
	@echo "✓ Client built: index.html, dashboard.html, calibration.html"

# Build for ARM v7
build:
	@echo "Building for ARM v7..."
	@echo "Version: $(VERSION) | Build: $(BUILD_TIME) | Git: $(GIT_HASH)"
	GOOS=linux GOARCH=arm GOARM=7 go build -ldflags "$(LDFLAGS)" -o $(ARM_BINARY) webserver.go hardware.go calibration.go ahrs.go gps.go logger.go websocket.go network.go apconfig.go wifimanager.go ltemodem.go ucp.go ntrip.go rtk_config.go config.go supervisor.go
	@echo "✓ Build complete: $(ARM_BINARY)"
	@echo "Building msgpack2json tool..."
	GOOS=linux GOARCH=arm GOARM=7 go build -o msgpack2json-arm msgpack2json.go
	@echo "✓ Tool built: msgpack2json-arm"

# Deploy to device
deploy: build build-client
	@echo "Connecting to device at $(DEVICE_IP)..."
	adb connect $(DEVICE_IP)
	@echo "Pushing binary to device..."
	adb push $(ARM_BINARY) $(REMOTE_PATH)
	adb shell "chmod +x $(REMOTE_PATH)"
	@echo "Pushing control script..."
	adb push webserver-ctl.sh /data/apps/webserver-ctl.sh
	adb shell "chmod +x /data/apps/webserver-ctl.sh"
	@echo "Pushing web pages..."
	adb push index.html /data/apps/index.html
	adb push dashboard.html /data/apps/dashboard.html
	adb push calibration.html /data/apps/calibration.html
	@echo "Pushing static files (WASM)..."
	adb shell "mkdir -p /data/apps/static"
	adb push static/scichart2d.wasm /data/apps/static/scichart2d.wasm
	@echo "Pushing msgpack2json tool..."
	adb push msgpack2json-arm /data/apps/msgpack2json
	adb shell "chmod +x /data/apps/msgpack2json"
	@echo "✓ Deploy complete"

# Update only client files (faster iteration on client changes)
update-client: build-client
	@echo "Connecting to device at $(DEVICE_IP)..."
	adb connect $(DEVICE_IP)
	@echo "Pushing web pages..."
	adb push index.html /data/apps/index.html
	adb push dashboard.html /data/apps/dashboard.html
	adb push calibration.html /data/apps/calibration.html
	@echo "Pushing static files (WASM)..."
	adb shell "mkdir -p /data/apps/static"
	adb push static/scichart2d.wasm /data/apps/static/scichart2d.wasm
	@echo "✓ Client update complete - refresh browser to see changes"

# Restart the web server
restart:
	@echo "Restarting web server on $(DEVICE_IP)..."
	adb connect $(DEVICE_IP)
	adb shell "/data/apps/webserver-ctl.sh restart"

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
	rm -f $(ARM_BINARY) msgpack2json msgpack2json-arm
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
	@echo "  build            - Build ARM binary"
	@echo "  build-client     - Build client from TypeScript (client/)"
	@echo "  deploy           - Build and deploy to device"
	@echo "  update-client    - Build and deploy only client files (faster)"
	@echo "  start            - Deploy and start web server"
	@echo "  restart          - Restart web server on device"
	@echo "  update           - Deploy and restart (recommended)"
	@echo "  logs             - View web server logs (snapshot)"
	@echo "  tail             - Follow web server logs in real-time"
	@echo "  status           - Check if server is running"
	@echo "  stop             - Stop web server"
	@echo "  clean            - Remove build files"
	@echo "  test-local       - Run server locally on Mac"
	@echo "  help             - Show this help"
	@echo ""
	@echo "Environment Variables:"
	@echo "  DEVICE_IP    - Device IP address (default: $(DEVICE_IP))"
	@echo ""
	@echo "Examples:"
	@echo "  make start         - Deploy and start web server"
	@echo "  make update        - Build, deploy, and restart"
	@echo "  make update-client - Update only HTML/CSS/JS (no restart needed)"
	@echo "  make restart       - Restart web server"
	@echo "  make logs          - View logs snapshot"
	@echo "  make tail          - Follow logs in real-time"
	@echo "  make status        - Check server status"
