# Dockerfile for cross-compiling camera-daemon to ARM with uClibc
FROM ubuntu:20.04

# Prevent interactive prompts
ENV DEBIAN_FRONTEND=noninteractive

# Install build tools and wget
RUN apt-get update && apt-get install -y \
    cmake \
    make \
    file \
    wget \
    xz-utils \
    && rm -rf /var/lib/apt/lists/*

# Download and install Bootlin ARMv7 uClibc toolchain
# Using armv7-eabihf (hard float) toolchain with uClibc
RUN cd /opt && \
    wget -q https://toolchains.bootlin.com/downloads/releases/toolchains/armv7-eabihf/tarballs/armv7-eabihf--uclibc--stable-2024.02-1.tar.bz2 && \
    tar xf armv7-eabihf--uclibc--stable-2024.02-1.tar.bz2 && \
    rm armv7-eabihf--uclibc--stable-2024.02-1.tar.bz2

# Add toolchain to PATH
ENV PATH="/opt/armv7-eabihf--uclibc--stable-2024.02-1/bin:${PATH}"

# Set up working directory
WORKDIR /build

# The actual build will be done via docker run with volume mounts
CMD ["/bin/bash"]
