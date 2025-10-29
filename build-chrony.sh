#!/bin/bash
#
# Cross-compile Chrony for ARM v7
# Builds static binaries for deployment to Frodobot rover
#

set -e

CHRONY_VERSION="4.5"
SOURCE_DIR="lib/chrony"
BUILD_DIR="chrony-${CHRONY_VERSION}-arm"
TOOLCHAIN="arm-linux-gnueabihf"

echo "=============================================="
echo "Building Chrony ${CHRONY_VERSION} for ARM v7"
echo "=============================================="
echo ""

# Check for ARM toolchain
if ! command -v ${TOOLCHAIN}-gcc &> /dev/null; then
    echo "ERROR: ARM toolchain not found"
    echo ""
    echo "Install with:"
    echo "  Ubuntu/Debian: sudo apt-get install gcc-arm-linux-gnueabihf"
    echo "  macOS: brew install arm-linux-gnueabihf-binutils"
    echo ""
    exit 1
fi

echo "✓ ARM toolchain found: ${TOOLCHAIN}-gcc"
${TOOLCHAIN}-gcc --version | head -1
echo ""

# Check for source directory
if [ ! -d "${SOURCE_DIR}" ]; then
    echo "ERROR: Chrony source not found at ${SOURCE_DIR}"
    echo "Run: git submodule update --init --recursive"
    exit 1
fi

# Clean previous build
if [ -d "${BUILD_DIR}" ]; then
    echo "Cleaning previous build directory..."
    rm -rf ${BUILD_DIR}
fi

mkdir -p ${BUILD_DIR}

echo "✓ Using patched Chrony source from ${SOURCE_DIR}"
echo ""

# Build
cd ${SOURCE_DIR}

echo "Configuring for ARM v7..."
echo "  Host: ${TOOLCHAIN}"
echo "  Flags: -static -Os (optimized for size, static for embedded uClibc system)"
echo ""

CC="${TOOLCHAIN}-gcc" \
CFLAGS="-static -Os" \
LDFLAGS="-static" \
./configure \
    --prefix=/usr/local \
    --disable-readline \
    --without-nss \
    --without-tomcrypt \
    --without-gnutls \
    --disable-sechash \
    --disable-privdrop \
    > ../../chrony-configure.log 2>&1

if [ $? -ne 0 ]; then
    echo "ERROR: Configuration failed"
    echo "Check chrony-configure.log for details"
    exit 1
fi

echo "✓ Configuration complete"
echo ""

echo "Building (using $(nproc) cores)..."
make -j$(nproc) > ../../chrony-build.log 2>&1

if [ $? -ne 0 ]; then
    echo "ERROR: Build failed"
    echo "Check chrony-build.log for details"
    exit 1
fi

echo "✓ Build complete"
echo ""

# Copy binaries
echo "Copying binaries to ${BUILD_DIR}..."
cp chronyd ../../${BUILD_DIR}/
cp chronyc ../../${BUILD_DIR}/

cd ../..

# Strip binaries to reduce size
echo "Stripping debug symbols..."
${TOOLCHAIN}-strip ${BUILD_DIR}/chronyd
${TOOLCHAIN}-strip ${BUILD_DIR}/chronyc
echo "✓ Binaries stripped"
echo ""

# Verify binaries
echo "=============================================="
echo "Build Summary"
echo "=============================================="
echo ""

echo "Binary information:"
file ${BUILD_DIR}/chronyd
file ${BUILD_DIR}/chronyc
echo ""

echo "Binary sizes:"
ls -lh ${BUILD_DIR}/chronyd | awk '{print "  chronyd: " $5}'
ls -lh ${BUILD_DIR}/chronyc | awk '{print "  chronyc: " $5}'
echo ""

echo "Output directory: ${BUILD_DIR}/"
echo ""
echo "=============================================="
echo "✓ Chrony built successfully for ARM v7"
echo "=============================================="
echo ""
echo "Next steps:"
echo "  1. Deploy to device:  make deploy-chrony"
echo "  2. Configure:         edit chrony.conf"
echo "  3. Start NTP server:  make start-chrony"
echo ""
