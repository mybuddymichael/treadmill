package main

import "fmt"

// decodeTreadmillSpeed decodes FTMS speed status bytes to mph.
// Input: 2-byte speed value [low_byte, high_byte] in 0.01 km/h units (little-endian).
// Output: Speed in mph, or error if invalid format.
func decodeTreadmillSpeed(data []byte) (float64, error) {
	if len(data) != 2 {
		return 0, fmt.Errorf("invalid format: expected 2 bytes, got %d", len(data))
	}

	value := int(data[0]) | (int(data[1]) << 8)
	kmh := float64(value) / 100.0
	mph := kmh / 1.60934

	return mph, nil
}
