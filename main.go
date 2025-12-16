// Package main provides BLE control for FTMS-compatible treadmills.
package main

import (
	"fmt"
	"math"
	"os"
	"os/signal"
	"time"

	"github.com/eiannone/keyboard"
	"tinygo.org/x/bluetooth"
)

// Connector abstracts BLE device connections for testing
type Connector interface {
	Connect(addr bluetooth.Address, params bluetooth.ConnectionParams) (*bluetooth.Device, error)
}

type realConnector struct {
	adapter *bluetooth.Adapter
}

func (c *realConnector) Connect(addr bluetooth.Address, params bluetooth.ConnectionParams) (*bluetooth.Device, error) {
	device, err := c.adapter.Connect(addr, params)
	if err != nil {
		return nil, err
	}
	return &device, nil
}

var (
	adapter             = bluetooth.DefaultAdapter
	connector Connector = &realConnector{adapter}
)

var serviceNames = map[string]string{
	"0000180a-0000-1000-8000-00805f9b34fb": "Device Information",
	"0000fff0-0000-1000-8000-00805f9b34fb": "Vendor Specific (FFF0)",
	"0000fee0-0000-1000-8000-00805f9b34fb": "Vendor Specific (FEE0)",
	"00001826-0000-1000-8000-00805f9b34fb": "Fitness Machine Service",
	"00001100-0000-1000-8000-00805f9b34fb": "Vendor Specific (1100)",
}

const (
	ftmsServiceUUID      = "00001826-0000-1000-8000-00805f9b34fb"
	treadmillDataUUID    = "00002acd-0000-1000-8000-00805f9b34fb"
	ftmsStatusUUID       = "00002ada-0000-1000-8000-00805f9b34fb"
	ftmsControlUUID      = "00002ad9-0000-1000-8000-00805f9b34fb"
	minSpeedMph          = 0.6
	maxSpeedMph          = 1.4
	ftmsSetTargetSpeedOp = 0x02
	ftmsSetPauseResumeOp = 0x00
)

var characteristicNames = map[string]string{
	// Device Information (180A)
	"00002a23-0000-1000-8000-00805f9b34fb": "System ID",
	"00002a24-0000-1000-8000-00805f9b34fb": "Model Number",
	"00002a25-0000-1000-8000-00805f9b34fb": "Serial Number",
	"00002a26-0000-1000-8000-00805f9b34fb": "Firmware Version",
	"00002a27-0000-1000-8000-00805f9b34fb": "Hardware Version",
	"00002a28-0000-1000-8000-00805f9b34fb": "Software Version",
	"00002a29-0000-1000-8000-00805f9b34fb": "Manufacturer",
	"00002a2a-0000-1000-8000-00805f9b34fb": "IEEE Regulatory Cert",
	"00002a50-0000-1000-8000-00805f9b34fb": "PnP ID",
	// Fitness Machine Service (1826)
	"00002acc-0000-1000-8000-00805f9b34fb": "Fitness Machine Features",
	"00002acd-0000-1000-8000-00805f9b34fb": "Treadmill Data",
	"00002ad3-0000-1000-8000-00805f9b34fb": "Training Status",
	"00002ad4-0000-1000-8000-00805f9b34fb": "Supported Speed Range",
	"00002ad9-0000-1000-8000-00805f9b34fb": "Fitness Machine Control Point",
	"00002ada-0000-1000-8000-00805f9b34fb": "Fitness Machine Status",
	// Vendor Specific
	"0000fff1-0000-1000-8000-00805f9b34fb": "Vendor Char (FFF1)",
	"0000fff2-0000-1000-8000-00805f9b34fb": "Vendor Char (FFF2)",
	"0000fee1-0000-1000-8000-00805f9b34fb": "Vendor Char (FEE1)",
	"0000fee2-0000-1000-8000-00805f9b34fb": "Vendor Char (FEE2)",
	"00001101-0000-1000-8000-00805f9b34fb": "Vendor Char (1101)",
}

// mphToBytes converts mph to FTMS Set Target Speed command bytes.
// Returns [opcode, low_byte, high_byte] where speed is in 0.01 km/h units (little-endian).
func mphToBytes(mph float64) []byte {
	kmh := mph * 1.60934              // Convert mph to km/h
	value := uint16(kmh * 100)        // Convert to 0.01 km/h units
	low := byte(value & 0xFF)         // Low byte
	high := byte((value >> 8) & 0xFF) // High byte
	return []byte{ftmsSetTargetSpeedOp, low, high}
}

// validateSpeed clamps speed to safe 0.6-1.4 mph range.
func validateSpeed(mph float64) float64 {
	rounded := math.Round(mph*10) / 10 // Round to 0.1 precision
	if rounded < minSpeedMph {
		return minSpeedMph
	}
	if rounded > maxSpeedMph {
		return maxSpeedMph
	}
	return rounded
}

// speedController manages speed changes with rate limiting
type speedController struct {
	currentSpeed  float64
	lastWriteTime time.Time
}

const rateLimitInterval = 200 * time.Millisecond

// handleChange applies a delta to speed, respecting rate limiting
func (sc *speedController) handleChange(delta float64) (float64, error) {
	// Check rate limit
	if time.Since(sc.lastWriteTime) < rateLimitInterval {
		return sc.currentSpeed, fmt.Errorf("rate limited: wait %.0fms before next change", rateLimitInterval.Seconds()*1000)
	}

	// Apply delta and validate
	newSpeed := sc.currentSpeed + delta
	newSpeed = validateSpeed(newSpeed)

	sc.currentSpeed = newSpeed
	sc.lastWriteTime = time.Now()
	return newSpeed, nil
}

// handleKeyboardEvent processes keyboard input and returns new speed, quit flag, and error
func handleKeyboardEvent(key string, currentSpeed float64) (float64, bool, error) {
	switch key {
	case "ArrowUp":
		newSpeed := currentSpeed + 0.1
		return validateSpeed(newSpeed), false, nil
	case "ArrowDown":
		newSpeed := currentSpeed - 0.1
		return validateSpeed(newSpeed), false, nil
	case "Return":
		// Enter key: pause/resume (speed unchanged, signal via return value)
		return currentSpeed, false, nil
	case "q":
		return currentSpeed, true, nil
	default:
		return currentSpeed, false, nil
	}
}

// findAndWriteSpeed finds the FTMS control characteristic and writes command bytes to it.
// Used by controlDevice for both speed and pause/resume commands.
func findAndWriteSpeed(device *bluetooth.Device, commandBytes []byte) (int, error) {
	// Get FTMS service
	services, err := device.DiscoverServices(nil)
	if err != nil {
		return 0, fmt.Errorf("discover services: %w", err)
	}

	var ftmsService bluetooth.DeviceService
	for _, service := range services {
		if service.UUID().String() == ftmsServiceUUID {
			ftmsService = service
			break
		}
	}
	if ftmsService.UUID().String() != ftmsServiceUUID {
		return 0, fmt.Errorf("FTMS service not found")
	}

	// Find control characteristic
	controlChar, err := findCharacteristic(bluetoothDeviceService{ftmsService}, ftmsControlUUID)
	if err != nil {
		return 0, fmt.Errorf("find control characteristic: %w", err)
	}

	// Write command bytes
	n, err := controlChar.WriteWithoutResponse(commandBytes)
	if err != nil {
		return 0, fmt.Errorf("write command: %w", err)
	}

	return n, nil
}

// writeSpeed writes a speed command to the FTMS control characteristic (used by controlDevice in qzy2)
//
//nolint:unused
func writeSpeed(device *bluetooth.Device, mph float64) error {
	speedBytes := mphToBytes(mph)
	_, err := findAndWriteSpeed(device, speedBytes)
	return err
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	// Enable BLE stack
	if err := adapter.Enable(); err != nil {
		return fmt.Errorf("enable BLE stack: %w", err)
	}

	if len(os.Args) < 2 {
		return scanDevices()
	}

	cmd := os.Args[1]
	switch cmd {
	case "inspect":
		if len(os.Args) < 3 {
			return fmt.Errorf("usage: tread inspect <ADDRESS>")
		}
		return inspectDevice(os.Args[2])
	case "monitor":
		if len(os.Args) < 3 {
			return fmt.Errorf("usage: tread monitor [--all-notifications] <ADDRESS>")
		}
		allNotifications := false
		addr := os.Args[2]
		if os.Args[2] == "--all-notifications" {
			if len(os.Args) < 4 {
				return fmt.Errorf("usage: tread monitor [--all-notifications] <ADDRESS>")
			}
			allNotifications = true
			addr = os.Args[3]
		}
		return monitorDevice(addr, allNotifications)
	case "control":
		if len(os.Args) < 3 {
			return fmt.Errorf("usage: tread control <ADDRESS>")
		}
		return controlDevice(os.Args[2])
	default:
		// Backward compat: bare address calls inspect
		return inspectDevice(cmd)
	}
}

func scanDevices() error {
	fmt.Println("Scanning for BLE devices...")

	// Track seen devices
	seen := make(map[string]bool)

	// Start scanning in goroutine (Scan blocks until stopped)
	go func() {
		err := adapter.Scan(func(_ *bluetooth.Adapter, result bluetooth.ScanResult) {
			addr := result.Address.String()
			if seen[addr] {
				return
			}
			seen[addr] = true

			name := result.LocalName()
			if name == "" {
				name = "<unknown>"
			}
			fmt.Printf("%-30s %s (RSSI: %d dBm)\n", name, addr, result.RSSI)
		})
		if err != nil {
			fmt.Printf("scan error: %v\n", err)
		}
	}()

	// Scan for 2 seconds then stop
	time.Sleep(2 * time.Second)
	if err := adapter.StopScan(); err != nil {
		return fmt.Errorf("stop scan: %w", err)
	}
	fmt.Printf("\nFound %d unique devices\n", len(seen))
	return nil
}

func connectDevice(addrStr string) (*bluetooth.Device, error) {
	// Parse address (UUID on macOS)
	var addr bluetooth.Address
	addr.Set(addrStr)

	// Connect to device
	fmt.Println("Connecting...")
	device, err := connector.Connect(addr, bluetooth.ConnectionParams{})
	if err != nil {
		return nil, fmt.Errorf("connect: %w", err)
	}

	return device, nil
}

// DeviceService abstracts BLE service operations for testing
type DeviceService interface {
	DiscoverCharacteristics(uuids []bluetooth.UUID) ([]bluetooth.DeviceCharacteristic, error)
}

// CharacteristicDecoder is a function that decodes characteristic data to a string
type CharacteristicDecoder func(data []byte) string

// bluetoothDeviceService wraps bluetooth.DeviceService to implement DeviceService interface
type bluetoothDeviceService struct {
	bluetooth.DeviceService
}

func (s bluetoothDeviceService) DiscoverCharacteristics(uuids []bluetooth.UUID) ([]bluetooth.DeviceCharacteristic, error) {
	return s.DeviceService.DiscoverCharacteristics(uuids)
}

func findCharacteristic(service DeviceService, uuid string) (*bluetooth.DeviceCharacteristic, error) {
	chars, err := service.DiscoverCharacteristics(nil)
	if err != nil {
		return nil, fmt.Errorf("discover characteristics: %w", err)
	}

	for _, char := range chars {
		if char.UUID().String() == uuid {
			return &char, nil
		}
	}
	return nil, fmt.Errorf("characteristic %s not found", uuid)
}

// getDecoderForUUID returns the appropriate decoder function for a characteristic UUID
func getDecoderForUUID(uuid string) CharacteristicDecoder {
	switch uuid {
	case treadmillDataUUID:
		return decodeTreadmillData
	case ftmsStatusUUID:
		return decodeFitnessMachineStatus
	default:
		// Fallback: return hex decoder
		return func(data []byte) string {
			return fmt.Sprintf("% x", data)
		}
	}
}

// NotifiableCharacteristic represents a characteristic that supports notifications
type NotifiableCharacteristic struct {
	Char     *bluetooth.DeviceCharacteristic
	CharName string
	UUID     string
}

// discoverAllNotifiableChars finds all characteristics across all services
// Returns all characteristics (not just notifiable ones) with friendly names
func discoverAllNotifiableChars(device *bluetooth.Device) ([]NotifiableCharacteristic, error) {
	services, err := device.DiscoverServices(nil)
	if err != nil {
		return nil, fmt.Errorf("discover services: %w", err)
	}

	var allChars []NotifiableCharacteristic

	for _, service := range services {
		chars, err := service.DiscoverCharacteristics(nil)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Warning: discover characteristics for service %s: %v\n", service.UUID().String(), err)
			continue
		}

		for i := range chars {
			char := chars[i]
			charUUID := char.UUID().String()
			charName := characteristicNames[charUUID]
			if charName == "" {
				charName = charUUID
			}
			allChars = append(allChars, NotifiableCharacteristic{
				Char:     &chars[i],
				CharName: charName,
				UUID:     charUUID,
			})
		}
	}

	return allChars, nil
}

func monitorDevice(addrStr string, allNotifications bool) error {
	fmt.Printf("Connecting to %s...\n\n", addrStr)

	device, err := connectDevice(addrStr)
	if err != nil {
		return fmt.Errorf("connect device: %w", err)
	}
	defer func() {
		if err := device.Disconnect(); err != nil {
			fmt.Fprintf(os.Stderr, "Disconnect error: %v\n", err)
		}
	}()
	fmt.Printf("Connected\n\n")

	var charsToMonitor []NotifiableCharacteristic
	monitored := 0

	if allNotifications {
		// Discover all characteristics across all services
		fmt.Println("Discovering all characteristics...")
		allChars, err := discoverAllNotifiableChars(device)
		if err != nil {
			return fmt.Errorf("discover characteristics: %w", err)
		}
		charsToMonitor = allChars
		fmt.Printf("Found %d characteristics\n\n", len(allChars))
	} else {
		// Default: monitor only TREADMILL_DATA and STATUS
		services, err := device.DiscoverServices([]bluetooth.UUID{
			bluetooth.NewUUID([16]byte{
				0x00, 0x00, 0x18, 0x26, 0x00, 0x00, 0x10, 0x00,
				0x80, 0x00, 0x00, 0x80, 0x5f, 0x9b, 0x34, 0xfb,
			}),
		})
		if err != nil {
			return fmt.Errorf("discover FTMS service: %w", err)
		}

		if len(services) == 0 {
			return fmt.Errorf("FTMS service not found")
		}

		ftmsService := services[0]

		// Find the two default characteristics
		for _, uuid := range []string{treadmillDataUUID, ftmsStatusUUID} {
			char, err := findCharacteristic(bluetoothDeviceService{ftmsService}, uuid)
			if err == nil {
				charName := characteristicNames[uuid]
				if charName == "" {
					charName = uuid
				}
				charsToMonitor = append(charsToMonitor, NotifiableCharacteristic{
					Char:     char,
					CharName: charName,
					UUID:     uuid,
				})
			}
		}
	}

	// Enable notifications on discovered characteristics
	for _, charInfo := range charsToMonitor {
		// Capture for closure
		captured := charInfo

		err := captured.Char.EnableNotifications(func(buf []byte) {
			defer func() {
				if r := recover(); r != nil {
					fmt.Fprintf(os.Stderr, "[ERROR] Callback panic in %s: %v\n", captured.UUID, r)
				}
			}()

			timestamp := time.Now().Format("15:04:05.000")

			// Use decoder for characteristic with panic recovery
			decoder := getDecoderForUUID(captured.UUID)
			var decoded string
			func() {
				defer func() {
					if r := recover(); r != nil {
						decoded = fmt.Sprintf("[DECODER ERROR] %v (data: % x)", r, buf)
					}
				}()
				decoded = decoder(buf)
			}()

			fmt.Printf("[%s] %s | %s\n", timestamp, captured.CharName, decoded)
		})

		if err != nil {
			fmt.Printf("✗ Could not monitor %s: %v\n", charInfo.UUID, err)
		} else {
			fmt.Printf("✓ Monitoring %s\n", charInfo.UUID)
			monitored++
		}
	}

	if monitored == 0 {
		return fmt.Errorf("no characteristics to monitor")
	}

	fmt.Println("\n=== MONITORING ACTIVE ===")
	fmt.Println("Use treadmill controls/app to generate notifications")
	fmt.Println("Press Ctrl+C to stop")

	// Keep connection alive
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt)
	<-sigChan

	fmt.Println("\n\n=== MONITORING STOPPED ===")
	return nil
}

func controlDevice(addrStr string) error {
	fmt.Printf("Connecting to %s for interactive control...\n\n", addrStr)

	device, err := connectDevice(addrStr)
	if err != nil {
		return fmt.Errorf("connect device: %w", err)
	}
	defer func() {
		if err := device.Disconnect(); err != nil {
			fmt.Fprintf(os.Stderr, "Disconnect error: %v\n", err)
		}
	}()

	fmt.Println("Connected: true")

	// Request FTMS control
	fmt.Println("\nRequesting FTMS control...")
	controlCmd := []byte{ftmsSetPauseResumeOp}
	_, err = findAndWriteSpeed(device, controlCmd)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Warning: Could not request control: %v\n", err)
	} else {
		fmt.Println("✓ Control requested (bytes: 00)")
	}

	// Initialize keyboard listener
	if err := keyboard.Open(); err != nil {
		return fmt.Errorf("initialize keyboard: %w", err)
	}
	defer func() {
		if err := keyboard.Close(); err != nil {
			fmt.Fprintf(os.Stderr, "Close keyboard error: %v\n", err)
		}
	}()

	fmt.Println("\nControls: ↑ (faster), ↓ (slower), ENTER (pause/resume), q (quit)")
	fmt.Println("Default speed: 1.0 mph")

	// Initialize speed controller with default speed
	sc := &speedController{
		currentSpeed:  1.0,
		lastWriteTime: time.Now().Add(-rateLimitInterval), // Allow first write immediately
	}

	// Event loop: read keyboard input and handle commands
	for {
		// Read single character with timeout
		char, key, err := keyboard.GetKey()
		if err != nil {
			return fmt.Errorf("keyboard input: %w", err)
		}

		// Convert key to string for handleKeyboardEvent
		var keyStr string
		switch key {
		case keyboard.KeyArrowUp:
			keyStr = "ArrowUp"
		case keyboard.KeyArrowDown:
			keyStr = "ArrowDown"
		case keyboard.KeyEnter:
			keyStr = "Return"
		case keyboard.KeyCtrlC:
			keyStr = "q" // Treat Ctrl+C as quit
		default:
			if char != 0 {
				keyStr = string(char)
			} else {
				continue
			}
		}

		// Handle keyboard event
		newSpeed, shouldQuit, err := handleKeyboardEvent(keyStr, sc.currentSpeed)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			continue
		}

		if shouldQuit {
			fmt.Println("\nShutting down...")
			break
		}

		// Handle speed change (arrow keys)
		if newSpeed != sc.currentSpeed {
			newSpeed, err := sc.handleChange(newSpeed - sc.currentSpeed)
			if err != nil {
				fmt.Fprintf(os.Stderr, "%v\n", err)
				continue
			}

			// Write speed to device
			speedBytes := mphToBytes(newSpeed)
			_, err = findAndWriteSpeed(device, speedBytes)
			if err != nil {
				fmt.Fprintf(os.Stderr, "Write error: %v\n", err)
				continue
			}

			fmt.Printf("Speed: %.1f mph (bytes: % x)\n", newSpeed, speedBytes)
		}

		// Handle pause/resume (Enter key)
		if keyStr == "Return" {
			pauseBytes := []byte{ftmsSetPauseResumeOp}
			_, err := findAndWriteSpeed(device, pauseBytes)
			if err != nil {
				fmt.Fprintf(os.Stderr, "Write error: %v\n", err)
				continue
			}
			fmt.Printf("Pause/Resume sent (bytes: % x)\n", pauseBytes)
		}
	}

	return nil
}

func inspectDevice(addrStr string) error {
	fmt.Printf("Inspecting device: %s\n\n", addrStr)

	device, err := connectDevice(addrStr)
	if err != nil {
		return fmt.Errorf("connect device: %w", err)
	}
	defer func() {
		if err := device.Disconnect(); err != nil {
			fmt.Fprintf(os.Stderr, "Disconnect error: %v\n", err)
		}
	}()

	// Discover services
	fmt.Println("Discovering services...")
	fmt.Println()
	services, err := device.DiscoverServices(nil)
	if err != nil {
		return fmt.Errorf("discover services: %w", err)
	}

	// Iterate through services
	for _, service := range services {
		uuid := service.UUID().String()
		name := serviceNames[uuid]
		if name != "" {
			fmt.Printf("[Service] %s - %s\n", uuid, name)
		} else {
			fmt.Printf("[Service] %s\n", uuid)
		}

		// Discover characteristics
		chars, err := service.DiscoverCharacteristics(nil)
		if err != nil {
			return fmt.Errorf("discover characteristics: %w", err)
		}

		for _, char := range chars {
			uuid := char.UUID().String()
			name := characteristicNames[uuid]
			if name != "" {
				fmt.Printf("  [%s] %s", name, uuid)
			} else {
				fmt.Printf("  %s", uuid)
			}

			// Try to read value
			buf := make([]byte, 512)
			n, err := char.Read(buf)
			if err == nil && n > 0 {
				data := buf[:n]

				// Check for special decoders
				switch uuid {
				case "00002acc-0000-1000-8000-00805f9b34fb":
					// Fitness Machine Features
					fmt.Printf(" = % x", data)
					fmt.Print(decodeFitnessMachineFeatures(data))
				case "00002ad4-0000-1000-8000-00805f9b34fb":
					// Supported Speed Range
					fmt.Printf(" = % x", data)
					fmt.Print(decodeSupportedSpeedRange(data))
				default:
					// Print as string if printable, otherwise hex
					isPrintable := true
					for _, b := range data {
						if b < 32 || b > 126 {
							isPrintable = false
							break
						}
					}
					if isPrintable {
						fmt.Printf(" = %q", string(data))
					} else {
						fmt.Printf(" = % x", data)
					}
				}
			}
			fmt.Println()
		}
		fmt.Println()
	}
	return nil
}

func decodeFitnessMachineFeatures(data []byte) string {
	if len(data) < 8 {
		return ""
	}

	features := uint32(data[0]) | uint32(data[1])<<8 | uint32(data[2])<<16 | uint32(data[3])<<24
	targets := uint32(data[4]) | uint32(data[5])<<8 | uint32(data[6])<<16 | uint32(data[7])<<24

	result := "\n    Features:"
	if features&(1<<0) != 0 {
		result += "\n      - Average Speed"
	}
	if features&(1<<1) != 0 {
		result += "\n      - Cadence"
	}
	if features&(1<<2) != 0 {
		result += "\n      - Total Distance"
	}
	if features&(1<<3) != 0 {
		result += "\n      - Inclination"
	}
	if features&(1<<4) != 0 {
		result += "\n      - Elevation Gain"
	}
	if features&(1<<5) != 0 {
		result += "\n      - Pace"
	}
	if features&(1<<6) != 0 {
		result += "\n      - Step Count"
	}
	if features&(1<<7) != 0 {
		result += "\n      - Resistance Level"
	}
	if features&(1<<8) != 0 {
		result += "\n      - Stride Count"
	}
	if features&(1<<9) != 0 {
		result += "\n      - Expended Energy"
	}
	if features&(1<<10) != 0 {
		result += "\n      - Heart Rate Measurement"
	}
	if features&(1<<11) != 0 {
		result += "\n      - Metabolic Equivalent"
	}
	if features&(1<<12) != 0 {
		result += "\n      - Elapsed Time"
	}
	if features&(1<<13) != 0 {
		result += "\n      - Remaining Time"
	}
	if features&(1<<14) != 0 {
		result += "\n      - Power Measurement"
	}
	if features&(1<<15) != 0 {
		result += "\n      - Force on Belt and Power Output"
	}
	if features&(1<<16) != 0 {
		result += "\n      - User Data Retention"
	}

	result += "\n    Target Settings:"
	if targets&(1<<0) != 0 {
		result += "\n      - Speed Target"
	}
	if targets&(1<<1) != 0 {
		result += "\n      - Inclination Target"
	}
	if targets&(1<<2) != 0 {
		result += "\n      - Resistance Target"
	}
	if targets&(1<<3) != 0 {
		result += "\n      - Power Target"
	}
	if targets&(1<<4) != 0 {
		result += "\n      - Heart Rate Target"
	}
	if targets&(1<<5) != 0 {
		result += "\n      - Targeted Expended Energy"
	}
	if targets&(1<<6) != 0 {
		result += "\n      - Targeted Step Number"
	}
	if targets&(1<<7) != 0 {
		result += "\n      - Targeted Stride Number"
	}
	if targets&(1<<8) != 0 {
		result += "\n      - Targeted Distance"
	}
	if targets&(1<<9) != 0 {
		result += "\n      - Targeted Training Time"
	}
	if targets&(1<<10) != 0 {
		result += "\n      - Targeted Time in Two Heart Rate Zones"
	}
	if targets&(1<<11) != 0 {
		result += "\n      - Targeted Time in Three Heart Rate Zones"
	}
	if targets&(1<<12) != 0 {
		result += "\n      - Targeted Time in Five Heart Rate Zones"
	}
	if targets&(1<<13) != 0 {
		result += "\n      - Indoor Bike Simulation Parameters"
	}
	if targets&(1<<14) != 0 {
		result += "\n      - Wheel Circumference Configuration"
	}
	if targets&(1<<15) != 0 {
		result += "\n      - Spin Down Control"
	}
	if targets&(1<<16) != 0 {
		result += "\n      - Targeted Cadence"
	}

	return result
}

func decodeSupportedSpeedRange(data []byte) string {
	if len(data) < 6 {
		return ""
	}

	minSpeed := uint16(data[0]) | uint16(data[1])<<8
	maxSpeed := uint16(data[2]) | uint16(data[3])<<8
	stepSpeed := uint16(data[4]) | uint16(data[5])<<8

	minKmh := float64(minSpeed) * 0.01
	maxKmh := float64(maxSpeed) * 0.01
	stepKmh := float64(stepSpeed) * 0.01

	minMph := minKmh * 0.621371
	maxMph := maxKmh * 0.621371
	stepMph := stepKmh * 0.621371

	return fmt.Sprintf("\n    Min:  %.2f km/h (%.1f mph)\n    Max:  %.2f km/h (%.1f mph)\n    Step: %.2f km/h (%.1f mph)",
		minKmh, minMph, maxKmh, maxMph, stepKmh, stepMph)
}

func decodeTreadmillData(data []byte) string {
	// Always show hex first (for debugging)
	hex := fmt.Sprintf("% x", data)

	// Try to decode if enough data
	if len(data) < 15 {
		return hex
	}

	// Speed: bytes 2-3 (0.01 km/h, little-endian)
	speed := uint16(data[2]) | uint16(data[3])<<8
	speedKmh := float64(speed) * 0.01
	speedMph := speedKmh * 0.621371

	// Elapsed time: bytes 13-14 (seconds, little-endian)
	elapsed := uint16(data[13]) | uint16(data[14])<<8

	return fmt.Sprintf("%s → Speed: %.2f mph (%.2f km/h), Time: %ds",
		hex, speedMph, speedKmh, elapsed)
}

func decodeFitnessMachineStatus(data []byte) string {
	// Always show hex first (for debugging)
	hex := fmt.Sprintf("% x", data)

	if len(data) < 1 {
		return hex
	}

	opCode := data[0]
	statusMap := map[byte]string{
		0x01: "Reset",
		0x02: "Stopped/Paused",
		0x04: "Start Movement",
		0x05: "Target Speed Changed",
		0x06: "Target Incline Changed",
		0x12: "Control Permission Lost",
	}

	msg, ok := statusMap[opCode]
	if !ok {
		return fmt.Sprintf("%s → Unknown (0x%02x)", hex, opCode)
	}

	// Special handling for 0x02: distinguish between pause (02 02) and workout ended (02 01)
	if opCode == 0x02 && len(data) >= 2 && data[1] == 0x01 {
		msg = "Workout Ended"
	}

	// Decode speed for Target Speed Changed (0x05)
	if opCode == 0x05 && len(data) >= 3 {
		speed := uint16(data[1]) | uint16(data[2])<<8
		speedKmh := float64(speed) * 0.01
		speedMph := speedKmh * 0.621371
		return fmt.Sprintf("%s → %s: %.2f mph (%.2f km/h) (0x%02x)", hex, msg, speedMph, speedKmh, opCode)
	}

	return fmt.Sprintf("%s → %s (0x%02x)", hex, msg, opCode)
}
