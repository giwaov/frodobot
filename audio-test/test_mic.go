package main

import (
	"encoding/binary"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/go-audio/audio"
	"github.com/go-audio/wav"
	"github.com/yobert/alsa"
)

func main() {
	var outputFile string
	flag.StringVar(&outputFile, "o", "/tmp/test_recording.wav", "Output WAV file path")
	flag.Parse()

	fmt.Println("=== Microphone Test ===")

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

	// Find capture device
	var captureDevice *alsa.Device
	for _, card := range cards {
		fmt.Printf("Card: %s\n", card)
		devices, err := card.Devices()
		if err != nil {
			fmt.Printf("  Error listing devices: %v\n", err)
			continue
		}

		for _, device := range devices {
			if device.Type == alsa.PCM && device.Record {
				captureDevice = device
				fmt.Printf("  Found capture device: %s\n", device)
				break
			}
		}
		if captureDevice != nil {
			break
		}
	}

	if captureDevice == nil {
		fmt.Println("No capture device found")
		os.Exit(1)
	}

	// Open capture device
	fmt.Println("\nOpening capture device...")
	err = captureDevice.Open()
	if err != nil {
		fmt.Printf("Error opening capture device: %v\n", err)
		os.Exit(1)
	}
	defer captureDevice.Close()

	// Configure capture
	fmt.Println("Negotiating parameters...")

	_, err = captureDevice.NegotiateChannels(2)
	if err != nil {
		fmt.Printf("Error setting channels: %v\n", err)
		os.Exit(1)
	}

	_, err = captureDevice.NegotiateRate(16000)
	if err != nil {
		fmt.Printf("Error setting rate: %v\n", err)
		os.Exit(1)
	}

	_, err = captureDevice.NegotiateFormat(alsa.S16_LE)
	if err != nil {
		fmt.Printf("Error setting format: %v\n", err)
		os.Exit(1)
	}

	// Set buffer size
	_, err = captureDevice.NegotiateBufferSize(4096)
	if err != nil {
		fmt.Printf("Error setting buffer size: %v\n", err)
		os.Exit(1)
	}

	// Prepare device
	err = captureDevice.Prepare()
	if err != nil {
		fmt.Printf("Error preparing device: %v\n", err)
		os.Exit(1)
	}

	fmt.Println("✓ Device configured and ready")

	// Create buffer for 3 seconds of audio
	duration := 3 * time.Second
	buf := captureDevice.NewBufferDuration(duration)

	fmt.Printf("\nCapturing audio for %.0f seconds (%d bytes)...\n", duration.Seconds(), len(buf.Data))

	startTime := time.Now()
	err = captureDevice.Read(buf.Data)
	if err != nil {
		fmt.Printf("Read error: %v\n", err)
		os.Exit(1)
	}
	elapsed := time.Since(startTime)

	// Analyze captured audio
	maxAmplitude := int16(0)
	sampleCount := len(buf.Data) / 4 // 4 bytes per frame (2 channels * 2 bytes per S16_LE sample)

	for i := 0; i < len(buf.Data)-1; i += 2 {
		sample := int16(binary.LittleEndian.Uint16(buf.Data[i:]))
		if sample < 0 {
			sample = -sample
		}
		if sample > maxAmplitude {
			maxAmplitude = sample
		}
	}

	fmt.Printf("\n✓ Captured %d frames in %.2f seconds\n", sampleCount, elapsed.Seconds())
	fmt.Printf("✓ Max amplitude: %d (%.1f%% of max)\n", maxAmplitude, float64(maxAmplitude)/327.67)

	if maxAmplitude < 100 {
		fmt.Println("⚠ Warning: Very low audio level detected. Check if microphone is working.")
	} else {
		fmt.Println("✓ Microphone appears to be working!")
	}

	// Save to WAV file
	fmt.Printf("\nSaving recording to %s...\n", outputFile)
	err = saveWAV(buf, outputFile)
	if err != nil {
		fmt.Printf("Error saving WAV: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("✓ Recording saved to %s\n", outputFile)
}

func saveWAV(recording alsa.Buffer, filename string) error {
	of, err := os.Create(filename)
	if err != nil {
		return err
	}
	defer of.Close()

	var sampleBytes int
	switch recording.Format.SampleFormat {
	case alsa.S32_LE:
		sampleBytes = 4
	case alsa.S16_LE:
		sampleBytes = 2
	default:
		return fmt.Errorf("Unhandled ALSA format %v", recording.Format.SampleFormat)
	}

	// WAV format 1 = PCM
	wavFormat := 1
	enc := wav.NewEncoder(of, recording.Format.Rate, sampleBytes*8, recording.Format.Channels, wavFormat)

	sampleCount := len(recording.Data) / sampleBytes
	data := make([]int, sampleCount)

	format := &audio.Format{
		NumChannels: recording.Format.Channels,
		SampleRate:  recording.Format.Rate,
	}

	// Convert to int slice for go-audio/wav
	var off int
	switch recording.Format.SampleFormat {
	case alsa.S32_LE:
		inc := binary.Size(uint32(0))
		for i := 0; i < sampleCount; i++ {
			data[i] = int(binary.LittleEndian.Uint32(recording.Data[off:]))
			off += inc
		}
	case alsa.S16_LE:
		inc := binary.Size(uint16(0))
		for i := 0; i < sampleCount; i++ {
			data[i] = int(binary.LittleEndian.Uint16(recording.Data[off:]))
			off += inc
		}
	default:
		return fmt.Errorf("Unhandled ALSA format %v", recording.Format.SampleFormat)
	}

	intBuf := &audio.IntBuffer{Data: data, Format: format, SourceBitDepth: sampleBytes * 8}

	if err := enc.Write(intBuf); err != nil {
		return err
	}

	if err := enc.Close(); err != nil {
		return err
	}

	return nil
}
