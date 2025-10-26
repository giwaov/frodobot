package main

import (
	"fmt"
	"io/ioutil"
	"net"
	"strings"
	"sync"
	"time"
)

// NetworkInterfaceStats represents stats for a single network interface
type NetworkInterfaceStats struct {
	Name      string  `json:"name"`
	IP        string  `json:"ip"`
	State     string  `json:"state"`      // up, down
	RxBytes   uint64  `json:"rx_bytes"`   // Total received bytes
	TxBytes   uint64  `json:"tx_bytes"`   // Total transmitted bytes
	RxPackets uint64  `json:"rx_packets"` // Total received packets
	TxPackets uint64  `json:"tx_packets"` // Total transmitted packets
	RxErrors  uint64  `json:"rx_errors"`  // Receive errors
	TxErrors  uint64  `json:"tx_errors"`  // Transmit errors
	RxDropped uint64  `json:"rx_dropped"` // Received packets dropped
	TxDropped uint64  `json:"tx_dropped"` // Transmitted packets dropped
}

// NetworkStats represents all network interface stats
type NetworkStats struct {
	Interfaces map[string]NetworkInterfaceStats `json:"interfaces"`
	Timestamp  float64                          `json:"timestamp"`
}

var (
	networkStats      NetworkStats
	networkStatsMutex sync.RWMutex
)

// startNetworkMonitor starts monitoring network interfaces
func startNetworkMonitor() {
	go func() {
		for {
			updateNetworkStats()
			time.Sleep(1 * time.Second) // Update every second
		}
	}()
}

// updateNetworkStats reads and updates network interface statistics
func updateNetworkStats() {
	interfaces := []string{"wlan0", "p2p0", "wwan0"}
	stats := NetworkStats{
		Interfaces: make(map[string]NetworkInterfaceStats),
		Timestamp:  float64(time.Now().UnixNano()) / 1e9,
	}

	for _, ifName := range interfaces {
		ifStats := readInterfaceStats(ifName)
		stats.Interfaces[ifName] = ifStats
	}

	networkStatsMutex.Lock()
	networkStats = stats
	networkStatsMutex.Unlock()
}

// readInterfaceStats reads stats for a single interface from /sys/class/net/
func readInterfaceStats(ifName string) NetworkInterfaceStats {
	stats := NetworkInterfaceStats{
		Name:  ifName,
		IP:    "",
		State: "down",
	}

	// Check if interface exists
	basePath := fmt.Sprintf("/sys/class/net/%s", ifName)

	// Read operstate (up/down/unknown)
	if data, err := ioutil.ReadFile(fmt.Sprintf("%s/operstate", basePath)); err == nil {
		stats.State = strings.TrimSpace(string(data))
	}

	// Read statistics
	if data, err := ioutil.ReadFile(fmt.Sprintf("%s/statistics/rx_bytes", basePath)); err == nil {
		fmt.Sscanf(strings.TrimSpace(string(data)), "%d", &stats.RxBytes)
	}

	if data, err := ioutil.ReadFile(fmt.Sprintf("%s/statistics/tx_bytes", basePath)); err == nil {
		fmt.Sscanf(strings.TrimSpace(string(data)), "%d", &stats.TxBytes)
	}

	if data, err := ioutil.ReadFile(fmt.Sprintf("%s/statistics/rx_packets", basePath)); err == nil {
		fmt.Sscanf(strings.TrimSpace(string(data)), "%d", &stats.RxPackets)
	}

	if data, err := ioutil.ReadFile(fmt.Sprintf("%s/statistics/tx_packets", basePath)); err == nil {
		fmt.Sscanf(strings.TrimSpace(string(data)), "%d", &stats.TxPackets)
	}

	if data, err := ioutil.ReadFile(fmt.Sprintf("%s/statistics/rx_errors", basePath)); err == nil {
		fmt.Sscanf(strings.TrimSpace(string(data)), "%d", &stats.RxErrors)
	}

	if data, err := ioutil.ReadFile(fmt.Sprintf("%s/statistics/tx_errors", basePath)); err == nil {
		fmt.Sscanf(strings.TrimSpace(string(data)), "%d", &stats.TxErrors)
	}

	if data, err := ioutil.ReadFile(fmt.Sprintf("%s/statistics/rx_dropped", basePath)); err == nil {
		fmt.Sscanf(strings.TrimSpace(string(data)), "%d", &stats.RxDropped)
	}

	if data, err := ioutil.ReadFile(fmt.Sprintf("%s/statistics/tx_dropped", basePath)); err == nil {
		fmt.Sscanf(strings.TrimSpace(string(data)), "%d", &stats.TxDropped)
	}

	// Get IP address using net package
	stats.IP = getInterfaceIP(ifName)

	// Fix wwan0 operstate: kernel reports "unknown" for cellular interfaces
	// but if we have an IP and LTE is connected with carrier info, it's actually "up"
	if ifName == "wwan0" && stats.State == "unknown" {
		lteStatus := GetCurrentLTEStatus()
		if lteStatus.Connected && stats.IP != "" && lteStatus.Operator != "" {
			stats.State = "up"
		}
	}

	return stats
}

// getInterfaceIP gets the IP address of a network interface
func getInterfaceIP(ifName string) string {
	iface, err := net.InterfaceByName(ifName)
	if err != nil {
		return ""
	}

	addrs, err := iface.Addrs()
	if err != nil {
		return ""
	}

	for _, addr := range addrs {
		// Check if it's an IPv4 address
		if ipnet, ok := addr.(*net.IPNet); ok && ipnet.IP.To4() != nil {
			return ipnet.IP.String()
		}
	}

	return ""
}

// GetNetworkStats returns a copy of current network stats
func GetNetworkStats() NetworkStats {
	networkStatsMutex.RLock()
	defer networkStatsMutex.RUnlock()

	// Return a copy to avoid race conditions
	statsCopy := NetworkStats{
		Interfaces: make(map[string]NetworkInterfaceStats),
		Timestamp:  networkStats.Timestamp,
	}

	for k, v := range networkStats.Interfaces {
		statsCopy.Interfaces[k] = v
	}

	return statsCopy
}
