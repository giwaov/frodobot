package main

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
)

// OrientationOffsets stores roll, pitch, and yaw offsets
type OrientationOffsets struct {
	Roll  float64 `json:"roll"`
	Pitch float64 `json:"pitch"`
	Yaw   float64 `json:"yaw"`
}

// Load orientation offsets from /data/orientation_offset.json
func loadOrientationOffsets() {
	data, err := os.ReadFile("/data/orientation_offset.json")
	if err != nil {
		// Try to migrate from old yaw_offset.json
		if err := migrateYawOffset(); err != nil {
			log.Printf("No orientation offset file found, using defaults (0°, 0°, 0°)")
		}
		return
	}

	var offsets OrientationOffsets
	if err := json.Unmarshal(data, &offsets); err != nil {
		log.Printf("Failed to parse orientation offset file: %v", err)
		return
	}

	orientationOffsetMutex.Lock()
	orientationOffset = offsets
	orientationOffsetMutex.Unlock()

	log.Printf("Loaded orientation offsets: Roll=%.1f°, Pitch=%.1f°, Yaw=%.1f°",
		offsets.Roll, offsets.Pitch, offsets.Yaw)
}

// Save orientation offsets to /data/orientation_offset.json
func saveOrientationOffsets(offsets OrientationOffsets) error {
	data, err := json.MarshalIndent(offsets, "", "\t")
	if err != nil {
		return fmt.Errorf("failed to marshal orientation offsets: %v", err)
	}

	if err := os.WriteFile("/data/orientation_offset.json", data, 0644); err != nil {
		return fmt.Errorf("failed to write orientation offset file: %v", err)
	}

	log.Printf("Saved orientation offsets: Roll=%.1f°, Pitch=%.1f°, Yaw=%.1f°",
		offsets.Roll, offsets.Pitch, offsets.Yaw)
	return nil
}

// Migrate old yaw_offset.json to new orientation_offset.json format
func migrateYawOffset() error {
	data, err := os.ReadFile("/data/yaw_offset.json")
	if err != nil {
		return err
	}

	var oldConfig struct {
		YawOffset int `json:"yaw_offset"`
	}
	if err := json.Unmarshal(data, &oldConfig); err != nil {
		return err
	}

	// Create new format with migrated yaw offset
	offsets := OrientationOffsets{
		Roll:  0,
		Pitch: 0,
		Yaw:   float64(oldConfig.YawOffset),
	}

	if err := saveOrientationOffsets(offsets); err != nil {
		return err
	}

	orientationOffsetMutex.Lock()
	orientationOffset = offsets
	orientationOffsetMutex.Unlock()

	log.Printf("Migrated yaw offset %d° to orientation offsets", oldConfig.YawOffset)
	return nil
}
