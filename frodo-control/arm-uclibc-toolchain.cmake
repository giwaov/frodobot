# ARM uClibc cross-compilation toolchain file
set(CMAKE_SYSTEM_NAME Linux)
set(CMAKE_SYSTEM_PROCESSOR arm)

# Toolchain location
set(UCLIBC_TOOLCHAIN /home/johnathan/devel/frodobot/toolchains/armv7-eabihf--uclibc--stable-2024.02-1)

# Specify the cross compiler
set(CMAKE_C_COMPILER ${UCLIBC_TOOLCHAIN}/bin/arm-buildroot-linux-uclibcgnueabihf-gcc)
set(CMAKE_CXX_COMPILER ${UCLIBC_TOOLCHAIN}/bin/arm-buildroot-linux-uclibcgnueabihf-g++)

# Where to find libraries and headers
set(CMAKE_FIND_ROOT_PATH /home/johnathan/devel/frodobot/arm-sysroot-uclibc)
set(CMAKE_PREFIX_PATH /home/johnathan/devel/frodobot/arm-sysroot-uclibc)

# Adjust the default behavior of the FIND_XXX() commands:
# search headers and libraries in the target environment
set(CMAKE_FIND_ROOT_PATH_MODE_LIBRARY ONLY)
set(CMAKE_FIND_ROOT_PATH_MODE_INCLUDE ONLY)

# Search programs in the host environment
set(CMAKE_FIND_ROOT_PATH_MODE_PROGRAM NEVER)

# Static linking with dynamic pthread (uClibc compatibility)
set(CMAKE_EXE_LINKER_FLAGS "-static-libgcc -static-libstdc++ -pthread")
set(BUILD_SHARED_LIBS OFF)
