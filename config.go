package main

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
)

// Load yaw offset from /data/yaw_offset.json
func loadYawOffset() {
	data, err := os.ReadFile("/data/yaw_offset.json")
	if err != nil {
		log.Printf("No yaw offset file found, using default 0°")
		return
	}

	var config struct {
		YawOffset int `json:"yaw_offset"`
	}
	if err := json.Unmarshal(data, &config); err != nil {
		log.Printf("Failed to parse yaw offset file: %v", err)
		return
	}

	yawOffsetMutex.Lock()
	yawOffset = config.YawOffset
	yawOffsetMutex.Unlock()

	log.Printf("Loaded yaw offset: %d°", config.YawOffset)
}

// Save yaw offset to /data/yaw_offset.json
func saveYawOffset(offset int) error {
	config := map[string]int{
		"yaw_offset": offset,
	}

	data, err := json.MarshalIndent(config, "", "\t")
	if err != nil {
		return fmt.Errorf("failed to marshal yaw offset: %v", err)
	}

	if err := os.WriteFile("/data/yaw_offset.json", data, 0644); err != nil {
		return fmt.Errorf("failed to write yaw offset file: %v", err)
	}

	log.Printf("Saved yaw offset: %d°", offset)
	return nil
}
