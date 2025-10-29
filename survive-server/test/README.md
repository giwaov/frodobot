# Survive-Server Test Suite

Automated testing for the survive-server using Docker container with chrony NTP server.

## Overview

This test suite creates a Docker container that:
1. Runs chrony as an NTP server (simulating the rover's NTP service)
2. Runs a Python test client that connects to survive-server
3. Verifies NTP time synchronization
4. Receives and validates lighthouse configuration
5. Receives and displays pose updates
6. Reports test results

## Files

```
test/
├── client.py           # Python test client (MessagePack protocol)
├── Dockerfile          # Docker image with chrony + test client
├── run-test.sh         # Test orchestration script
└── README.md           # This file
```

## Prerequisites

```bash
# Docker must be installed
docker --version

# survive-server must be built
make build-survive-server
```

## Quick Start

```bash
# From project root
cd survive-server/test

# Build and run full test
./run-test.sh
```

The script will:
1. ✅ Check prerequisites
2. ✅ Build Docker image
3. ✅ Start survive-server (if not running)
4. ✅ Run test container
5. ✅ Display results

## Usage

### Basic Test

```bash
# Run test against localhost:9000 (default)
./run-test.sh
```

Expected output:
```
========================================
SURVIVE-SERVER TEST SUITE
========================================

Configuration:
  Project root: /home/user/frodobot
  Test directory: /home/user/frodobot/survive-server/test
  Server: host.docker.internal:9000
  Keep running: 0

✓ Docker is installed
✓ survive-server binary found

========================================
Building Docker Image
========================================

[+] Building 5.2s (11/11) FINISHED
✓ Docker image built successfully

========================================
Checking Server Status
========================================

✓ survive-server is running

========================================
Running Test Container
========================================

======================================
SURVIVE-SERVER TEST CONTAINER
======================================

[CHRONY] Starting NTP server...
[CHRONY] Started with PID 8
[NETWORK] Container IP address:
172.17.0.2

[CLIENT] Will connect to host.docker.internal:9000
[CLIENT] Waiting 5 seconds for server to be ready...

============================================================
SURVIVE-SERVER TEST CLIENT
============================================================
Target: host.docker.internal:9000
Protocol: MessagePack over TCP with length prefix
============================================================

[CLIENT] Connecting to host.docker.internal:9000...
[CLIENT] ✓ Connected to survive-server
[CLIENT] Waiting for NTP time synchronization...
[CLIENT] Receiving messages...

============================================================
LIGHTHOUSE CONFIGURATION
============================================================
Timestamp: 1730067890123456 µs
Number of lighthouses: 2

  Lighthouse 0:
    Position:    [  0.0000,   2.5000,   1.2000]
    Orientation: [  1.0000,   0.0000,   0.0000,   0.0000]

  Lighthouse 1:
    Position:    [  4.0000,   2.5000,   1.2000]
    Orientation: [  1.0000,   0.0000,   0.0000,   0.0000]
============================================================

[21:30:45.123] TR0    (LHR-12345678  ) pos=[ -0.123,  1.456,  0.789] rot=[ 0.998,  0.023, -0.045,  0.012]
[21:30:45.140] TR0    (LHR-12345678  ) pos=[ -0.124,  1.457,  0.788] rot=[ 0.998,  0.023, -0.045,  0.012]
...

[CLIENT] Received 20 pose updates, test complete ✓
[CLIENT] Disconnected

============================================================
TEST SUMMARY
============================================================
Config received: ✓
Pose updates: 20
Duration: 15.2s
============================================================

========================================
Test Result
========================================

✓ Test PASSED
```

### Advanced Options

```bash
# Test against specific host
./run-test.sh --host 192.168.1.100 --port 9000

# Keep container running for debugging
./run-test.sh --keep-running

# Only build Docker image (don't run test)
./run-test.sh --build-only

# Show help
./run-test.sh --help
```

## Manual Testing

### Build Docker Image

```bash
cd survive-server/test
docker build -t survive-test:latest .
```

### Run Container Manually

```bash
# Run with automatic server detection
docker run --rm \
    --network host \
    -e SERVER_HOST=host.docker.internal \
    -e SERVER_PORT=9000 \
    survive-test:latest

# Keep container running for interactive testing
docker run --rm -it \
    --network host \
    -e SERVER_HOST=host.docker.internal \
    -e SERVER_PORT=9000 \
    -e KEEP_RUNNING=1 \
    survive-test:latest
```

### Run Python Client Directly

```bash
# Install dependencies
pip3 install msgpack

# Run client
cd survive-server/test
python3 client.py localhost 9000
```

## Test Client Features

The Python test client (`client.py`) provides:

- **TCP Connection**: Connects to survive-server on specified host:port
- **Length-Prefixed Protocol**: Reads 4-byte big-endian length prefix
- **MessagePack Decoding**: Deserializes binary MessagePack data
- **Message Type Dispatch**: Handles 'config' and 'pose' message types
- **Formatted Output**: Pretty-prints lighthouse config and pose data
- **Test Summary**: Reports statistics (config received, pose count, duration)
- **Exit Codes**: Returns 0 on success, 1 on failure

## Chrony NTP Server

The Docker container runs chrony configured to:

- **Listen on UDP port 123** (standard NTP port)
- **Allow connections from all hosts** (`allow` directive)
- **Serve time without external sync** (`local stratum 10` directive)
- **Enable command port** for monitoring with `chronyc`

This simulates the NTP server running on the Frodobot rover.

### Verify NTP Server in Container

```bash
# Get container shell
docker exec -it survive-test-runner /bin/bash

# Check chrony status
chronyc tracking

# View sources
chronyc sources

# Check if serving time
chronyc clients
```

## Protocol Details

### Message Format

All messages use MessagePack serialization with a 4-byte length prefix:

```
[4 bytes: length (big-endian)] [length bytes: MessagePack data]
```

### Config Message

```json
{
    "type": "config",
    "timestamp": 1730067890123456,
    "lighthouses": [
        {
            "id": 0,
            "position": [x, y, z],
            "orientation": [qw, qx, qy, qz]
        }
    ]
}
```

### Pose Message

```json
{
    "type": "pose",
    "timestamp": 1730067890123456,
    "tracker_time": 12345678,
    "objects": [
        {
            "name": "TR0",
            "serial": "LHR-12345678",
            "position": [x, y, z],
            "rotation": [qw, qx, qy, qz],
            "velocity": [vx, vy, vz],
            "angular_velocity": [wx, wy, wz]
        }
    ]
}
```

## Troubleshooting

### Docker Build Fails

```bash
# Clear Docker cache and rebuild
docker system prune -a
cd survive-server/test
docker build --no-cache -t survive-test:latest .
```

### Cannot Connect to Server

```bash
# Check if server is running
pgrep -f survive-server

# Check server logs
./survive-server-ctl.sh logs

# Test connectivity from host
telnet localhost 9000
```

### NTP Sync Fails

```bash
# Check if chrony is running in container
docker exec -it survive-test-runner chronyc tracking

# Check NTP port accessibility from host
sudo tcpdump -i any port 123
```

### Test Times Out

Increase timeout in `client.py`:
```python
if time.time() - start_time > 30:  # Increase this value
```

## Integration with CI/CD

```bash
# Add to GitHub Actions / GitLab CI
./survive-server/test/run-test.sh || exit 1
```

## Development

### Modify Test Client

Edit `client.py` and rebuild:
```bash
docker build -t survive-test:latest .
./run-test.sh
```

### Change Chrony Configuration

Edit Dockerfile's chrony.conf section and rebuild.

### Add New Test Cases

Extend `client.py` with additional validation logic.

## Performance

- **Docker image size**: ~250 MB (Ubuntu + chrony + Python)
- **Container startup**: ~2-3 seconds
- **NTP sync attempt**: ~3 seconds (3 retries)
- **Test duration**: ~15-20 seconds (for 20 pose updates)

## References

- [survive-server README](../README.md)
- [MessagePack Python](https://msgpack.org/)
- [Chrony Documentation](https://chrony.tuxfamily.org/documentation.html)
- [Docker Documentation](https://docs.docker.com/)
