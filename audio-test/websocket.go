
// runMicTest executes the microphone test utility and returns the recorded audio as base64
func runMicTest() (string, error) {
	// Run test_mic binary
	cmd := exec.Command("/tmp/test_mic")
	output, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("test_mic failed: %v, output: %s", err, string(output))
	}

	log.Printf("Microphone test output: %s", string(output))

	// Read the generated WAV file
	audioBytes, err := os.ReadFile("/tmp/test_recording.wav")
	if err != nil {
		return "", fmt.Errorf("failed to read recording: %v", err)
	}

	// Encode as base64
	encoded := base64.StdEncoding.EncodeToString(audioBytes)
	return encoded, nil
}

// runSpeakerTest executes the speaker test utility
func runSpeakerTest() error {
	// Run test_speaker binary
	cmd := exec.Command("/tmp/test_speaker")
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("test_speaker failed: %v, output: %s", err, string(output))
	}

	log.Printf("Speaker test output: %s", string(output))
	return nil
}
