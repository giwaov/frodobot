cmake_minimum_required(VERSION 3.13)
project(camera-daemon VERSION 1.0.0 LANGUAGES C CXX)

# Set C++ standard
set(CMAKE_CXX_STANDARD 11)
set(CMAKE_CXX_STANDARD_REQUIRED ON)
set(CMAKE_C_STANDARD 99)

# Include local headers
include_directories(
    ${CMAKE_CURRENT_SOURCE_DIR}/include
)

# Include Rockchip headers (add after TOOLCHAIN_ROOT is defined below)
# This will be added after TOOLCHAIN_ROOT is set

# Rockchip library paths
# Set via TOOLCHAIN_ROOT environment variable or toolchain file
if(DEFINED ENV{TOOLCHAIN_ROOT})
    set(TOOLCHAIN_ROOT $ENV{TOOLCHAIN_ROOT})
elseif(NOT DEFINED TOOLCHAIN_ROOT)
    set(TOOLCHAIN_ROOT /build/earth-rover-mini/Software/Linux/toolchain)
endif()

message(STATUS "TOOLCHAIN_ROOT: ${TOOLCHAIN_ROOT}")
message(STATUS "Library directory: ${TOOLCHAIN_ROOT}/media/lib")

# Include Rockchip headers
include_directories(${TOOLCHAIN_ROOT}/media/include)

link_directories(${TOOLCHAIN_ROOT}/media/lib)

# Define RKAIQ for ISP support
add_definitions(-DRKAIQ)

# Source files
set(SOURCES
    src/main.cpp
    src/camera_manager.cpp
    src/rtsp_manager.cpp
    src/ipc_server.cpp
    src/cJSON.c
)

# Create executable
add_executable(camera-daemon ${SOURCES})

# Add linker flags for runtime linking
# Allow unresolved symbols - they'll be resolved at runtime on device
# This is needed because static libs were built with different uClibc version
set_target_properties(camera-daemon PROPERTIES
    LINK_FLAGS "-Wl,-rpath-link,${TOOLCHAIN_ROOT}/media/lib -Wl,-rpath,/oem/usr/lib -Wl,--warn-unresolved-symbols -Wl,--noinhibit-exec"
)

# Link libraries with full paths
# Note: Using uClibc toolchain so static libraries should work now
target_link_libraries(camera-daemon
    pthread
    # Rockchip full toolkit (includes RK_MPI_* symbols at runtime)
    ${TOOLCHAIN_ROOT}/media/lib/librockit_full.so
    # Rockchip Media Processing Platform
    ${TOOLCHAIN_ROOT}/media/lib/librockchip_mpp.so
    # Rockchip AIQ (Auto Image Quality)
    ${TOOLCHAIN_ROOT}/media/lib/librkaiq.so
    # Static helper libraries (have uClibc incompatibilities but needed for symbols)
    ${TOOLCHAIN_ROOT}/media/lib/libsample_comm.a
    ${TOOLCHAIN_ROOT}/media/lib/librtsp.a
    # System libraries
    dl
    m
)

# Install target
install(TARGETS camera-daemon
    RUNTIME DESTINATION bin
)

# Print build configuration
message(STATUS "==========================================")
message(STATUS "Camera Daemon Build Configuration")
message(STATUS "==========================================")
message(STATUS "Build type: ${CMAKE_BUILD_TYPE}")
message(STATUS "C++ standard: ${CMAKE_CXX_STANDARD}")
message(STATUS "Toolchain dir: ${TOOLCHAIN_DIR}")
message(STATUS "==========================================")
