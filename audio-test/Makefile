# Makefile for audio test utilities

# Build for ARM Linux (Earth Rover Mini)
GOOS=linux
GOARCH=arm
GOARM=7

# Device settings
DEVICE_IP=10.227.1.117
DEVICE_PATH=/tmp

.PHONY: all build test_mic test_speaker deploy clean

all: build

# Download dependencies
deps:
	go mod download
	go mod tidy

# Build both test utilities
build: test_mic test_speaker

test_mic:
	@echo "Building test_mic for ARM Linux..."
	GOOS=$(GOOS) GOARCH=$(GOARCH) GOARM=$(GOARM) go build -o test_mic test_mic.go

test_speaker:
	@echo "Building test_speaker for ARM Linux..."
	GOOS=$(GOOS) GOARCH=$(GOARCH) GOARM=$(GOARM) go build -o test_speaker test_speaker.go

# Deploy to device
deploy: build
	@echo "Pushing test_mic to device..."
	adb push test_mic $(DEVICE_PATH)/
	@echo "Pushing test_speaker to device..."
	adb push test_speaker $(DEVICE_PATH)/
	@echo "Setting executable permissions..."
	adb shell "chmod +x $(DEVICE_PATH)/test_mic $(DEVICE_PATH)/test_speaker"
	@echo "✓ Deployed to $(DEVICE_IP):$(DEVICE_PATH)/"

# Clean build artifacts
clean:
	rm -f test_mic test_speaker
	@echo "✓ Cleaned build artifacts"
