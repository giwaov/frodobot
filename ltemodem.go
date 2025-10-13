package main

import (
	"bufio"
	"fmt"
	"log"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// LTE modem status structure
type LTEStatus struct {
	Connected      bool   `json:"connected"`       // Whether modem is connected to network
	Registered     bool   `json:"registered"`      // Network registration status
	SIMPresent     bool   `json:"sim_present"`     // Whether SIM card is present
	IPAddress      string `json:"ip_address"`      // Assigned IP address
	SignalStrength int    `json:"signal_strength"` // Signal strength in dBm
	SignalQuality  int    `json:"signal_quality"`  // Signal quality 0-100%
	NetworkType    string `json:"network_type"`    // 2G, 3G, 4G, etc.
	Operator       string `json:"operator"`        // Network operator name
	IMEI           string `json:"imei"`            // Modem IMEI
	ICCID          string `json:"iccid"`           // SIM card ICCID
	APN            string `json:"apn"`             // Current APN
	DataUsageTx    uint64 `json:"data_usage_tx"`   // Transmitted bytes
	DataUsageRx    uint64 `json:"data_usage_rx"`   // Received bytes
}

// LTE configuration structure
type LTEConfig struct {
	APN      string `json:"apn"`       // Access Point Name
	Username string `json:"username"`  // APN username (optional)
	Password string `json:"password"`  // APN password (optional)
	AutoConnect bool `json:"auto_connect"` // Auto-connect on startup
}

var (
	currentLTEStatus LTEStatus
	lteStatusMutex   sync.RWMutex
	atCommandMutex   sync.Mutex // Serialize AT commands to prevent interference
	lteConfigPath    = "/userdata/lte_config.json"
)

// AT command execution via direct serial communication
func sendATCommand(command string) (string, error) {
	// Lock to ensure only one AT command runs at a time
	atCommandMutex.Lock()
	defer atCommandMutex.Unlock()

	// Use file descriptor redirection to keep port open for both write and read
	// This prevents signal issues with background processes
	cmdStr := fmt.Sprintf("exec 3<>/dev/ttyUSB2; echo -e '%s\\r' >&3; sleep 0.5; timeout -t 1 cat <&3; exec 3>&-", command)
	cmd := exec.Command("sh", "-c", cmdStr)
	output, err := cmd.CombinedOutput()
	if err != nil {
		// Timeout exit code 143 is expected and means we got the response
		if exitErr, ok := err.(*exec.ExitError); ok && exitErr.ExitCode() == 143 {
			return string(output), nil
		}
		return "", fmt.Errorf("AT command failed: %v, output: %s", err, string(output))
	}
	return string(output), nil
}

// Get LTE signal strength using AT+CSQ
func getLTESignalStrength() (int, int, error) {
	output, err := sendATCommand("AT+CSQ")
	if err != nil {
		return 0, 0, err
	}

	// Parse response: +CSQ: <rssi>,<ber>
	re := regexp.MustCompile(`\+CSQ:\s*(\d+),(\d+)`)
	matches := re.FindStringSubmatch(output)
	if len(matches) < 3 {
		return 0, 0, fmt.Errorf("failed to parse CSQ response: %s", output)
	}

	rssi, _ := strconv.Atoi(matches[1])
	ber, _ := strconv.Atoi(matches[2])

	// Convert RSSI to dBm (-113 to -51 dBm range)
	// RSSI value: 0 = -113 dBm or less, 31 = -51 dBm or greater, 99 = not known
	signalDBm := -113 + (rssi * 2)
	if rssi == 99 {
		signalDBm = -120 // Unknown/no signal
	}

	return signalDBm, ber, nil
}

// Calculate signal quality percentage from dBm
func calculateLTESignalQuality(signalDBm int) int {
	// LTE signal strength ranges:
	// Excellent: -65 dBm or better
	// Good: -75 to -65 dBm
	// Fair: -85 to -75 dBm
	// Poor: -95 to -85 dBm
	// Bad: -95 dBm or worse

	if signalDBm >= -65 {
		return 100
	}
	if signalDBm <= -95 {
		return 0
	}

	// Linear interpolation between -95 dBm (0%) and -65 dBm (100%)
	quality := ((signalDBm + 95) * 100) / 30
	if quality < 0 {
		quality = 0
	}
	if quality > 100 {
		quality = 100
	}

	return quality
}

// Get network registration status using AT+CREG?
func getNetworkRegistration() (bool, error) {
	output, err := sendATCommand("AT+CREG?")
	if err != nil {
		return false, err
	}

	// Parse response: +CREG: <n>,<stat>
	// stat: 0 = not registered, 1 = registered home, 5 = registered roaming
	re := regexp.MustCompile(`\+CREG:\s*\d+,(\d+)`)
	matches := re.FindStringSubmatch(output)
	if len(matches) < 2 {
		return false, fmt.Errorf("failed to parse CREG response: %s", output)
	}

	stat, _ := strconv.Atoi(matches[1])
	return stat == 1 || stat == 5, nil
}

// Get operator name using AT+COPS?
func getOperatorName() (string, error) {
	output, err := sendATCommand("AT+COPS?")
	if err != nil {
		return "", err
	}

	// Parse response: +COPS: <mode>,<format>,"<operator>"
	re := regexp.MustCompile(`\+COPS:\s*\d+,\d+,"([^"]+)"`)
	matches := re.FindStringSubmatch(output)
	if len(matches) < 2 {
		return "Unknown", nil
	}

	return matches[1], nil
}

// Get network type (2G/3G/4G) using AT+COPS?
func getNetworkType() (string, error) {
	output, err := sendATCommand("AT+COPS?")
	if err != nil {
		return "", err
	}

	// Parse response for access technology
	// +COPS: <mode>,<format>,"<operator>",<AcT>
	// AcT: 0=GSM, 2=UTRAN, 7=E-UTRAN
	re := regexp.MustCompile(`\+COPS:\s*\d+,\d+,"[^"]+",(\d+)`)
	matches := re.FindStringSubmatch(output)
	if len(matches) < 2 {
		return "Unknown", nil
	}

	act, _ := strconv.Atoi(matches[1])
	switch act {
	case 0, 1, 3:
		return "2G", nil
	case 2, 4, 5, 6:
		return "3G", nil
	case 7:
		return "4G", nil
	default:
		return "Unknown", nil
	}
}

// Check if SIM card is present using AT+CPIN?
func checkSIMPresent() bool {
	output, err := sendATCommand("AT+CPIN?")
	if err != nil {
		return false
	}

	// Check for CME ERROR (no SIM)
	if strings.Contains(output, "CME ERROR") {
		return false
	}

	// Check for +CPIN: READY or +CPIN: SIM PIN (both mean SIM is present)
	if strings.Contains(output, "+CPIN:") {
		return true
	}

	return false
}

// Get IMEI using AT+CGSN
func getIMEI() (string, error) {
	output, err := sendATCommand("AT+CGSN")
	if err != nil {
		return "", err
	}

	// Parse IMEI from output
	lines := strings.Split(output, "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if len(line) == 15 && regexp.MustCompile(`^\d{15}$`).MatchString(line) {
			return line, nil
		}
	}

	return "", fmt.Errorf("failed to parse IMEI from response: %s", output)
}

// Get ICCID using AT+QCCID
func getICCID() (string, error) {
	output, err := sendATCommand("AT+QCCID")
	if err != nil {
		return "", err
	}

	// Check for CME ERROR (no SIM card)
	if strings.Contains(output, "CME ERROR") {
		return "", nil // Return empty string if no SIM card
	}

	// Parse response: +QCCID: <iccid>
	re := regexp.MustCompile(`\+QCCID:\s*(\d+)`)
	matches := re.FindStringSubmatch(output)
	if len(matches) < 2 {
		return "", nil // Return empty string if parsing fails
	}

	return matches[1], nil
}

// Get IP address from wwan0 interface
func getLTEIPAddress() string {
	// Read IP from network interface
	cmd := exec.Command("ip", "addr", "show", "wwan0")
	output, err := cmd.Output()
	if err != nil {
		return ""
	}

	// Parse IP address
	re := regexp.MustCompile(`inet\s+(\d+\.\d+\.\d+\.\d+)`)
	matches := re.FindStringSubmatch(string(output))
	if len(matches) < 2 {
		return ""
	}

	return matches[1]
}

// Check if modem is connected (has IP and route)
func isLTEConnected() bool {
	// Check if wwan0 has an IP address
	ip := getLTEIPAddress()
	if ip == "" {
		return false
	}

	// Check if there's a default route via wwan0
	cmd := exec.Command("ip", "route", "show", "dev", "wwan0")
	output, err := cmd.Output()
	if err != nil {
		return false
	}

	return len(output) > 0
}

// Get current LTE status
func GetLTEStatus() (*LTEStatus, error) {
	status := &LTEStatus{}

	// Check SIM card presence first
	status.SIMPresent = checkSIMPresent()

	// Get signal strength
	signalDBm, _, err := getLTESignalStrength()
	if err != nil {
		log.Printf("Failed to get signal strength: %v", err)
		signalDBm = -120
	}
	status.SignalStrength = signalDBm
	status.SignalQuality = calculateLTESignalQuality(signalDBm)

	// Get network registration
	registered, err := getNetworkRegistration()
	if err != nil {
		log.Printf("Failed to get network registration: %v", err)
	}
	status.Registered = registered

	// Get operator name
	operator, err := getOperatorName()
	if err != nil {
		log.Printf("Failed to get operator name: %v", err)
	}
	status.Operator = operator

	// Get network type
	networkType, err := getNetworkType()
	if err != nil {
		log.Printf("Failed to get network type: %v", err)
	}
	status.NetworkType = networkType

	// Get IP address
	status.IPAddress = getLTEIPAddress()

	// Get connection status
	status.Connected = isLTEConnected()

	// Get IMEI (cached, doesn't change)
	if status.IMEI == "" {
		imei, err := getIMEI()
		if err != nil {
			log.Printf("Failed to get IMEI: %v", err)
		}
		status.IMEI = imei
	}

	// Get ICCID (optional - requires SIM card)
	iccid, err := getICCID()
	if err != nil {
		log.Printf("Failed to get ICCID: %v", err)
	} else {
		status.ICCID = iccid
	}

	// Load current APN from config
	config, err := LoadLTEConfig()
	if err == nil {
		status.APN = config.APN
	}

	return status, nil
}

// Get current cached LTE status
func GetCurrentLTEStatus() LTEStatus {
	lteStatusMutex.RLock()
	defer lteStatusMutex.RUnlock()
	return currentLTEStatus
}

// Initialize LTE modem (called on startup)
func InitLTE() error {
	log.Println("Initializing LTE modem...")

	// Load configuration
	config, err := LoadLTEConfig()
	if err != nil {
		log.Printf("No LTE config found, skipping auto-connect")
		return nil
	}

	// If auto-connect is enabled and we have an APN, set up the connection
	if config.AutoConnect && config.APN != "" {
		log.Printf("Auto-connect enabled, configuring LTE with APN: %s", config.APN)

		// Ensure /userdata/lte.env exists with current config
		if err := writeLTEEnv(config); err != nil {
			log.Printf("Failed to write LTE env: %v", err)
			return err
		}

		// The system service should already be running from init.d
		// Just ensure it has the right config by restarting
		cmd := exec.Command("/etc/init.d/S48quectel", "restart")
		if err := cmd.Run(); err != nil {
			log.Printf("Warning: failed to restart LTE service: %v", err)
		} else {
			log.Println("LTE auto-connect configured")
		}
	} else {
		log.Println("LTE auto-connect disabled or no APN configured")
	}

	return nil
}

// Update LTE status periodically
func UpdateLTEStatus() {
	for {
		status, err := GetLTEStatus()
		if err != nil {
			log.Printf("Failed to get LTE status: %v", err)
		} else {
			lteStatusMutex.Lock()
			currentLTEStatus = *status
			lteStatusMutex.Unlock()
		}

		time.Sleep(10 * time.Second)
	}
}

// Load LTE configuration from file
func LoadLTEConfig() (*LTEConfig, error) {
	// Try to read from file
	data, err := os.ReadFile(lteConfigPath)
	if err != nil {
		// Return default config if file doesn't exist
		if os.IsNotExist(err) {
			return &LTEConfig{
				APN:         "internet",
				Username:    "",
				Password:    "",
				AutoConnect: true,
			}, nil
		}
		return nil, err
	}

	// Parse JSON (implement if needed, for now just parse simple format)
	config := &LTEConfig{
		APN:         "internet",
		AutoConnect: true,
	}

	// Simple parsing for key=value lines
	scanner := bufio.NewScanner(strings.NewReader(string(data)))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if strings.HasPrefix(line, "APN=") {
			config.APN = strings.TrimPrefix(line, "APN=")
		} else if strings.HasPrefix(line, "USERNAME=") {
			config.Username = strings.TrimPrefix(line, "USERNAME=")
		} else if strings.HasPrefix(line, "PASSWORD=") {
			config.Password = strings.TrimPrefix(line, "PASSWORD=")
		} else if strings.HasPrefix(line, "AUTO_CONNECT=") {
			autoConnect := strings.TrimPrefix(line, "AUTO_CONNECT=")
			config.AutoConnect = autoConnect == "true"
		}
	}

	return config, nil
}

// Save LTE configuration to file
func SaveLTEConfig(config *LTEConfig) error {
	// Create config directory if it doesn't exist
	os.MkdirAll("/userdata", 0755)

	// Write config in simple key=value format for our tracking
	content := fmt.Sprintf("APN=%s\nUSERNAME=%s\nPASSWORD=%s\nAUTO_CONNECT=%t\n",
		config.APN, config.Username, config.Password, config.AutoConnect)

	return os.WriteFile(lteConfigPath, []byte(content), 0644)
}

// Write quectel-CM arguments to /userdata/lte.env for system service
func writeLTEEnv(config *LTEConfig) error {
	// Format arguments for quectel-CM
	var args string
	if config.Username != "" && config.Password != "" {
		// Format: -s apn username password auth (1=PAP)
		args = fmt.Sprintf("-s %s %s %s 1", config.APN, config.Username, config.Password)
	} else {
		// Format: -s apn
		args = fmt.Sprintf("-s %s", config.APN)
	}

	// Write to /userdata/lte.env for quectel.sh to read
	if err := os.WriteFile("/userdata/lte.env", []byte(args), 0644); err != nil {
		return fmt.Errorf("failed to write lte.env: %v", err)
	}

	log.Printf("Updated /userdata/lte.env: %s", args)
	return nil
}

// Configure and connect LTE modem
func ConnectLTE(config *LTEConfig) error {
	log.Printf("Configuring LTE modem with APN: %s", config.APN)

	// Save configuration to our config file
	if err := SaveLTEConfig(config); err != nil {
		return fmt.Errorf("failed to save LTE config: %v", err)
	}

	// Write to /userdata/lte.env for system service
	if err := writeLTEEnv(config); err != nil {
		return err
	}

	// Restart the system LTE service to apply new configuration
	// This service auto-reconnects if connection drops
	cmd := exec.Command("/etc/init.d/S48quectel", "restart")
	if err := cmd.Run(); err != nil {
		log.Printf("Warning: failed to restart LTE service: %v", err)
		// Try manual approach as fallback
		exec.Command("killall", "quectel.sh").Run()
		exec.Command("killall", "quectel-CM").Run()
		time.Sleep(1 * time.Second)

		// Start quectel.sh manually
		startCmd := exec.Command("sh", "-c", "/usr/bin/quectel.sh &")
		if err := startCmd.Start(); err != nil {
			return fmt.Errorf("failed to start LTE service: %v", err)
		}
	}

	log.Printf("LTE modem connection initiated")
	return nil
}

// Disconnect LTE modem (stops service but keeps config for next boot)
func DisconnectLTE() error {
	log.Printf("Disconnecting LTE modem")

	// Stop the system service
	cmd := exec.Command("/etc/init.d/S48quectel", "stop")
	if err := cmd.Run(); err != nil {
		log.Printf("Warning: failed to stop LTE service: %v", err)
		// Fallback: kill processes manually
		exec.Command("killall", "quectel.sh").Run()
		exec.Command("killall", "quectel-CM").Run()
	}

	// Bring down wwan0 interface
	time.Sleep(1 * time.Second)
	cmd = exec.Command("ip", "link", "set", "wwan0", "down")
	if err := cmd.Run(); err != nil {
		log.Printf("Warning: failed to bring down wwan0: %v", err)
	}

	log.Printf("LTE modem disconnected")
	return nil
}

// Restart LTE modem connection
func RestartLTE() error {
	log.Printf("Restarting LTE modem")

	// Load current config
	config, err := LoadLTEConfig()
	if err != nil {
		return fmt.Errorf("failed to load LTE config: %v", err)
	}

	// Ensure lte.env is up to date
	if err := writeLTEEnv(config); err != nil {
		return err
	}

	// Restart the service
	cmd := exec.Command("/etc/init.d/S48quectel", "restart")
	if err := cmd.Run(); err != nil {
		log.Printf("Warning: failed to restart LTE service: %v", err)
		// Manual restart as fallback
		DisconnectLTE()
		time.Sleep(2 * time.Second)
		return ConnectLTE(config)
	}

	log.Printf("LTE modem restarted")
	return nil
}
