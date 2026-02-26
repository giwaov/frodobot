package main

import (
	"bufio"
	"fmt"
	"io/ioutil"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	wpaSupplicantConf     = "/userdata/wpa_supplicant.conf"
	wpaSupplicantConfBak  = "/etc/wpa_supplicant.conf"
	wifiInterface         = "wlan0"
)

// WiFiNetwork represents a scanned WiFi network
type WiFiNetwork struct {
	SSID      string `json:"ssid"`
	BSSID     string `json:"bssid"`
	Frequency int    `json:"frequency"`
	Signal    int    `json:"signal"`        // Signal strength in dBm (-100 to 0)
	Quality   int    `json:"quality"`       // Signal quality 0-100%
	Flags     string `json:"flags"`         // Security flags (WPA2, WPA, WEP, etc.)
	IsSecure  bool   `json:"is_secure"`     // Whether network requires password
}

// WiFiStatus represents current WiFi connection status
type WiFiStatus struct {
	Connected   bool   `json:"connected"`
	SSID        string `json:"ssid"`
	BSSID       string `json:"bssid"`
	IP          string `json:"ip"`
	Signal      int    `json:"signal"`       // Signal strength in dBm
	Quality     int    `json:"quality"`      // Signal quality 0-100%
	LinkSpeed   int    `json:"link_speed"`   // Mbps
	Frequency   int    `json:"frequency"`    // MHz
	State       string `json:"state"`        // COMPLETED, SCANNING, INACTIVE, etc.
}

// WiFiConfig represents saved WiFi configuration
type WiFiConfig struct {
	SSID     string `json:"ssid"`
	Password string `json:"password"`
	KeyMgmt  string `json:"key_mgmt"` // WPA-PSK, WPA-EAP, NONE
}

var (
	currentWiFiStatus WiFiStatus
	wifiStatusMutex   sync.RWMutex
)

// ScanWiFiNetworks scans for available WiFi networks
func ScanWiFiNetworks() ([]WiFiNetwork, error) {
	// Trigger scan
	cmd := exec.Command("wpa_cli", "-i", wifiInterface, "scan")
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("failed to trigger scan: %v", err)
	}

	// Wait for scan to complete
	time.Sleep(3 * time.Second)

	// Get scan results
	cmd = exec.Command("wpa_cli", "-i", wifiInterface, "scan_results")
	output, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("failed to get scan results: %v", err)
	}

	return parseWiFiScanResults(string(output))
}

// parseWiFiScanResults parses wpa_cli scan_results output
func parseWiFiScanResults(output string) ([]WiFiNetwork, error) {
	var networks []WiFiNetwork
	seenSSIDs := make(map[string]bool)

	lines := strings.Split(output, "\n")
	// Skip header line
	for i, line := range lines {
		if i == 0 || strings.TrimSpace(line) == "" {
			continue
		}

		fields := strings.Fields(line)
		if len(fields) < 5 {
			continue
		}

		// Format: bssid / frequency / signal level / flags / ssid
		bssid := fields[0]
		frequency, _ := strconv.Atoi(fields[1])
		signal, _ := strconv.Atoi(fields[2])
		flags := fields[3]
		ssid := strings.Join(fields[4:], " ")

		// Skip hidden networks and duplicates (take strongest signal)
		if ssid == "" || seenSSIDs[ssid] {
			continue
		}
		seenSSIDs[ssid] = true

		// Calculate quality percentage (signal typically ranges from -100 to -50 dBm)
		quality := calculateSignalQuality(signal)

		// Determine if network is secure
		isSecure := strings.Contains(flags, "WPA") || strings.Contains(flags, "WEP")

		networks = append(networks, WiFiNetwork{
			SSID:      ssid,
			BSSID:     bssid,
			Frequency: frequency,
			Signal:    signal,
			Quality:   quality,
			Flags:     flags,
			IsSecure:  isSecure,
		})
	}

	return networks, nil
}

// GetWiFiStatus gets current WiFi connection status
func GetWiFiStatus() (*WiFiStatus, error) {
	status := &WiFiStatus{
		Connected: false,
		State:     "INACTIVE",
	}

	// Get wpa_supplicant status
	cmd := exec.Command("wpa_cli", "-i", wifiInterface, "status")
	output, err := cmd.Output()
	if err != nil {
		return status, fmt.Errorf("failed to get WiFi status: %v", err)
	}

	// Parse status output
	lines := strings.Split(string(output), "\n")
	for _, line := range lines {
		parts := strings.SplitN(line, "=", 2)
		if len(parts) != 2 {
			continue
		}

		key := strings.TrimSpace(parts[0])
		value := strings.TrimSpace(parts[1])

		switch key {
		case "wpa_state":
			status.State = value
			if value == "COMPLETED" {
				status.Connected = true
			}
		case "ssid":
			status.SSID = value
		case "bssid":
			status.BSSID = value
		case "ip_address":
			status.IP = value
		case "freq":
			status.Frequency, _ = strconv.Atoi(value)
		}
	}

	// Get signal strength
	if status.Connected {
		signal, err := getSignalStrength()
		if err == nil {
			status.Signal = signal
			status.Quality = calculateSignalQuality(signal)
		}

		// Get link speed
		linkSpeed, err := getLinkSpeed()
		if err == nil {
			status.LinkSpeed = linkSpeed
		}
	}

	return status, nil
}

// getSignalStrength gets current signal strength in dBm
func getSignalStrength() (int, error) {
	cmd := exec.Command("wpa_cli", "-i", wifiInterface, "signal_poll")
	output, err := cmd.Output()
	if err != nil {
		return 0, err
	}

	// Parse signal_poll output
	lines := strings.Split(string(output), "\n")
	for _, line := range lines {
		if strings.HasPrefix(line, "RSSI=") {
			signalStr := strings.TrimPrefix(line, "RSSI=")
			signal, err := strconv.Atoi(strings.TrimSpace(signalStr))
			if err != nil {
				return 0, err
			}
			return signal, nil
		}
	}

	return 0, fmt.Errorf("signal strength not found")
}

// getLinkSpeed gets current link speed in Mbps
func getLinkSpeed() (int, error) {
	cmd := exec.Command("wpa_cli", "-i", wifiInterface, "signal_poll")
	output, err := cmd.Output()
	if err != nil {
		return 0, err
	}

	// Parse signal_poll output
	lines := strings.Split(string(output), "\n")
	for _, line := range lines {
		if strings.HasPrefix(line, "LINKSPEED=") {
			speedStr := strings.TrimPrefix(line, "LINKSPEED=")
			speed, err := strconv.Atoi(strings.TrimSpace(speedStr))
			if err != nil {
				return 0, err
			}
			return speed, nil
		}
	}

	return 0, fmt.Errorf("link speed not found")
}

// calculateSignalQuality converts signal strength (dBm) to quality percentage
func calculateSignalQuality(signalDBm int) int {
	// Typical WiFi signal ranges from -100 dBm (worst) to -50 dBm (best)
	// Convert to 0-100% scale
	if signalDBm >= -50 {
		return 100
	}
	if signalDBm <= -100 {
		return 0
	}

	// Linear mapping from -100 to -50 dBm -> 0 to 100%
	quality := 2 * (signalDBm + 100)
	return quality
}

// ConnectToWiFi connects to a WiFi network
func ConnectToWiFi(ssid, password string, keyMgmt string) error {
	if ssid == "" {
		return fmt.Errorf("SSID cannot be empty")
	}

	// Default to WPA-PSK if not specified
	if keyMgmt == "" {
		if password == "" {
			keyMgmt = "NONE"
		} else {
			keyMgmt = "WPA-PSK"
		}
	}

	// Validate password for secure networks
	if keyMgmt != "NONE" && (len(password) < 8 || len(password) > 63) {
		return fmt.Errorf("password must be between 8 and 63 characters for secure networks")
	}

	// Read current config or use template
	var currentConfig string
	data, err := ioutil.ReadFile(wpaSupplicantConf)
	if err != nil {
		// Try backup location
		data, err = ioutil.ReadFile(wpaSupplicantConfBak)
		if err != nil {
			// Use default template
			currentConfig = "ctrl_interface=/var/run/wpa_supplicant\nupdate_config=1\n\n"
		} else {
			currentConfig = string(data)
		}
	} else {
		currentConfig = string(data)
	}

	// Remove any existing network blocks
	currentConfig = removeNetworkBlocks(currentConfig)

	// Add new network block
	networkBlock := fmt.Sprintf("network={\n\tssid=\"%s\"\n", ssid)
	if keyMgmt == "NONE" {
		networkBlock += "\tkey_mgmt=NONE\n"
	} else {
		networkBlock += fmt.Sprintf("\tpsk=\"%s\"\n", password)
		if keyMgmt != "" {
			networkBlock += fmt.Sprintf("\tkey_mgmt=%s\n", keyMgmt)
		}
	}
	networkBlock += "}\n"

	newConfig := currentConfig + networkBlock

	// Write updated configuration
	if err := ioutil.WriteFile(wpaSupplicantConf, []byte(newConfig), 0600); err != nil {
		return fmt.Errorf("failed to write wpa_supplicant config: %v", err)
	}

	// Restart wpa_supplicant to apply changes
	if err := restartWPASupplicant(); err != nil {
		return fmt.Errorf("failed to restart wpa_supplicant: %v", err)
	}

	// Restart DHCP client to get new IP
	if err := restartDHCPClient(); err != nil {
		return fmt.Errorf("failed to restart DHCP client: %v", err)
	}

	return nil
}

// removeNetworkBlocks removes all network blocks from wpa_supplicant config
func removeNetworkBlocks(config string) string {
	// Use regex to remove network blocks
	re := regexp.MustCompile(`(?s)network=\{[^}]*\}`)
	return re.ReplaceAllString(config, "")
}

// restartWPASupplicant restarts the wpa_supplicant service
func restartWPASupplicant() error {
	cmd := exec.Command("/etc/init.d/S85wpa", "restart")
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("failed to restart wpa_supplicant: %v, output: %s", err, string(output))
	}
	return nil
}

// restartDHCPClient restarts the DHCP client
func restartDHCPClient() error {
	cmd := exec.Command("/etc/init.d/S88udhcpc", "restart")
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("failed to restart DHCP client: %v, output: %s", err, string(output))
	}
	return nil
}

// GetSavedWiFiConfig reads the currently saved WiFi configuration
func GetSavedWiFiConfig() (*WiFiConfig, error) {
	config := &WiFiConfig{
		KeyMgmt: "WPA-PSK",
	}

	configPath := wpaSupplicantConf
	if _, err := os.Stat(configPath); os.IsNotExist(err) {
		configPath = wpaSupplicantConfBak
	}

	file, err := os.Open(configPath)
	if err != nil {
		return config, fmt.Errorf("failed to read wpa_supplicant config: %v", err)
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	inNetworkBlock := false

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())

		if strings.HasPrefix(line, "network=") {
			inNetworkBlock = true
			continue
		}

		if inNetworkBlock && line == "}" {
			inNetworkBlock = false
			continue
		}

		if inNetworkBlock {
			if strings.HasPrefix(line, "ssid=") {
				config.SSID = strings.Trim(strings.TrimPrefix(line, "ssid="), "\"")
			} else if strings.HasPrefix(line, "psk=") {
				config.Password = strings.Trim(strings.TrimPrefix(line, "psk="), "\"")
			} else if strings.HasPrefix(line, "key_mgmt=") {
				config.KeyMgmt = strings.TrimPrefix(line, "key_mgmt=")
			}
		}
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("error reading config: %v", err)
	}

	return config, nil
}

// DisconnectWiFi disconnects from current WiFi network
func DisconnectWiFi() error {
	cmd := exec.Command("wpa_cli", "-i", wifiInterface, "disconnect")
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("failed to disconnect: %v", err)
	}
	return nil
}

// UpdateWiFiStatus periodically updates the WiFi status
func UpdateWiFiStatus() {
	for {
		status, err := GetWiFiStatus()
		if err != nil {
			fmt.Printf("Error getting WiFi status: %v\n", err)
		} else {
			wifiStatusMutex.Lock()
			currentWiFiStatus = *status
			wifiStatusMutex.Unlock()
		}

		time.Sleep(5 * time.Second)
	}
}

// GetCurrentWiFiStatus returns the cached WiFi status
func GetCurrentWiFiStatus() WiFiStatus {
	wifiStatusMutex.RLock()
	defer wifiStatusMutex.RUnlock()
	return currentWiFiStatus
}
