package main

import (
	"encoding/binary"
	"fmt"
	"strings"
	"time"

	"tinygo.org/x/bluetooth"

	tea "github.com/charmbracelet/bubbletea"
)

var hundredthKPHPerMPH = 160.934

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

// encodeSpeedCommand converts mph to FTMS speed command bytes.
// Returns [0x02, low_byte, high_byte] where speed is in 0.01 km/h units.
func encodeSpeedCommand(mph float64) []byte {
	value := mph * hundredthKPHPerMPH
	if value < 0 {
		value = 0
	}
	if value > float64(^uint16(0)) {
		value = float64(^uint16(0))
	}

	cmd := []byte{0x02, 0x00, 0x00}
	binary.LittleEndian.PutUint16(cmd[1:], uint16(value))
	return cmd
}

// encodeStartResumeCommand returns the FTMS Start or Resume opcode.
func encodeStartResumeCommand() []byte {
	return []byte{0x07}
}

// encodePauseCommand returns the FTMS Stop or Pause opcode with Pause parameter.
func encodePauseCommand() []byte {
	return []byte{0x08, 0x02}
}

// decodeTreadmillSpeed decodes 2-byte FTMS speed to mph.
// Input: 2-byte speed value [low_byte, high_byte] in 0.01 km/h units (little-endian).
// Output: Speed in mph, or error if invalid format.
func decodeTreadmillSpeed(data []byte) (float64, error) {
	if len(data) != 2 {
		return 0, fmt.Errorf("invalid format: expected 2 bytes, got %d", len(data))
	}

	value := int(data[0]) | (int(data[1]) << 8)
	mph := float64(value) / hundredthKPHPerMPH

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
func InitBLEConnection(msgChan chan tea.Msg, treadmillAddress string) tea.Cmd {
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

		// Find treadmill data and control characteristics
		chars, err := ftmsService.DiscoverCharacteristics(nil)
		if err != nil {
			return BLEErrorMsg{Err: fmt.Errorf("discover characteristics: %w", err)}
		}

		var dataChar *bluetooth.DeviceCharacteristic
		var controlChar *bluetooth.DeviceCharacteristic
		for i := range chars {
			switch chars[i].UUID().String() {
			case ftmsTreadmillDataUUID:
				dataChar = &chars[i]
			case ftmsControlUUID:
				controlChar = &chars[i]
			}
		}
		if dataChar == nil {
			return BLEErrorMsg{Err: fmt.Errorf("treadmill data characteristic not found")}
		}
		if controlChar == nil {
			return BLEErrorMsg{Err: fmt.Errorf("control characteristic not found")}
		}

		// Request control before subscribing (FTMS requires Write with response)
		if _, err := controlChar.Write([]byte{0x00}); err != nil {
			return BLEErrorMsg{Err: fmt.Errorf("request control: %w", err)}
		}

		// Subscribe to notifications
		if err := subscribeToNotifications(dataChar, msgChan); err != nil {
			return BLEErrorMsg{Err: fmt.Errorf("subscribe to notifications: %w", err)}
		}

		return BLEConnectedMsg{ControlChar: controlChar}
	}
}
