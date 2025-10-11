package main

import (
	"fmt"
	"log"
	"os"
	"time"

	"github.com/tarm/serial"
)

func main() {
	// Open serial port
	config := &serial.Config{
		Name:        "/dev/ttyS0",
		Baud:        115200,
		ReadTimeout: time.Second * 1,
	}

	port, err := serial.OpenPort(config)
	if err != nil {
		log.Fatal(err)
	}
	defer port.Close()

	fmt.Println("Reading UCP telemetry from /dev/ttyS0...")
	fmt.Println("Press Ctrl+C to stop")
	fmt.Println()

	packetCount := 0
	for {
		telem, err := ReadUCPPacket(port)
		if err != nil {
			// Skip errors and keep trying
			continue
		}

		packetCount++
		fmt.Printf("\n=== Packet #%d ===\n", packetCount)
		fmt.Printf("Voltage: %.2fV\n", telem.GetVoltage())
		fmt.Printf("RPM: [%d, %d, %d, %d]\n", telem.RPM[0], telem.RPM[1], telem.RPM[2], telem.RPM[3])

		ax, ay, az := telem.GetAccelG()
		fmt.Printf("Accel: [%.3fg, %.3fg, %.3fg]\n", ax, ay, az)

		gx, gy, gz := telem.GetGyroDPS()
		fmt.Printf("Gyro: [%.2f°/s, %.2f°/s, %.2f°/s]\n", gx, gy, gz)

		mx, my, mz := telem.GetMagUT()
		fmt.Printf("Mag: [%.2fμT, %.2fμT, %.2fμT]\n", mx, my, mz)

		// Only show first 10 packets for testing
		if packetCount >= 10 {
			break
		}
	}

	fmt.Println("\nTest complete!")
}
