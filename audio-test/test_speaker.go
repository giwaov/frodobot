package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"time"

	"github.com/yobert/alsa"
)

func main() {
	fmt.Println("=== Speaker Test ===")

	// Open ALSA cards
	cards, err := alsa.OpenCards()
	if err != nil {
		fmt.Printf("Error opening ALSA cards: %v\n", err)
		os.Exit(1)
	}
	defer alsa.CloseCards(cards)

	if len(cards) == 0 {
		fmt.Println("No ALSA cards found")
		os.Exit(1)
	}

	fmt.Printf("Found %d ALSA card(s)\n", len(cards))

	// Find playback device
	var playbackDevice *alsa.Device
	for _, card := range cards {
		fmt.Printf("Card: %s\n", card)
		devices, err := card.Devices()
		if err != nil {
			fmt.Printf("  Error listing devices: %v\n", err)
			continue
		}

		for _, device := range devices {
			if device.Type == alsa.PCM && device.Play {
				playbackDevice = device
				fmt.Printf("  Found playback device: %s\n", device)
				break
			}
		}
		if playbackDevice != nil {
			break
		}
	}

	if playbackDevice == nil {
		fmt.Println("No playback device found")
		os.Exit(1)
	}

	// Open playback device
	fmt.Println("\nOpening playback device...")
	err = playbackDevice.Open()
	if err != nil {
		fmt.Printf("Error opening playback device: %v\n", err)
		os.Exit(1)
	}
	defer playbackDevice.Close()

	// Configure playback
	fmt.Println("Negotiating parameters...")

	channels, err := playbackDevice.NegotiateChannels(1, 2)
	if err != nil {
		fmt.Printf("Error setting channels: %v\n", err)
		os.Exit(1)
	}

	rate, err := playbackDevice.NegotiateRate(16000)
	if err != nil {
		fmt.Printf("Error setting rate: %v\n", err)
		os.Exit(1)
	}

	format, err := playbackDevice.NegotiateFormat(alsa.S16_LE, alsa.S32_LE)
	if err != nil {
		fmt.Printf("Error setting format: %v\n", err)
		os.Exit(1)
	}

	periodSize, err := playbackDevice.NegotiatePeriodSize(2048)
	if err != nil {
		fmt.Printf("Error setting period size: %v\n", err)
		os.Exit(1)
	}

	_, err = playbackDevice.NegotiateBufferSize(periodSize * 2)
	if err != nil {
		fmt.Printf("Error setting buffer size: %v\n", err)
		os.Exit(1)
	}

	// Prepare device
	err = playbackDevice.Prepare()
	if err != nil {
		fmt.Printf("Error preparing device: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("✓ Device configured: %d channels, %d Hz, format=%v, period=%d\n",
		channels, rate, format, periodSize)

	// Play 2 seconds of 1000 Hz tone
	frequency := 1000.0
	duration := 2 * time.Second

	fmt.Printf("\nPlaying %.0f Hz test tone for %.0f seconds...\n", frequency, duration.Seconds())

	t := 0.0
	for t < duration.Seconds() {
		var buf bytes.Buffer

		for i := 0; i < periodSize; i++ {
			v := math.Sin(t * 2 * math.Pi * frequency)
			v *= 0.3 // 30% volume

			switch format {
			case alsa.S16_LE:
				sample := int16(v * math.MaxInt16)
				for c := 0; c < channels; c++ {
					binary.Write(&buf, binary.LittleEndian, sample)
				}

			case alsa.S32_LE:
				sample := int32(v * math.MaxInt32)
				for c := 0; c < channels; c++ {
					binary.Write(&buf, binary.LittleEndian, sample)
				}

			default:
				fmt.Printf("Unhandled sample format: %v\n", format)
				os.Exit(1)
			}

			t += 1.0 / float64(rate)
		}

		if err := playbackDevice.Write(buf.Bytes(), periodSize); err != nil {
			fmt.Printf("Write error: %v\n", err)
			os.Exit(1)
		}
	}

	// Wait for playback to complete
	time.Sleep(500 * time.Millisecond)

	fmt.Println("\n✓ Speaker test complete!")
	fmt.Println("Did you hear the test tone? (1000 Hz beep)")
}
