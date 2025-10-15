# Frodobot Web Server & Camera Daemon Makefile

# Device IP address - can be overridden with: make deploy DEVICE_IP=x.x.x.x
DEVICE_IP ?= 10.227.1.117

# Webserver settings
BINARY_NAME = webserver
ARM_BINARY = webserver-arm
REMOTE_PATH = /data/apps/webserver
LOG_PATH = /data/webserver.log

# Camera daemon settings
CAMERA_BINARY = camera-daemon
CAMERA_REMOTE_PATH = /data/apps/camera-daemon
CAMERA_LOG_PATH = /data/camera-daemon.log

# go2rtc settings
GO2RTC_BINARY = go2rtc
GO2RTC_REMOTE_PATH = /data/apps/go2rtc
GO2RTC_CONFIG = go2rtc.yaml
GO2RTC_REMOTE_CONFIG = /data/apps/go2rtc.yaml

# Version information
VERSION := 1.0.0
BUILD_TIME := $(shell date -u '+%Y-%m-%d_%H:%M:%S_UTC')
GIT_HASH := $(shell git rev-parse --short HEAD 2>/dev/null || echo "no-git")

# Build flags
LDFLAGS := -X 'main.Version=$(VERSION)' -X 'main.BuildTime=$(BUILD_TIME)' -X 'main.GitHash=$(GIT_HASH)'

.PHONY: all build build-client build-camera deploy deploy-camera deploy-go2rtc update-client update-camera restart restart-camera logs logs-camera tail tail-camera status status-camera stop stop-camera clean clean-camera help start update reset

# Default target - build both webserver and camera
all: build build-camera

# Build client (TypeScript -> single HTML files)
build-client:
	@echo "Building client from TypeScript..."
	cd client && yarn build
	@echo "✓ Client built: index.html, dashboard.html, calibration.html"

# Build for ARM v7
build:
	@echo "Building for ARM v7..."
	@echo "Version: $(VERSION) | Build: $(BUILD_TIME) | Git: $(GIT_HASH)"
	GOOS=linux GOARCH=arm GOARM=7 go build -ldflags "$(LDFLAGS)" -o $(ARM_BINARY) webserver.go hardware.go calibration.go ahrs.go gps.go logger.go websocket.go network.go apconfig.go wifimanager.go ltemodem.go ucp.go ntrip.go rtk_config.go config.go supervisor.go camera_handler.go
	@echo "✓ Build complete: $(ARM_BINARY)"
	@echo "Building msgpack2json tool..."
	GOOS=linux GOARCH=arm GOARM=7 go build -o msgpack2json-arm msgpack2json.go
	@echo "✓ Tool built: msgpack2json-arm"

# Build camera daemon using Docker
build-camera:
	@echo "Building camera daemon with Docker..."
	cd camera-daemon && ./docker-build.sh
	@echo "✓ Camera daemon built: camera-daemon/build/$(CAMERA_BINARY)"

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

# Deploy camera daemon to device
deploy-camera: build-camera
	@echo "Connecting to device at $(DEVICE_IP)..."
	adb connect $(DEVICE_IP)
	@echo "Pushing camera daemon to device..."
	adb push camera-daemon/build/$(CAMERA_BINARY) $(CAMERA_REMOTE_PATH)
	adb shell "chmod +x $(CAMERA_REMOTE_PATH)"
	@echo "Pushing camera control script..."
	adb push camera-daemon-ctl.sh /data/apps/camera-daemon-ctl.sh
	adb shell "chmod +x /data/apps/camera-daemon-ctl.sh"
	@echo "✓ Camera daemon deploy complete"

# Deploy go2rtc to device
deploy-go2rtc:
	@echo "Connecting to device at $(DEVICE_IP)..."
	adb connect $(DEVICE_IP)
	@echo "Pushing go2rtc binary to device..."
	adb push $(GO2RTC_BINARY) $(GO2RTC_REMOTE_PATH)
	adb shell "chmod +x $(GO2RTC_REMOTE_PATH)"
	@echo "Pushing go2rtc configuration..."
	adb push $(GO2RTC_CONFIG) $(GO2RTC_REMOTE_CONFIG)
	@echo "Pushing go2rtc control script..."
	adb push go2rtc-ctl.sh /data/apps/go2rtc-ctl.sh
	adb shell "chmod +x /data/apps/go2rtc-ctl.sh"
	@echo "✓ go2rtc deploy complete"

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

# Restart the web server and camera daemon
restart:
	@echo "Restarting web server on $(DEVICE_IP)..."
	adb connect $(DEVICE_IP)
	adb shell "/data/apps/webserver-ctl.sh restart"
	@echo "Restarting camera daemon on $(DEVICE_IP)..."
	adb shell "/data/apps/camera-daemon-ctl.sh restart"

# Restart the camera daemon
restart-camera:
	@echo "Restarting camera daemon on $(DEVICE_IP)..."
	adb connect $(DEVICE_IP)
	adb shell "/data/apps/camera-daemon-ctl.sh restart"

# Deploy and restart in one step (recommended) - includes camera and go2rtc
update: deploy deploy-camera deploy-go2rtc restart restart-camera
	@echo "✓ Update complete - webserver at http://$(DEVICE_IP):3000"
	@echo "✓ Camera streams at rtsp://$(DEVICE_IP):554/live/[0-3]"
	@echo "✓ WebRTC streams at http://$(DEVICE_IP):1984"

# Update only camera daemon (build, deploy, restart)
update-camera: deploy-camera restart-camera
	@echo "✓ Camera update complete - streams at rtsp://$(DEVICE_IP):554/live/[0-3]"

# Deploy and start the web server
start: deploy restart
	@echo "✓ Web server deployed and started"

# View logs
logs:
	@echo "Fetching logs from $(DEVICE_IP)..."
	adb connect $(DEVICE_IP)
	adb shell "cat $(LOG_PATH)"

# View camera daemon logs
logs-camera:
	@echo "Fetching camera logs from $(DEVICE_IP)..."
	adb connect $(DEVICE_IP)
	adb shell "cat $(CAMERA_LOG_PATH)"

# Follow logs in real-time
tail:
	@echo "Following logs from $(DEVICE_IP) (Ctrl+C to exit)..."
	adb connect $(DEVICE_IP)
	adb shell "/data/apps/webserver-ctl.sh logs"

# Follow camera daemon logs in real-time
tail-camera:
	@echo "Following camera logs from $(DEVICE_IP) (Ctrl+C to exit)..."
	adb connect $(DEVICE_IP)
	adb shell "/data/apps/camera-daemon-ctl.sh logs"

# Check if server is running
status:
	@echo "Checking status on $(DEVICE_IP)..."
	adb connect $(DEVICE_IP)
	adb shell "/data/apps/webserver-ctl.sh status"

# Check if camera daemon is running
status-camera:
	@echo "Checking camera status on $(DEVICE_IP)..."
	adb connect $(DEVICE_IP)
	adb shell "/data/apps/camera-daemon-ctl.sh status"

# Stop the web server
stop:
	@echo "Stopping web server on $(DEVICE_IP)..."
	adb connect $(DEVICE_IP)
	adb shell "/data/apps/webserver-ctl.sh stop"

# Stop the camera daemon
stop-camera:
	@echo "Stopping camera daemon on $(DEVICE_IP)..."
	adb connect $(DEVICE_IP)
	adb shell "/data/apps/camera-daemon-ctl.sh stop"

# Reset ADB connection (useful when ADB gets stuck)
reset:
	@echo "Resetting ADB connection..."
	adb kill-server
	@sleep 2
	@echo "Starting ADB server..."
	adb start-server
	@sleep 2
	@echo "Connecting to device at $(DEVICE_IP)..."
	adb connect $(DEVICE_IP)
	@echo "✓ ADB reset complete"

# Clean local build files
clean:
	@echo "Cleaning build files..."
	rm -f $(ARM_BINARY) msgpack2json msgpack2json-arm
	@echo "✓ Clean complete"

# Clean camera daemon build files
clean-camera:
	@echo "Cleaning camera daemon build files..."
	rm -rf camera-daemon/build
	@echo "✓ Camera clean complete"

# Test locally (Mac version)
test-local:
	@echo "Building and running locally..."
	go run webserver.go

# Show help
help:
	@echo "Frodobot Web Server & Camera Daemon - Makefile Commands"
	@echo ""
	@echo "Usage: make [target] [DEVICE_IP=x.x.x.x]"
	@echo ""
	@echo "=== Main Targets ==="
	@echo "  all              - Build webserver and camera daemon"
	@echo "  update           - Deploy and restart everything (webserver + camera)"
	@echo "  start            - Deploy and start web server"
	@echo ""
	@echo "=== Web Server Targets ==="
	@echo "  build            - Build ARM binary for webserver"
	@echo "  build-client     - Build client from TypeScript (client/)"
	@echo "  deploy           - Build and deploy webserver to device"
	@echo "  update-client    - Build and deploy only client files (faster)"
	@echo "  restart          - Restart web server and camera daemon on device"
	@echo "  logs             - View web server logs (snapshot)"
	@echo "  tail             - Follow web server logs in real-time"
	@echo "  status           - Check if webserver is running"
	@echo "  stop             - Stop web server"
	@echo "  clean            - Remove webserver build files"
	@echo ""
	@echo "=== Camera Daemon Targets ==="
	@echo "  build-camera     - Build camera daemon with Docker"
	@echo "  deploy-camera    - Deploy camera daemon to device"
	@echo "  update-camera    - Build, deploy, and restart camera (quick iteration)"
	@echo "  restart-camera   - Restart camera daemon on device"
	@echo "  logs-camera      - View camera daemon logs (snapshot)"
	@echo "  tail-camera      - Follow camera daemon logs in real-time"
	@echo "  status-camera    - Check if camera daemon is running"
	@echo "  stop-camera      - Stop camera daemon"
	@echo "  clean-camera     - Remove camera build files"
	@echo ""
	@echo "=== Other Targets ==="
	@echo "  reset            - Reset ADB connection (useful when ADB gets stuck)"
	@echo "  test-local       - Run webserver locally on Mac"
	@echo "  help             - Show this help"
	@echo ""
	@echo "Environment Variables:"
	@echo "  DEVICE_IP        - Device IP address (default: $(DEVICE_IP))"
	@echo ""
	@echo "Examples:"
	@echo "  make update              - Deploy and restart everything"
	@echo "  make update-camera       - Quick camera update (build + deploy + restart)"
	@echo "  make update-client       - Update only HTML/CSS/JS (no restart needed)"
	@echo "  make reset               - Reset ADB connection"
	@echo "  make status              - Check webserver status"
	@echo "  make status-camera       - Check camera daemon status"
	@echo "  make tail-camera         - Follow camera logs in real-time"
	@echo "  make restart-camera      - Restart camera daemon"
	@echo ""
	@echo "RTSP Streams (when camera daemon is running):"
	@echo "  rtsp://$(DEVICE_IP):554/live/0  - Front camera main (1920x1080)"
	@echo "  rtsp://$(DEVICE_IP):554/live/1  - Front camera sub (720x576)"
	@echo "  rtsp://$(DEVICE_IP):554/live/2  - Rear camera main (1920x1080)"
	@echo "  rtsp://$(DEVICE_IP):554/live/3  - Rear camera sub (720x576)"
