cmake_minimum_required(VERSION 3.10)
project(survive-server VERSION 1.0.0 LANGUAGES C CXX)

set(CMAKE_CXX_STANDARD 17)
set(CMAKE_CXX_STANDARD_REQUIRED ON)
set(CMAKE_C_STANDARD 11)

# Find dependencies
find_package(PkgConfig REQUIRED)

# Find libsurvive - look in the parent lib directory
set(LIBSURVIVE_DIR "${CMAKE_SOURCE_DIR}/../lib/libsurvive")
set(LIBSURVIVE_BIN_DIR "${LIBSURVIVE_DIR}/bin")
if(EXISTS "${LIBSURVIVE_DIR}/include")
    message(STATUS "Found libsurvive at: ${LIBSURVIVE_DIR}")
    include_directories("${LIBSURVIVE_DIR}/include")
    include_directories("${LIBSURVIVE_DIR}/redist")
    include_directories("${LIBSURVIVE_DIR}/libs/cnmatrix/include")
    link_directories("${LIBSURVIVE_BIN_DIR}")
else()
    message(FATAL_ERROR "libsurvive not found at ${LIBSURVIVE_DIR}. Please build libsurvive first.")
endif()

# Find msgpack
pkg_check_modules(MSGPACK REQUIRED msgpack)
include_directories(${MSGPACK_INCLUDE_DIRS})
link_directories(${MSGPACK_LIBRARY_DIRS})

# Pthread for threading
find_package(Threads REQUIRED)

# Source files
set(SOURCES
    src/main.cpp
    src/server.cpp
    src/ntp_sync.cpp
    src/pose_handler.cpp
)

# Headers
set(HEADERS
    src/server.h
    src/ntp_sync.h
    src/pose_handler.h
    src/protocol.h
)

# Executable
add_executable(survive-server ${SOURCES} ${HEADERS})

# Link libraries
target_link_libraries(survive-server
    survive
    ${MSGPACK_LIBRARIES}
    Threads::Threads
)

# Compiler warnings
target_compile_options(survive-server PRIVATE
    -Wall
    -Wextra
    -Wpedantic
)

# Install target
install(TARGETS survive-server DESTINATION bin)

# Print configuration
message(STATUS "C++ Compiler: ${CMAKE_CXX_COMPILER}")
message(STATUS "C Compiler: ${CMAKE_C_COMPILER}")
message(STATUS "Build type: ${CMAKE_BUILD_TYPE}")
