package main

import (
	"fmt"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

// notifiable abstracts notification subscription for testing.
type notifiable interface {
	EnableNotifications(callback func([]byte)) error
}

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

// subscribeToNotifications enables BLE notifications and writes decoded speed to msgChan.
func subscribeToNotifications(char notifiable, msgChan chan tea.Msg) error {
	return char.EnableNotifications(func(buf []byte) {
		defer func() {
			if r := recover(); r != nil {
				// Swallow panic to prevent BLE stack crash
				_ = r
			}
		}()

		// FTMS Treadmill Data format: [flags, speed_low, speed_high, ...]
		// Extract 2-byte speed value
		if len(buf) < 3 {
			return
		}

		mph, err := decodeTreadmillSpeed(buf[1:3])
		if err != nil {
			return
		}

		msg := BLEStatusMsg{
			Speed:     mph,
			Timestamp: time.Now(),
		}

		// Non-blocking send to prevent goroutine stall
		select {
		case msgChan <- msg:
		default:
		}
	})
}
