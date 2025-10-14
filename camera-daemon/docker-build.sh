#!/bin/bash
set -e

echo "=========================================="
echo "Building camera-daemon using Docker"
echo "=========================================="

# Get absolute paths
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
FRODO_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"

echo "Project dir: $SCRIPT_DIR"
echo "Frodo root: $FRODO_ROOT"
echo

# Build Docker image for x86-64 platform (toolchain is x86-64)
echo "Building Docker image..."
docker build --platform linux/amd64 -t camera-daemon-builder "$SCRIPT_DIR"
echo

# Create build directory
mkdir -p "$SCRIPT_DIR/build"

# Run build in container
echo "Running CMake and build in container..."
docker run --rm --platform linux/amd64 \
    -v "$SCRIPT_DIR:/build/camera-daemon" \
    -v "$FRODO_ROOT/earth-rover-mini:/build/earth-rover-mini" \
    -w /build/camera-daemon \
    camera-daemon-builder \
    /bin/bash -c "
        set -e
        echo '--- CMake Configuration ---'
        mkdir -p build
        cd build
        cmake -DCMAKE_TOOLCHAIN_FILE=../docker-toolchain.cmake ..
        echo
        echo '--- Building ---'
        make -j\$(nproc)
        echo
        echo '--- Build Complete ---'
        file camera-daemon
        ls -lh camera-daemon
    "

echo
echo "=========================================="
echo "Build complete!"
echo "Binary: $SCRIPT_DIR/build/camera-daemon"
echo "=========================================="
