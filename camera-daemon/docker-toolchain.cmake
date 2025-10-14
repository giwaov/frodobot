set(CMAKE_SYSTEM_NAME Linux)
set(CMAKE_SYSTEM_PROCESSOR arm)

# Use Bootlin uClibc ARM cross-compiler in Docker
set(CMAKE_C_COMPILER arm-buildroot-linux-uclibcgnueabihf-gcc)
set(CMAKE_CXX_COMPILER arm-buildroot-linux-uclibcgnueabihf-g++)

# Rockchip media libraries location (mounted from host)
set(TOOLCHAIN_ROOT /build/earth-rover-mini/Software/Linux/toolchain)

# Include and library paths for Rockchip libraries
include_directories(
    ${TOOLCHAIN_ROOT}/media/include
    ${TOOLCHAIN_ROOT}/media/include/sample_comm
    ${TOOLCHAIN_ROOT}/media/include/rkaiq
    ${TOOLCHAIN_ROOT}/media/include/rkaiq/algos
    ${TOOLCHAIN_ROOT}/media/include/rkaiq/uAPI2
    ${TOOLCHAIN_ROOT}/media/include/rkaiq/common
    ${TOOLCHAIN_ROOT}/media/include/rkaiq/xcore
    ${TOOLCHAIN_ROOT}/media/include/rkaiq/xcore/base
    ${TOOLCHAIN_ROOT}/media/include/rkaiq/iq_parser
    ${TOOLCHAIN_ROOT}/media/include/rkaiq/iq_parser_v2
)

link_directories(
    ${TOOLCHAIN_ROOT}/media/lib
)

set(CMAKE_FIND_ROOT_PATH_MODE_PROGRAM NEVER)
set(CMAKE_FIND_ROOT_PATH_MODE_LIBRARY ONLY)
set(CMAKE_FIND_ROOT_PATH_MODE_INCLUDE ONLY)
set(CMAKE_FIND_ROOT_PATH_MODE_PACKAGE ONLY)
