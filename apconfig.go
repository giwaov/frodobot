package main

import (
	"bufio"
	"fmt"
	"io/ioutil"
	"os"
	"os/exec"
	"strings"
	"sync"
)

const (
	hostapdConfigPath       = "/tmp/hostapd.conf"
	hostapdConfigBackupPath = "/etc/hostapd.conf"
)

// APConfig represents WiFi Access Point configuration
type APConfig struct {
	SSID     string `json:"ssid"`
	Password string `json:"password"`
}

var (
	currentAPConfig APConfig
	apConfigMutex   sync.RWMutex
)

// LoadAPConfig reads the current hostapd configuration
func LoadAPConfig() (*APConfig, error) {
	apConfigMutex.RLock()
	defer apConfigMutex.RUnlock()

	config := &APConfig{
		SSID:     "frodobot",
		Password: "12345678",
	}

	// Try to read from runtime config first, fall back to backup
	configPath := hostapdConfigPath
	if _, err := os.Stat(configPath); os.IsNotExist(err) {
		configPath = hostapdConfigBackupPath
	}

	file, err := os.Open(configPath)
	if err != nil {
		// Return default config if file doesn't exist
		return config, nil
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())

		// Skip comments and empty lines
		if strings.HasPrefix(line, "#") || line == "" {
			continue
		}

		// Parse key=value pairs
		parts := strings.SplitN(line, "=", 2)
		if len(parts) != 2 {
			continue
		}

		key := strings.TrimSpace(parts[0])
		value := strings.TrimSpace(parts[1])

		switch key {
		case "ssid":
			config.SSID = value
		case "wpa_passphrase":
			config.Password = value
		}
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("error reading hostapd config: %v", err)
	}

	return config, nil
}

// SaveAPConfig updates the hostapd configuration and restarts hostapd
func SaveAPConfig(config *APConfig) error {
	apConfigMutex.Lock()
	defer apConfigMutex.Unlock()

	// Validate inputs
	if config.SSID == "" {
		return fmt.Errorf("SSID cannot be empty")
	}
	if len(config.SSID) > 32 {
		return fmt.Errorf("SSID must be 32 characters or less")
	}
	if len(config.Password) < 8 || len(config.Password) > 63 {
		return fmt.Errorf("Password must be between 8 and 63 characters")
	}

	// Read the current config file as a template
	configPath := hostapdConfigPath
	if _, err := os.Stat(configPath); os.IsNotExist(err) {
		configPath = hostapdConfigBackupPath
	}

	data, err := ioutil.ReadFile(configPath)
	if err != nil {
		return fmt.Errorf("failed to read hostapd config: %v", err)
	}

	// Parse and update the configuration
	lines := strings.Split(string(data), "\n")
	var newLines []string

	ssidUpdated := false
	passwordUpdated := false

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)

		// Skip comments and empty lines as-is
		if strings.HasPrefix(trimmed, "#") || trimmed == "" {
			newLines = append(newLines, line)
			continue
		}

		// Parse key=value pairs
		parts := strings.SplitN(trimmed, "=", 2)
		if len(parts) != 2 {
			newLines = append(newLines, line)
			continue
		}

		key := strings.TrimSpace(parts[0])

		switch key {
		case "ssid":
			newLines = append(newLines, fmt.Sprintf("ssid=%s", config.SSID))
			ssidUpdated = true
		case "wpa_passphrase":
			newLines = append(newLines, fmt.Sprintf("wpa_passphrase=%s", config.Password))
			passwordUpdated = true
		default:
			newLines = append(newLines, line)
		}
	}

	// Add missing fields if not found in config
	if !ssidUpdated {
		newLines = append(newLines, fmt.Sprintf("ssid=%s", config.SSID))
	}
	if !passwordUpdated {
		newLines = append(newLines, fmt.Sprintf("wpa_passphrase=%s", config.Password))
	}

	// Write updated configuration
	newConfig := strings.Join(newLines, "\n")
	if err := ioutil.WriteFile(hostapdConfigPath, []byte(newConfig), 0644); err != nil {
		return fmt.Errorf("failed to write hostapd config: %v", err)
	}

	// Restart hostapd to apply changes
	if err := restartHostapd(); err != nil {
		return fmt.Errorf("failed to restart hostapd: %v", err)
	}

	// Update cached config
	currentAPConfig = *config

	return nil
}

// restartHostapd restarts the hostapd service
func restartHostapd() error {
	// Use the init script to restart hostapd
	cmd := exec.Command("/etc/init.d/S82hostapd", "restart")
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("failed to restart hostapd: %v, output: %s", err, string(output))
	}

	return nil
}

// InitAPConfig loads the initial AP configuration
func InitAPConfig() {
	config, err := LoadAPConfig()
	if err != nil {
		fmt.Printf("Warning: Failed to load AP config: %v\n", err)
		return
	}

	apConfigMutex.Lock()
	currentAPConfig = *config
	apConfigMutex.Unlock()

	fmt.Printf("AP Configuration loaded: SSID=%s\n", config.SSID)
}

// GetCurrentAPConfig returns the cached AP configuration
func GetCurrentAPConfig() APConfig {
	apConfigMutex.RLock()
	defer apConfigMutex.RUnlock()
	return currentAPConfig
}
