FROM ubuntu:20.04

# Prevent interactive prompts during build
ENV DEBIAN_FRONTEND=noninteractive

# Install chrony (NTP server) and Python dependencies
RUN apt-get update && apt-get install -y \
    chrony \
    python3 \
    python3-pip \
    iproute2 \
    iputils-ping \
    && rm -rf /var/lib/apt/lists/*

# Install Python dependencies for test client
RUN pip3 install msgpack

# Copy configuration files and scripts
COPY chrony.conf /etc/chrony/chrony.conf
COPY client.py /test/client.py
COPY start.sh /start.sh

# Make scripts executable
RUN chmod +x /test/client.py /start.sh

# Expose NTP port
EXPOSE 123/udp

# Run startup script
CMD ["/start.sh"]
