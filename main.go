// Package main provides BLE control for FTMS-compatible treadmills.
package main

import (
	"fmt"
	"os"
	"time"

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

func main() {
	// Enable BLE stack
	must("enable BLE stack", adapter.Enable())

	// Check if address provided for inspection
	if len(os.Args) > 1 {
		inspectDevice(os.Args[1])
		return
	}

	scanDevices()
}

func scanDevices() {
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
	must("stop scan", adapter.StopScan())
	fmt.Printf("\nFound %d unique devices\n", len(seen))
}

func connectDevice(addrStr string) *bluetooth.Device {
	// Parse address (UUID on macOS)
	var addr bluetooth.Address
	addr.Set(addrStr)

	// Connect to device
	fmt.Println("Connecting...")
	device, err := connector.Connect(addr, bluetooth.ConnectionParams{})
	must("connect", err)

	return device
}

func inspectDevice(addrStr string) {
	fmt.Printf("Inspecting device: %s\n\n", addrStr)

	device := connectDevice(addrStr)

	// Discover services
	fmt.Println("Discovering services...")
	fmt.Println()
	services, err := device.DiscoverServices(nil)
	must("discover services", err)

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
		must("discover characteristics", err)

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

func must(action string, err error) {
	if err != nil {
		panic("failed to " + action + ": " + err.Error())
	}
}
