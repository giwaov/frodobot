package main

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
)

// RTKConfig holds the configuration for NTRIP connection
type RTKConfig struct {
	Enabled                 bool   `json:"enabled"`
	Service                 string `json:"service"`
	Host                    string `json:"host"`
	Port                    int    `json:"port"`
	Mountpoint              string `json:"mountpoint"`
	Username                string `json:"username"`
	Password                string `json:"password"`
	GGAIntervalSeconds      int    `json:"gga_interval_seconds"`
	ReconnectIntervalSeconds int   `json:"reconnect_interval_seconds"`
}

// RTKPreset holds preset configurations for common NTRIP services
type RTKPreset struct {
	Name  string    `json:"name"`
	Notes string    `json:"notes"`
	Config RTKConfig `json:"config"`
}

// GetRTKPresets returns a list of common NTRIP service presets
func GetRTKPresets() []RTKPreset {
	return []RTKPreset{
		{
			Name:  "GeodNet",
			Notes: "Requires subscription - automatic base station selection",
			Config: RTKConfig{
				Host:                    "rtk.geodnet.com",
				Port:                    2101,
				Mountpoint:              "AUTO",
				Username:                "",
				Password:                "",
				GGAIntervalSeconds:      10,
				ReconnectIntervalSeconds: 30,
			},
		},
		{
			Name:  "RTK2Go",
			Notes: "Free - requires registration and mountpoint selection",
			Config: RTKConfig{
				Host:                    "rtk2go.com",
				Port:                    2101,
				Mountpoint:              "",
				Username:                "",
				Password:                "none",
				GGAIntervalSeconds:      10,
				ReconnectIntervalSeconds: 30,
			},
		},
		{
			Name:  "Emlid Caster",
			Notes: "Free tier available - requires registration",
			Config: RTKConfig{
				Host:                    "caster.emlid.com",
				Port:                    2101,
				Mountpoint:              "",
				Username:                "",
				Password:                "",
				GGAIntervalSeconds:      10,
				ReconnectIntervalSeconds: 30,
			},
		},
		{
			Name:  "Custom",
			Notes: "Configure your own NTRIP caster",
			Config: RTKConfig{
				Host:                    "",
				Port:                    2101,
				Mountpoint:              "",
				Username:                "",
				Password:                "",
				GGAIntervalSeconds:      10,
				ReconnectIntervalSeconds: 30,
			},
		},
	}
}

// loadRTKConfig loads RTK configuration from /data/rtk_config.json
func loadRTKConfig() *RTKConfig {
	data, err := os.ReadFile("/data/rtk_config.json")
	if err != nil {
		log.Printf("No RTK config file found, RTK disabled by default")
		return &RTKConfig{
			Enabled:                 false,
			GGAIntervalSeconds:      10,
			ReconnectIntervalSeconds: 30,
		}
	}

	var config RTKConfig
	if err := json.Unmarshal(data, &config); err != nil {
		log.Printf("Failed to parse RTK config file: %v", err)
		return &RTKConfig{
			Enabled:                 false,
			GGAIntervalSeconds:      10,
			ReconnectIntervalSeconds: 30,
		}
	}

	log.Printf("Loaded RTK config: enabled=%v, host=%s:%d, mountpoint=%s",
		config.Enabled, config.Host, config.Port, config.Mountpoint)
	return &config
}

// saveRTKConfig saves RTK configuration to /data/rtk_config.json
func saveRTKConfig(config *RTKConfig) error {
	data, err := json.MarshalIndent(config, "", "\t")
	if err != nil {
		return fmt.Errorf("failed to marshal RTK config: %v", err)
	}

	if err := os.WriteFile("/data/rtk_config.json", data, 0600); err != nil {
		return fmt.Errorf("failed to write RTK config file: %v", err)
	}

	log.Printf("Saved RTK config: enabled=%v, host=%s:%d, mountpoint=%s",
		config.Enabled, config.Host, config.Port, config.Mountpoint)
	return nil
}
