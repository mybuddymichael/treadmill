package main

import (
	"fmt"
	"strings"
	"time"

	"tinygo.org/x/bluetooth"

	tea "github.com/charmbracelet/bubbletea"
)

// notifiable abstracts notification subscription for testing.
type notifiable interface {
	EnableNotifications(callback func([]byte)) error
}

// connectDevice connects to a BLE device at the specified address.
func connectDevice(addrStr string) (*bluetooth.Device, error) {
	// Parse address (UUID on macOS)
	var addr bluetooth.Address
	addr.Set(addrStr)

	// Connect to device
	device, err := connector.Connect(addr, bluetooth.ConnectionParams{})
	if err != nil {
		return nil, fmt.Errorf("connect: %w", err)
	}

	return device, nil
}

// decodeTreadmillSpeed decodes 2-byte FTMS speed to mph.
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

// decodeFTMSPayload extracts instantaneous speed from a full FTMS Treadmill Data characteristic payload.
// FTMS Treadmill Data format: [flags (1), status_code (1), speed (2), ...]
// Speed is a 16-bit little-endian value in 0.01 km/h units.
// Returns speed in mph, or error if payload is malformed.
func decodeFTMSPayload(payload []byte) (float64, error) {
	if len(payload) < 4 {
		return 0, fmt.Errorf("payload too short: expected at least 4 bytes, got %d", len(payload))
	}

	// Speed is at bytes[2:4]
	return decodeTreadmillSpeed(payload[2:4])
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

		mph, err := decodeFTMSPayload(buf)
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

// InitBLEConnection connects to the treadmill and subscribes to notifications,
// returning a Bubble Tea command.
func InitBLEConnection(msgChan chan tea.Msg) tea.Cmd {
	return func() tea.Msg {
		// Scan briefly to populate device cache before connecting
		found := false
		var scanErr error
		targetAddr := strings.ToLower(treadmillAddress)
		err := adapter.Scan(func(_ *bluetooth.Adapter, result bluetooth.ScanResult) {
			if result.Address.String() == targetAddr || found {
				found = true
				scanErr = adapter.StopScan()
			}
		})
		if err != nil {
			return BLEErrorMsg{Err: fmt.Errorf("scan failed: %w", err)}
		}
		if scanErr != nil {
			return BLEErrorMsg{Err: fmt.Errorf("stop scan failed: %w", scanErr)}
		}

		device, err := connectDevice(treadmillAddress)
		if err != nil {
			return BLEErrorMsg{Err: err}
		}
		// Note: Device stays connected for the lifetime of the app
		// Normally we'd defer disconnect, but we need it to stay alive for notifications

		// Discover FTMS service
		services, err := device.DiscoverServices(nil)
		if err != nil {
			return BLEErrorMsg{Err: fmt.Errorf("discover services: %w", err)}
		}

		var ftmsService bluetooth.DeviceService
		for _, service := range services {
			if service.UUID().String() == ftmsServiceUUID {
				ftmsService = service
				break
			}
		}
		if ftmsService.UUID().String() != ftmsServiceUUID {
			return BLEErrorMsg{Err: fmt.Errorf("FTMS service not found")}
		}

		// Find treadmill data characteristic
		chars, err := ftmsService.DiscoverCharacteristics(nil)
		if err != nil {
			return BLEErrorMsg{Err: fmt.Errorf("discover characteristics: %w", err)}
		}

		var dataChar *bluetooth.DeviceCharacteristic
		for i := range chars {
			if chars[i].UUID().String() == ftmsTreadmillDataUUID {
				dataChar = &chars[i]
				break
			}
		}
		if dataChar == nil {
			return BLEErrorMsg{Err: fmt.Errorf("treadmill data characteristic not found")}
		}

		// Subscribe to notifications
		if err := subscribeToNotifications(dataChar, msgChan); err != nil {
			return BLEErrorMsg{Err: fmt.Errorf("subscribe to notifications: %w", err)}
		}

		return BLEConnectedMsg{}
	}
}
