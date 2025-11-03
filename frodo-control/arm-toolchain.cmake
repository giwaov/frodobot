# ARM cross-compilation toolchain file
set(CMAKE_SYSTEM_NAME Linux)
set(CMAKE_SYSTEM_PROCESSOR arm)

# Specify the cross compiler
set(CMAKE_C_COMPILER /usr/bin/arm-linux-gnueabihf-gcc-10)
set(CMAKE_CXX_COMPILER /usr/bin/arm-linux-gnueabihf-g++-10)

# Where to find libraries and headers
set(CMAKE_FIND_ROOT_PATH /home/johnathan/devel/frodobot/arm-sysroot)
set(CMAKE_PREFIX_PATH /home/johnathan/devel/frodobot/arm-sysroot)

# Adjust the default behavior of the FIND_XXX() commands:
# search headers and libraries in the target environment
set(CMAKE_FIND_ROOT_PATH_MODE_LIBRARY ONLY)
set(CMAKE_FIND_ROOT_PATH_MODE_INCLUDE ONLY)

# Search programs in the host environment
set(CMAKE_FIND_ROOT_PATH_MODE_PROGRAM NEVER)

# Static linking with dynamic pthread (uClibc compatibility)
# Link everything statically except libc/pthread which must match kernel ABI
set(CMAKE_EXE_LINKER_FLAGS "-static-libgcc -static-libstdc++ -pthread -Wl,--whole-archive -lpthread -Wl,--no-whole-archive")
set(BUILD_SHARED_LIBS OFF)
