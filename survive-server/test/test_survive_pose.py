#!/usr/bin/env python3
"""
Test script to verify survive_pose data is present in WebSocket telemetry
"""
import asyncio
import websockets
import json

async def test_survive_pose():
    uri = "ws://192.168.11.1:3000/data"

    print("Connecting to WebSocket at", uri)

    try:
        async with websockets.connect(uri) as websocket:
            print("Connected! Waiting for data...")

            # Receive first message
            message = await websocket.recv()
            data = json.loads(message)

            # Check for survive and survive_pose fields
            has_survive = 'survive' in data
            has_survive_pose = 'survive_pose' in data

            print(f"\n=== WebSocket Data Check ===")
            print(f"Has 'survive' field: {has_survive}")
            print(f"Has 'survive_pose' field: {has_survive_pose}")

            if has_survive:
                survive = data['survive']
                print(f"\nSurvive Status:")
                print(f"  Connected: {survive.get('connected', False)}")
                print(f"  Tracked Objects: {survive.get('tracked_objects', 0)}")
                print(f"  Message Rate: {survive.get('message_rate', 0):.2f} msg/s")

            if has_survive_pose:
                pose = data['survive_pose']
                print(f"\nSurvive Pose Data:")
                print(f"  Has Data: {pose.get('has_data', False)}")

                if pose.get('has_data'):
                    print(f"  Timestamp: {pose.get('timestamp', 0)} µs")
                    print(f"  Tracker Time: {pose.get('tracker_time', 0)} ticks")
                    print(f"  Tracker Time (µs): {pose.get('tracker_time_us', 0):.2f} µs")

                    obj = pose.get('object', {})
                    print(f"\n  Object:")
                    print(f"    Name: {obj.get('name', 'N/A')}")
                    print(f"    Serial: {obj.get('serial', 'N/A')}")
                    print(f"    Position: {obj.get('position', [0,0,0])}")
                    print(f"    Rotation: {obj.get('rotation', [0,0,0,0])}")
                    print(f"    Velocity: {obj.get('velocity', [0,0,0])}")
                else:
                    print("  No pose data available yet")

            print("\n=== Test Complete ===")

    except Exception as e:
        print(f"Error: {e}")

if __name__ == "__main__":
    asyncio.run(test_survive_pose())
