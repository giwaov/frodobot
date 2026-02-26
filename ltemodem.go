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

	"github.com/tarm/serial"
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

// AT command request for queue
type ATCommandRequest struct {
	Command  string
	Response chan ATCommandResponse
}

// AT command response
type ATCommandResponse struct {
	Output string
	Error  error
}

var (
	currentLTEStatus LTEStatus
	lteStatusMutex   sync.RWMutex
	lteConfigPath    = "/userdata/lte_config.json"
	atCommandQueue   chan ATCommandRequest // Command queue
	cachedIMEI       string                 // Cache IMEI (never changes)
	cachedIMEIMutex  sync.RWMutex
	lteSerialPort    *serial.Port          // Persistent serial port connection
	lteSerialMutex   sync.Mutex            // Protect serial port access
)

// Initialize LTE command queue and processor
func InitLTECommandQueue() {
	// Open serial port to modem
	config := &serial.Config{
		Name:        "/dev/ttyUSB2",
		Baud:        115200,
		ReadTimeout: time.Second * 2,
	}

	var err error
	lteSerialPort, err = serial.OpenPort(config)
	if err != nil {
		log.Printf("Warning: Failed to open LTE modem port: %v", err)
		log.Println("LTE modem functionality will be disabled")
		return
	}

	log.Println("LTE modem serial port opened: /dev/ttyUSB2")

	// Initialize command queue
	atCommandQueue = make(chan ATCommandRequest, 10) // Buffer up to 10 commands
	SupervisedGoroutine("LTE AT command processor", processATCommandQueue, 30*time.Second)
	log.Println("LTE command queue initialized")
}

// Process AT commands from queue sequentially at modem speed
func processATCommandQueue() {
	log.Println("LTE AT command processor started")

	for req := range atCommandQueue {
		// Execute command directly (no mutex needed - queue serializes)
		output, err := sendATCommandDirect(req.Command)

		// Send response back
		req.Response <- ATCommandResponse{
			Output: output,
			Error:  err,
		}
		close(req.Response)

		// Rate limit: wait between commands to avoid buffer overflow
		// Modem needs ~1.5 seconds per command based on observed behavior
		time.Sleep(1500 * time.Millisecond)
	}

	// Should never reach here unless channel is closed
	log.Println("LTE AT command processor exited (channel closed)")
}

// Send AT command via queue (use this instead of sendATCommandDirect)
func sendATCommand(command string) (string, error) {
	// Create response channel
	responseChan := make(chan ATCommandResponse, 1)

	// Enqueue command
	request := ATCommandRequest{
		Command:  command,
		Response: responseChan,
	}

	// Send to queue (non-blocking with timeout)
	select {
	case atCommandQueue <- request:
		// Command queued successfully
	case <-time.After(5 * time.Second):
		return "", fmt.Errorf("command queue full, timeout")
	}

	// Wait for response (with timeout)
	select {
	case resp := <-responseChan:
		return resp.Output, resp.Error
	case <-time.After(10 * time.Second):
		return "", fmt.Errorf("command response timeout")
	}
}

// Direct AT command execution using proper serial I/O
func sendATCommandDirect(command string) (string, error) {
	if lteSerialPort == nil {
		return "", fmt.Errorf("LTE serial port not open")
	}

	lteSerialMutex.Lock()
	defer lteSerialMutex.Unlock()

	// Flush input buffer by reading with short timeout
	lteSerialPort.Flush()
	buf := make([]byte, 4096)
	lteSerialPort.Read(buf) // Drain any pending data

	// Send AT command with \r\n terminator
	_, err := lteSerialPort.Write([]byte(command + "\r\n"))
	if err != nil {
		return "", fmt.Errorf("failed to write command: %v", err)
	}

	// Read response with timeout (port has 2 second read timeout configured)
	var response strings.Builder
	startTime := time.Now()
	foundOK := false
	foundError := false

	for time.Since(startTime) < 3*time.Second {
		n, err := lteSerialPort.Read(buf)
		if err != nil && err.Error() != "EOF" {
			// Timeout is ok, just stop reading
			if strings.Contains(err.Error(), "timeout") {
				break
			}
			return "", fmt.Errorf("read error: %v", err)
		}

		if n > 0 {
			response.Write(buf[:n])
			responseStr := response.String()

			// Check for terminators
			if strings.Contains(responseStr, "\nOK\r") || strings.Contains(responseStr, "\r\nOK\r\n") {
				foundOK = true
				break
			}
			if strings.Contains(responseStr, "ERROR") {
				foundError = true
				break
			}
		}

		// Small delay between reads
		time.Sleep(100 * time.Millisecond)
	}

	output := response.String()

	// Parse response: filter echo, empty lines, terminators
	var filteredLines []string
	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimSpace(line)
		line = strings.Trim(line, "\r")

		// Skip empty lines
		if line == "" {
			continue
		}

		// Skip command echo
		if line == command || strings.HasPrefix(line, command) {
			continue
		}

		// Skip terminators
		if line == "OK" || line == "ERROR" {
			continue
		}

		// Skip lines that are just AT+ (echo fragments)
		if strings.HasPrefix(line, "AT+") && !strings.HasPrefix(line, "+") {
			continue
		}

		// This is actual response data
		filteredLines = append(filteredLines, line)
	}

	result := strings.Join(filteredLines, "\n")

	// Check if we got a valid response
	if !foundOK && !foundError && result == "" {
		return "", fmt.Errorf("no response from modem")
	}

	if foundError && result == "" {
		return "", fmt.Errorf("modem returned ERROR")
	}

	return result, nil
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

// Get IMEI using AT+CGSN (cached - IMEI never changes)
func getIMEI() (string, error) {
	// Check cache first
	cachedIMEIMutex.RLock()
	if cachedIMEI != "" {
		imei := cachedIMEI
		cachedIMEIMutex.RUnlock()
		return imei, nil
	}
	cachedIMEIMutex.RUnlock()

	// Fetch from modem
	output, err := sendATCommand("AT+CGSN")
	if err != nil {
		return "", err
	}

	// Parse IMEI from output
	lines := strings.Split(output, "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if len(line) == 15 && regexp.MustCompile(`^\d{15}$`).MatchString(line) {
			// Cache for future calls
			cachedIMEIMutex.Lock()
			cachedIMEI = line
			cachedIMEIMutex.Unlock()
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
	// Read IP from network interface using ifconfig (BusyBox)
	cmd := exec.Command("ifconfig", "wwan0")
	output, err := cmd.Output()
	if err != nil {
		return ""
	}

	// Parse IP address from ifconfig output
	// Format: "inet addr:10.56.95.239  Mask:255.255.255.224"
	re := regexp.MustCompile(`inet addr:(\d+\.\d+\.\d+\.\d+)`)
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
	if ip == "" || ip == "0.0.0.0" {
		return false
	}

	// Check if there's a route via wwan0 using BusyBox route command
	cmd := exec.Command("route", "-n")
	output, err := cmd.Output()
	if err != nil {
		return false
	}

	// Look for any route using wwan0 interface
	return strings.Contains(string(output), "wwan0")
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

	// Initialize command queue first
	InitLTECommandQueue()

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

	// Start route priority manager to ensure WiFi is always preferred over LTE
	// This runs continuously in the background
	SupervisedGoroutine("Route priority manager", manageRoutePriority, 60*time.Second)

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

		// Poll every 30 seconds (6 commands × 1.5s = 9s per cycle, plus margin)
		time.Sleep(30 * time.Second)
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

	return os.WriteFile(lteConfigPath, []byte(content), 0600)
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
	if err := os.WriteFile("/userdata/lte.env", []byte(args), 0600); err != nil {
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

// manageRoutePriority ensures WiFi is prioritized over LTE for internet traffic
// by adjusting route metrics (lower metric = higher priority)
func manageRoutePriority() {
	const (
		wifiMetric = 10  // WiFi gets higher priority (lower metric)
		lteMetric  = 100 // LTE gets lower priority (higher metric)
	)

	// Run once immediately, then every 10 seconds for fast recovery
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()

	adjustRoutes := func() {
		// Check if both interfaces are up
		wwan0Up := isInterfaceUp("wwan0")
		wlan0Up := isInterfaceUp("wlan0")

		if !wwan0Up && !wlan0Up {
			return // Nothing to do
		}

		// Get current routes
		output, err := exec.Command("route", "-n").Output()
		if err != nil {
			log.Printf("Failed to get routes: %v", err)
			return
		}

		routeTable := string(output)
		needsUpdate := false

		// Check LTE route metric
		if wwan0Up {
			if strings.Contains(routeTable, "0.0.0.0") && strings.Contains(routeTable, "wwan0") {
				// Parse to check if metric is correct
				lines := strings.Split(routeTable, "\n")
				for _, line := range lines {
					if strings.HasPrefix(line, "0.0.0.0") && strings.Contains(line, "wwan0") {
						fields := strings.Fields(line)
						if len(fields) >= 5 {
							metric := fields[4]
							if metric != fmt.Sprintf("%d", lteMetric) {
								needsUpdate = true
								break
							}
						}
					}
				}
			}
		}

		// Check WiFi route metric
		if wlan0Up {
			if strings.Contains(routeTable, "0.0.0.0") && strings.Contains(routeTable, "wlan0") {
				lines := strings.Split(routeTable, "\n")
				for _, line := range lines {
					if strings.HasPrefix(line, "0.0.0.0") && strings.Contains(line, "wlan0") {
						fields := strings.Fields(line)
						if len(fields) >= 5 {
							metric := fields[4]
							if metric != fmt.Sprintf("%d", wifiMetric) {
								needsUpdate = true
								break
							}
						}
					}
				}
			}
		}

		if !needsUpdate {
			return
		}

		log.Println("Adjusting route priorities (WiFi > LTE)...")

		// Fix LTE route if present
		if wwan0Up {
			// Get LTE gateway
			lteGW := getDefaultGateway("wwan0")
			if lteGW != "" {
				// Delete old route
				exec.Command("route", "del", "default", "gw", lteGW, "dev", "wwan0").Run()
				// Add with correct metric
				if err := exec.Command("route", "add", "default", "gw", lteGW, "dev", "wwan0", "metric", fmt.Sprintf("%d", lteMetric)).Run(); err != nil {
					log.Printf("Failed to set LTE route metric: %v", err)
				} else {
					log.Printf("Set LTE route metric to %d (lower priority)", lteMetric)
				}
			}
		}

		// Fix WiFi route if present
		if wlan0Up {
			// Get WiFi gateway
			wifiGW := getDefaultGateway("wlan0")
			if wifiGW != "" {
				// Delete old route
				exec.Command("route", "del", "default", "gw", wifiGW, "dev", "wlan0").Run()
				// Add with correct metric
				if err := exec.Command("route", "add", "default", "gw", wifiGW, "dev", "wlan0", "metric", fmt.Sprintf("%d", wifiMetric)).Run(); err != nil {
					log.Printf("Failed to set WiFi route metric: %v", err)
				} else {
					log.Printf("Set WiFi route metric to %d (higher priority)", wifiMetric)
				}
			}
		}
	}

	// Run immediately
	adjustRoutes()

	// Then run periodically
	for range ticker.C {
		adjustRoutes()
	}
}

// isInterfaceUp checks if a network interface is up
func isInterfaceUp(ifname string) bool {
	output, err := exec.Command("ifconfig", ifname).Output()
	if err != nil {
		return false
	}
	return strings.Contains(string(output), "UP") && strings.Contains(string(output), "inet addr")
}

// getDefaultGateway extracts the default gateway for a specific interface
func getDefaultGateway(ifname string) string {
	output, err := exec.Command("route", "-n").Output()
	if err != nil {
		return ""
	}

	lines := strings.Split(string(output), "\n")
	for _, line := range lines {
		if strings.HasPrefix(line, "0.0.0.0") && strings.Contains(line, ifname) {
			fields := strings.Fields(line)
			if len(fields) >= 2 {
				return fields[1] // Gateway is second field
			}
		}
	}
	return ""
}
