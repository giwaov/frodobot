# Frodobot Web Server & Camera Daemon Makefile

# Device IP address - can be overridden with: make deploy DEVICE_IP=x.x.x.x
# DEVICE_IP ?= 10.227.1.117
DEVICE_IP=192.168.11.1
# DEVICE_IP=100.77.197.13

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

# Tailscale settings
TAILSCALE_DIR = tailscale_1.76.6_arm
TAILSCALED_BINARY = $(TAILSCALE_DIR)/tailscaled
TAILSCALE_BINARY = $(TAILSCALE_DIR)/tailscale
TAILSCALED_REMOTE_PATH = /data/apps/tailscaled
TAILSCALE_REMOTE_PATH = /data/apps/tailscale
TAILSCALE_CTL_SCRIPT = startup-scripts/tailscale-ctl.sh
TAILSCALE_CTL_REMOTE = /data/apps/tailscale-ctl.sh

# Chrony NTP server settings
CHRONY_DIR = chrony-4.5-arm
CHRONYD_BINARY = $(CHRONY_DIR)/chronyd
CHRONYC_BINARY = $(CHRONY_DIR)/chronyc
CHRONYD_REMOTE_PATH = /data/apps/chronyd
CHRONYC_REMOTE_PATH = /data/apps/chronyc
CHRONY_CONFIG = chrony.conf
CHRONY_CONFIG_REMOTE = /data/config/chrony.conf
CHRONY_CTL_SCRIPT = chrony-ctl.sh
CHRONY_CTL_REMOTE = /data/apps/chrony-ctl.sh

# LibSurvive server settings (runs on host)
SURVIVE_SERVER_DIR = survive-server
SURVIVE_BUILD_DIR = $(SURVIVE_SERVER_DIR)/build
SURVIVE_BINARY = $(SURVIVE_BUILD_DIR)/survive-server
SURVIVE_CTL_SCRIPT = survive-server-ctl.sh

# Frodo control (FRC-based controller)
CONTROL_DIR = frodo-control
CONTROL_BUILD_DIR_ARM = $(CONTROL_DIR)/build-arm-uclibc
CONTROL_BUILD_DIR_X86 = $(CONTROL_DIR)/build
CONTROL_BINARY_ARM = $(CONTROL_BUILD_DIR_ARM)/frodo-control
CONTROL_BINARY_X86 = $(CONTROL_BUILD_DIR_X86)/frodo-control
CONTROL_TOOLCHAIN = $(CONTROL_DIR)/arm-uclibc-toolchain.cmake
CONTROL_REMOTE_PATH = /data/apps/frodo-control
CONTROL_LOG_PATH = /data/frodo-control.log
CONTROL_CTL_SCRIPT = frodo-control-ctl.sh
CONTROL_CTL_REMOTE = /data/apps/frodo-control-ctl.sh
ARM_SYSROOT_UCLIBC = $(PWD)/arm-sysroot-uclibc
UCLIBC_TOOLCHAIN = $(PWD)/toolchains/armv7-eabihf--uclibc--stable-2024.02-1

# Version information
VERSION := 1.0.0
BUILD_TIME := $(shell date -u '+%Y-%m-%d_%H:%M:%S_UTC')
GIT_HASH := $(shell git rev-parse --short HEAD 2>/dev/null || echo "no-git")

# Build flags
LDFLAGS := -X 'main.Version=$(VERSION)' -X 'main.BuildTime=$(BUILD_TIME)' -X 'main.GitHash=$(GIT_HASH)'

.PHONY: all build build-client build-camera build-chrony build-survive-server build-libsurvive build-control deploy deploy-camera deploy-go2rtc deploy-tailscale deploy-chrony deploy-control start-tailscale stop-tailscale status-tailscale up-tailscale down-tailscale logs-tailscale start-chrony stop-chrony restart-chrony status-chrony sources-chrony clients-chrony logs-chrony start-survive-server stop-survive-server restart-survive-server status-survive-server logs-survive-server start-control stop-control restart-control status-control logs-control update-client update-camera restart restart-camera logs logs-camera tail tail-camera status status-camera stop stop-camera clean clean-camera clean-survive-server clean-control help start update reset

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
	GOOS=linux GOARCH=arm GOARM=7 go build -ldflags "$(LDFLAGS)" -o $(ARM_BINARY) webserver.go hardware.go calibration.go ahrs.go gps.go logger.go websocket.go network.go apconfig.go wifimanager.go ltemodem.go ucp.go ntrip.go rtk_config.go config.go supervisor.go camera_handler.go survive_client.go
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

# Deploy Tailscale VPN to device
deploy-tailscale:
	@echo "Connecting to device at $(DEVICE_IP)..."
	adb connect $(DEVICE_IP)
	@echo "Pushing tailscaled daemon to device..."
	adb push $(TAILSCALED_BINARY) $(TAILSCALED_REMOTE_PATH)
	adb shell "chmod +x $(TAILSCALED_REMOTE_PATH)"
	@echo "Pushing tailscale CLI to device..."
	adb push $(TAILSCALE_BINARY) $(TAILSCALE_REMOTE_PATH)
	adb shell "chmod +x $(TAILSCALE_REMOTE_PATH)"
	@echo "Pushing tailscale control script..."
	adb push $(TAILSCALE_CTL_SCRIPT) $(TAILSCALE_CTL_REMOTE)
	adb shell "chmod +x $(TAILSCALE_CTL_REMOTE)"
	@echo "Creating tailscale state directory..."
	adb shell "mkdir -p /data/tailscale"
	@echo "✓ Tailscale deploy complete"
	@echo ""
	@echo "Next steps:"
	@echo "  1. Start tailscaled: make start-tailscale"
	@echo "  2. Authenticate:     make up-tailscale"
	@echo "  3. Check status:     make status-tailscale"

# Start Tailscale daemon
start-tailscale:
	@echo "Starting Tailscale daemon on $(DEVICE_IP)..."
	adb connect $(DEVICE_IP)
	adb shell "$(TAILSCALE_CTL_REMOTE) start"

# Stop Tailscale daemon
stop-tailscale:
	@echo "Stopping Tailscale daemon on $(DEVICE_IP)..."
	adb connect $(DEVICE_IP)
	adb shell "$(TAILSCALE_CTL_REMOTE) stop"

# Check Tailscale status
status-tailscale:
	@echo "Checking Tailscale status on $(DEVICE_IP)..."
	adb connect $(DEVICE_IP)
	adb shell "$(TAILSCALE_CTL_REMOTE) status"

# Connect to Tailscale network (requires authentication on first run)
# Usage: make up-tailscale [AUTHKEY=tskey-auth-xxx]
up-tailscale:
	@echo "Bringing Tailscale up on $(DEVICE_IP)..."
	adb connect $(DEVICE_IP)
	@if [ -n "$(AUTHKEY)" ]; then \
		echo "Using provided auth key for authentication..."; \
		adb shell "$(TAILSCALE_CTL_REMOTE) up --authkey=$(AUTHKEY)"; \
	else \
		echo "No auth key provided - you'll need to authenticate via the URL shown"; \
		adb shell "$(TAILSCALE_CTL_REMOTE) up"; \
	fi

# Disconnect from Tailscale network
down-tailscale:
	@echo "Bringing Tailscale down on $(DEVICE_IP)..."
	adb connect $(DEVICE_IP)
	adb shell "$(TAILSCALE_CTL_REMOTE) down"

# View Tailscale logs
logs-tailscale:
	@echo "Following Tailscale logs from $(DEVICE_IP) (Ctrl+C to exit)..."
	adb connect $(DEVICE_IP)
	adb shell "$(TAILSCALE_CTL_REMOTE) logs"

# Build Chrony for ARM
build-chrony:
	@echo "Building Chrony NTP server for ARM..."
	./build-chrony.sh
	@echo "✓ Chrony built: $(CHRONYD_BINARY), $(CHRONYC_BINARY)"

# Deploy Chrony to device
deploy-chrony: build-chrony
	@echo "Connecting to device at $(DEVICE_IP)..."
	adb connect $(DEVICE_IP)
	@echo "Pushing chronyd daemon to device..."
	adb push $(CHRONYD_BINARY) $(CHRONYD_REMOTE_PATH)
	adb shell "chmod +x $(CHRONYD_REMOTE_PATH)"
	@echo "Pushing chronyc CLI to device..."
	adb push $(CHRONYC_BINARY) $(CHRONYC_REMOTE_PATH)
	adb shell "chmod +x $(CHRONYC_REMOTE_PATH)"
	@echo "Pushing chrony configuration..."
	adb push $(CHRONY_CONFIG) $(CHRONY_CONFIG_REMOTE)
	@echo "Pushing chrony control script..."
	adb push $(CHRONY_CTL_SCRIPT) $(CHRONY_CTL_REMOTE)
	adb shell "chmod +x $(CHRONY_CTL_REMOTE)"
	@echo "Creating chrony state directory..."
	adb shell "mkdir -p /data/chrony"
	@echo "✓ Chrony NTP server deployed"
	@echo ""
	@echo "Next steps:"
	@echo "  1. Deploy webserver:         make deploy"
	@echo "  2. Start NTP server:         make start-chrony"
	@echo "  3. Check GPS sync status:    make status-chrony"
	@echo "  4. View connected clients:   make clients-chrony"

# Start Chrony NTP server
start-chrony:
	@echo "Starting Chrony NTP server on $(DEVICE_IP)..."
	adb connect $(DEVICE_IP)
	adb shell "$(CHRONY_CTL_REMOTE) start"

# Stop Chrony NTP server
stop-chrony:
	@echo "Stopping Chrony NTP server on $(DEVICE_IP)..."
	adb connect $(DEVICE_IP)
	adb shell "$(CHRONY_CTL_REMOTE) stop"

# Restart Chrony NTP server
restart-chrony:
	@echo "Restarting Chrony NTP server on $(DEVICE_IP)..."
	adb connect $(DEVICE_IP)
	adb shell "$(CHRONY_CTL_REMOTE) restart"

# Check Chrony status
status-chrony:
	@echo "Checking Chrony NTP server status on $(DEVICE_IP)..."
	adb connect $(DEVICE_IP)
	adb shell "$(CHRONY_CTL_REMOTE) status"

# Show time sources (GPS)
sources-chrony:
	@echo "Showing GPS time sources on $(DEVICE_IP)..."
	adb connect $(DEVICE_IP)
	adb shell "$(CHRONY_CTL_REMOTE) sources"

# Show connected NTP clients
clients-chrony:
	@echo "Showing connected NTP clients on $(DEVICE_IP)..."
	adb connect $(DEVICE_IP)
	adb shell "$(CHRONY_CTL_REMOTE) clients"

# View Chrony logs
logs-chrony:
	@echo "Following Chrony logs from $(DEVICE_IP) (Ctrl+C to exit)..."
	adb connect $(DEVICE_IP)
	adb shell "$(CHRONY_CTL_REMOTE) logs"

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

# Restart all services (webserver, camera daemon, go2rtc)
restart:
	@echo "Restarting all services on $(DEVICE_IP)..."
	adb connect $(DEVICE_IP)
	adb shell "/data/apps/webserver-ctl.sh restart"

# Restart the camera daemon
restart-camera:
	@echo "Restarting camera daemon on $(DEVICE_IP)..."
	adb connect $(DEVICE_IP)
	adb shell "/data/apps/camera-daemon-ctl.sh restart"

# Deploy and restart in one step (recommended) - includes camera and go2rtc
update: deploy deploy-camera deploy-go2rtc restart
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

# ==================== LibSurvive Server Targets (Host Machine) ====================

# Build libsurvive library
build-libsurvive:
	@echo "Building libsurvive..."
	@if [ ! -d "lib/libsurvive" ]; then \
		echo "Error: libsurvive submodule not found"; \
		echo "Run: git submodule update --init --recursive"; \
		exit 1; \
	fi
	cd lib/libsurvive && make
	@echo "✓ libsurvive built"

# Build survive-server
build-survive-server: build-libsurvive
	@echo "Building survive-server..."
	@mkdir -p $(SURVIVE_BUILD_DIR)
	cd $(SURVIVE_BUILD_DIR) && cmake .. && make
	@echo "✓ survive-server built: $(SURVIVE_BINARY)"

# Start survive-server
start-survive-server:
	@./$(SURVIVE_CTL_SCRIPT) start

# Stop survive-server
stop-survive-server:
	@./$(SURVIVE_CTL_SCRIPT) stop

# Restart survive-server
restart-survive-server:
	@./$(SURVIVE_CTL_SCRIPT) restart

# Show survive-server status
status-survive-server:
	@./$(SURVIVE_CTL_SCRIPT) status

# Show survive-server logs
logs-survive-server:
	@./$(SURVIVE_CTL_SCRIPT) logs

# Follow survive-server logs
tail-survive-server:
	@./$(SURVIVE_CTL_SCRIPT) logs -f

# Clean survive-server build
clean-survive-server:
	@echo "Cleaning survive-server build..."
	rm -rf $(SURVIVE_BUILD_DIR)
	@echo "✓ survive-server clean complete"

# ==================== Frodo Control Targets (FRC Controller - Device) ====================

# Build frodo-control for ARM (cross-compilation with static linking)
build-control-arm:
	@echo "Building frodo-control for ARM with uClibc toolchain..."
	@if [ ! -f "$(CONTROL_TOOLCHAIN)" ]; then \
		echo "Error: ARM uClibc toolchain file not found: $(CONTROL_TOOLCHAIN)"; \
		exit 1; \
	fi
	@if [ ! -d "$(ARM_SYSROOT_UCLIBC)" ]; then \
		echo "Error: ARM uClibc sysroot not found: $(ARM_SYSROOT_UCLIBC)"; \
		echo "Please build ARM dependencies first:"; \
		echo "  1. Run: ./build-uclibc-deps.sh (protobuf)"; \
		echo "  2. Run: ./build-wpilib-uclibc.sh (WPILib)"; \
		exit 1; \
	fi
	@if [ ! -d "$(UCLIBC_TOOLCHAIN)" ]; then \
		echo "Error: uClibc toolchain not found: $(UCLIBC_TOOLCHAIN)"; \
		echo "Download from: https://toolchains.bootlin.com/downloads/releases/toolchains/armv7-eabihf/tarballs/"; \
		exit 1; \
	fi
	@mkdir -p $(CONTROL_BUILD_DIR_ARM)
	cd $(CONTROL_BUILD_DIR_ARM) && \
		cmake .. \
			-DCMAKE_TOOLCHAIN_FILE=../arm-uclibc-toolchain.cmake \
			-DCMAKE_BUILD_TYPE=Release && \
		make -j$$(nproc)
	@echo "✓ ARM uClibc binary built: $(CONTROL_BINARY_ARM) ($$(du -h $(CONTROL_BINARY_ARM) | cut -f1))"
	@echo "  Architecture: $$(file $(CONTROL_BINARY_ARM) | cut -d: -f2)"
	@echo "  Interpreter: $$(readelf -l $(CONTROL_BINARY_ARM) | grep interpreter | sed 's/.*\[\(.*\)\]/\1/')"
	@echo "  Dynamic deps: $$(readelf -d $(CONTROL_BINARY_ARM) | grep NEEDED | wc -l) (uClibc only)"

# Build frodo-control for x86_64 (local testing)
build-control-x86:
	@echo "Building frodo-control for x86_64 (local testing)..."
	@mkdir -p $(CONTROL_BUILD_DIR_X86)
	cd $(CONTROL_BUILD_DIR_X86) && \
		cmake .. -DCMAKE_BUILD_TYPE=Release && \
		make -j$$(nproc)
	@echo "✓ x86_64 binary built: $(CONTROL_BINARY_X86)"

# Alias for backward compatibility and quick ARM build
build-control: build-control-arm

# Deploy frodo-control to device
deploy-control: build-control-arm
	@echo "Connecting to device at $(DEVICE_IP)..."
	adb connect $(DEVICE_IP)
	@echo "Pushing frodo-control ARM binary to device..."
	adb push $(CONTROL_BINARY_ARM) $(CONTROL_REMOTE_PATH)
	adb shell "chmod +x $(CONTROL_REMOTE_PATH)"
	@echo "Pushing control script..."
	adb push $(CONTROL_CTL_SCRIPT) $(CONTROL_CTL_REMOTE)
	adb shell "chmod +x $(CONTROL_CTL_REMOTE)"
	@echo "✓ Frodo control deployed"
	@echo ""
	@echo "Next steps:"
	@echo "  1. Start webserver:      make start"
	@echo "  2. Start frodo-control:  make start-control"
	@echo "  3. Check status:         make status-control"

# Start frodo-control
start-control:
	@echo "Starting frodo control on $(DEVICE_IP)..."
	adb connect $(DEVICE_IP)
	adb shell "$(CONTROL_CTL_REMOTE) start"

# Stop frodo-control
stop-control:
	@echo "Stopping frodo control on $(DEVICE_IP)..."
	adb connect $(DEVICE_IP)
	adb shell "$(CONTROL_CTL_REMOTE) stop"

# Restart frodo-control
restart-control:
	@echo "Restarting frodo control on $(DEVICE_IP)..."
	adb connect $(DEVICE_IP)
	adb shell "$(CONTROL_CTL_REMOTE) restart"

# Show frodo-control status
status-control:
	@echo "Checking frodo control status on $(DEVICE_IP)..."
	adb connect $(DEVICE_IP)
	adb shell "$(CONTROL_CTL_REMOTE) status"

# Show frodo-control logs
logs-control:
	@echo "Following frodo control logs from $(DEVICE_IP) (Ctrl+C to exit)..."
	adb connect $(DEVICE_IP)
	adb shell "$(CONTROL_CTL_REMOTE) logs"

# Clean frodo-control build files
clean-control:
	@echo "Cleaning frodo-control build files..."
	rm -rf $(CONTROL_BUILD_DIR_ARM) $(CONTROL_BUILD_DIR_X86)
	@echo "✓ frodo-control clean complete"

# Clean frodo-control ARM build only
clean-control-arm:
	@echo "Cleaning ARM build..."
	rm -rf $(CONTROL_BUILD_DIR_ARM)
	@echo "✓ ARM build clean complete"

# Clean frodo-control x86 build only
clean-control-x86:
	@echo "Cleaning x86 build..."
	rm -rf $(CONTROL_BUILD_DIR_X86)
	@echo "✓ x86 build clean complete"

# Show help
help:
	@echo "Frodobot Web Server, Camera Daemon & FRC Control - Makefile Commands"
	@echo ""
	@echo "Usage: make [target] [DEVICE_IP=x.x.x.x]"
	@echo ""
	@echo "=== Main Targets ==="
	@echo "  all              - Build webserver and camera daemon"
	@echo "  update           - Deploy and restart all services (webserver, camera, go2rtc)"
	@echo "  start            - Deploy and start web server"
	@echo ""
	@echo "=== Web Server Targets ==="
	@echo "  build            - Build ARM binary for webserver"
	@echo "  build-client     - Build client from TypeScript (client/)"
	@echo "  deploy           - Build and deploy webserver to device"
	@echo "  update-client    - Build and deploy only client files (faster)"
	@echo "  restart          - Restart all services (webserver, camera, go2rtc)"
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
	@echo "=== LibSurvive Server Targets (Host Machine) ==="
	@echo "  build-libsurvive      - Build libsurvive library"
	@echo "  build-survive-server  - Build survive-server for position tracking"
	@echo "  start-survive-server  - Start survive-server"
	@echo "  stop-survive-server   - Stop survive-server"
	@echo "  restart-survive-server - Restart survive-server"
	@echo "  status-survive-server - Check survive-server status"
	@echo "  logs-survive-server   - View survive-server logs"
	@echo "  tail-survive-server   - Follow survive-server logs"
	@echo "  clean-survive-server  - Clean survive-server build"
	@echo ""
	@echo "=== Frodo Control Targets (FRC Controller - Device) ==="
	@echo "  build-control-arm     - Build ARM binary with static linking (for device)"
	@echo "  build-control-x86     - Build x86_64 binary for local testing"
	@echo "  build-control         - Alias for build-control-arm"
	@echo "  deploy-control        - Build and deploy ARM binary to device"
	@echo "  start-control         - Start frodo-control on device"
	@echo "  stop-control          - Stop frodo-control on device"
	@echo "  restart-control       - Restart frodo-control on device"
	@echo "  status-control        - Check frodo-control status"
	@echo "  logs-control          - Follow frodo-control logs"
	@echo "  clean-control         - Clean all frodo-control build files"
	@echo "  clean-control-arm     - Clean ARM build only"
	@echo "  clean-control-x86     - Clean x86 build only"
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
