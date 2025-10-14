// +build ignore

package main

import (
	"fmt"
	"log"

	"frodobot-server/camera"
)

func main() {
	// Create IPC client
	client := camera.NewIPCClient("/tmp/frodo-camera.sock")

	// Connect to daemon
	fmt.Println("Connecting to camera daemon...")
	if err := client.Connect(); err != nil {
		log.Fatalf("Failed to connect: %v", err)
	}
	defer client.Close()

	fmt.Println("Connected successfully!")

	// Test 1: Get status
	fmt.Println("\n=== Test 1: Get Status ===")
	status, err := client.GetStatus()
	if err != nil {
		log.Fatalf("Failed to get status: %v", err)
	}

	fmt.Printf("Running: %v\n", status.Running)
	fmt.Printf("Streams: %d\n", len(status.Streams))
	for _, stream := range status.Streams {
		fmt.Printf("  Stream %d: %s (active: %v)\n", stream.ID, stream.URL, stream.Active)
	}

	// Test 2: Get metrics
	fmt.Println("\n=== Test 2: Get Metrics ===")
	metrics, err := client.GetMetrics()
	if err != nil {
		log.Fatalf("Failed to get metrics: %v", err)
	}

	for _, stream := range metrics.Streams {
		fmt.Printf("  Stream %d: %.1f FPS, %d kbps, %d dropped frames\n",
			stream.ID, stream.FPS, stream.Bitrate, stream.DroppedFrames)
	}

	fmt.Println("\n=== All tests passed! ===")
}
