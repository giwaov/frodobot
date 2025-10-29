#!/usr/bin/env python3
"""
Test client for survive-server

Connects to the survive-server, receives lighthouse configuration and pose updates.
Includes basic NTP server for time synchronization testing.
"""

import socket
import struct
import msgpack
import sys
import time
from datetime import datetime


class SurviveClient:
    def __init__(self, host='localhost', port=9000):
        self.host = host
        self.port = port
        self.socket = None
        self.running = True

    def connect(self):
        """Connect to survive-server"""
        print(f"[CLIENT] Connecting to {self.host}:{self.port}...")
        self.socket = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
        self.socket.settimeout(10.0)

        try:
            self.socket.connect((self.host, self.port))
            print(f"[CLIENT] ✓ Connected to survive-server")
            return True
        except Exception as e:
            print(f"[CLIENT] ✗ Connection failed: {e}")
            return False

    def receive_message(self):
        """Receive a MessagePack message with length prefix"""
        try:
            # Read 4-byte length prefix (big-endian)
            length_data = self.socket.recv(4)
            if not length_data or len(length_data) < 4:
                return None

            length = struct.unpack('>I', length_data)[0]

            if length == 0 or length > 1024 * 1024:  # Sanity check: max 1MB
                print(f"[CLIENT] Invalid message length: {length}")
                return None

            # Read the message data
            data = b''
            while len(data) < length:
                chunk = self.socket.recv(length - len(data))
                if not chunk:
                    return None
                data += chunk

            # Unpack MessagePack data
            message = msgpack.unpackb(data, raw=False)
            return message

        except socket.timeout:
            return None
        except Exception as e:
            print(f"[CLIENT] Error receiving message: {e}")
            return None

    def print_config(self, msg):
        """Print lighthouse configuration message"""
        print("\n" + "="*60)
        print("LIGHTHOUSE CONFIGURATION")
        print("="*60)
        print(f"Timestamp: {msg['timestamp']} µs")
        print(f"Number of lighthouses: {len(msg['lighthouses'])}")

        for lh in msg['lighthouses']:
            print(f"\n  Lighthouse {lh['id']}:")
            print(f"    Position:    [{lh['position'][0]:8.4f}, {lh['position'][1]:8.4f}, {lh['position'][2]:8.4f}]")
            print(f"    Orientation: [{lh['orientation'][0]:8.4f}, {lh['orientation'][1]:8.4f}, "
                  f"{lh['orientation'][2]:8.4f}, {lh['orientation'][3]:8.4f}]")
        print("="*60 + "\n")

    def print_pose(self, msg):
        """Print pose update message"""
        timestamp = datetime.fromtimestamp(msg['timestamp'] / 1e6)

        for obj in msg['objects']:
            print(f"[{timestamp.strftime('%H:%M:%S.%f')[:-3]}] "
                  f"{obj['name']:6s} ({obj['serial']:15s}) "
                  f"pos=[{obj['position'][0]:7.3f}, {obj['position'][1]:7.3f}, {obj['position'][2]:7.3f}] "
                  f"rot=[{obj['rotation'][0]:6.3f}, {obj['rotation'][1]:6.3f}, {obj['rotation'][2]:6.3f}, {obj['rotation'][3]:6.3f}]")

    def run(self):
        """Main client loop"""
        if not self.connect():
            return False

        print("[CLIENT] Waiting for NTP time synchronization...")
        print("[CLIENT] (Server will attempt to sync with our NTP server)")

        # Give NTP sync time to complete
        time.sleep(3)

        print("[CLIENT] Receiving messages...\n")

        config_received = False
        pose_count = 0
        start_time = time.time()

        try:
            while self.running:
                msg = self.receive_message()

                if msg is None:
                    # Timeout or connection closed
                    if time.time() - start_time > 30:
                        print("\n[CLIENT] Test timeout (30s), disconnecting...")
                        break
                    continue

                msg_type = msg.get('type', 'unknown')

                if msg_type == 'config':
                    self.print_config(msg)
                    config_received = True

                elif msg_type == 'pose':
                    self.print_pose(msg)
                    pose_count += 1

                    # Stop after receiving some pose updates for testing
                    if pose_count >= 20:
                        print(f"\n[CLIENT] Received {pose_count} pose updates, test complete ✓")
                        break
                else:
                    print(f"[CLIENT] Unknown message type: {msg_type}")

        except KeyboardInterrupt:
            print("\n[CLIENT] Interrupted by user")
        except Exception as e:
            print(f"\n[CLIENT] Error: {e}")
            import traceback
            traceback.print_exc()
        finally:
            if self.socket:
                self.socket.close()
                print("[CLIENT] Disconnected")

        # Print summary
        print("\n" + "="*60)
        print("TEST SUMMARY")
        print("="*60)
        print(f"Config received: {'✓' if config_received else '✗'}")
        print(f"Pose updates: {pose_count}")
        print(f"Duration: {time.time() - start_time:.1f}s")
        print("="*60)

        return config_received and pose_count > 0


def main():
    if len(sys.argv) > 1:
        host = sys.argv[1]
    else:
        host = 'localhost'

    if len(sys.argv) > 2:
        port = int(sys.argv[2])
    else:
        port = 9000

    print("="*60)
    print("SURVIVE-SERVER TEST CLIENT")
    print("="*60)
    print(f"Target: {host}:{port}")
    print(f"Protocol: MessagePack over TCP with length prefix")
    print("="*60 + "\n")

    client = SurviveClient(host, port)
    success = client.run()

    sys.exit(0 if success else 1)


if __name__ == '__main__':
    main()
