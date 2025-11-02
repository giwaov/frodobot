cmake_minimum_required(VERSION 3.13)
project(frodo-control VERSION 1.0.0 LANGUAGES CXX)

set(CMAKE_CXX_STANDARD 17)
set(CMAKE_CXX_STANDARD_REQUIRED ON)
set(CMAKE_CXX_EXTENSIONS OFF)

# Options
option(BUILD_FOR_ARM "Build for ARM device" ON)

# Note: For ARM cross-compilation, use the arm-toolchain.cmake file
# with: cmake .. -DCMAKE_TOOLCHAIN_FILE=../arm-toolchain.cmake
# The toolchain file handles all compiler and sysroot settings

# Find packages
find_package(Threads REQUIRED)

# WPILib dependencies - use find_package to find them
find_package(wpilib REQUIRED)
find_package(wpilibc REQUIRED)
find_package(wpiutil REQUIRED)
find_package(wpimath REQUIRED)
find_package(wpinet REQUIRED)
find_package(ntcore REQUIRED)
find_package(hal REQUIRED)

# JSON library (nlohmann/json - header-only)
include(FetchContent)
FetchContent_Declare(
    json
    GIT_REPOSITORY https://github.com/nlohmann/json.git
    GIT_TAG v3.11.3
)
FetchContent_MakeAvailable(json)

# IXWebSocket for WebSocket client (modern, actively maintained)
FetchContent_Declare(
    ixwebsocket
    GIT_REPOSITORY https://github.com/machinezone/IXWebSocket.git
    GIT_TAG v11.4.5
)
set(USE_TLS OFF CACHE BOOL "Disable TLS for simpler build")
set(USE_ZLIB ON CACHE BOOL "Enable compression")
FetchContent_MakeAvailable(ixwebsocket)

# Add include directories
include_directories(
    ${CMAKE_CURRENT_SOURCE_DIR}/include
)

# Source files
set(SOURCES
    src/main.cpp
    src/webserver_client.cpp
    src/differential_drive_controller.cpp
)

# Executable
add_executable(frodo-control ${SOURCES})

# Link libraries
target_link_libraries(frodo-control
    wpilibc
    wpimath
    wpiutil
    wpinet
    ntcore
    hal
    ixwebsocket
    Threads::Threads
    nlohmann_json::nlohmann_json
)

# Compiler flags
target_compile_options(frodo-control PRIVATE
    -Wall
    -Wextra
    -Wpedantic
    -O2
)

# Install
install(TARGETS frodo-control DESTINATION bin)

# Print configuration
message(STATUS "")
message(STATUS "=== Frodo Control Configuration ===")
message(STATUS "Build type: ${CMAKE_BUILD_TYPE}")
message(STATUS "C++ standard: ${CMAKE_CXX_STANDARD}")
message(STATUS "Cross-compile for ARM: ${BUILD_FOR_ARM}")
if(BUILD_FOR_ARM)
    message(STATUS "ARM C compiler: ${CMAKE_C_COMPILER}")
    message(STATUS "ARM C++ compiler: ${CMAKE_CXX_COMPILER}")
endif()
message(STATUS "====================================")
message(STATUS "")
