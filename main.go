// Package main provides BLE control for FTMS-compatible treadmills.
package main

import (
	"fmt"
	"os"
	"os/signal"
	"time"

	"tinygo.org/x/bluetooth"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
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

const (
	ftmsServiceUUID       = "00001826-0000-1000-8000-00805f9b34fb"
	ftmsControlUUID       = "00002ad9-0000-1000-8000-00805f9b34fb"
	ftmsTreadmillDataUUID = "00002acd-0000-1000-8000-00805f9b34fb"
	treadmillAddress      = "12345678-1234-1234-1234-1234567890AB"
)

type model struct {
	width, height int
	// BLE state
	speed       float64
	targetSpeed float64
	lastUpdate  time.Time
	connected   bool
	err         error
	msgChan     chan tea.Msg
	controlChar *bluetooth.DeviceCharacteristic
}

// TickMsg is sent every 10 seconds to toggle speed.
type TickMsg time.Time

// tickEvery returns a command that fires TickMsg every 10 seconds.
func tickEvery() tea.Cmd {
	return tea.Every(10*time.Second, func(t time.Time) tea.Msg {
		return TickMsg(t)
	})
}

// BLEConnectedMsg is a message indicating the BLE device is connected.
type BLEConnectedMsg struct {
	ControlChar *bluetooth.DeviceCharacteristic
}

type BLEStatusMsg struct {
	Speed     float64
	Timestamp time.Time
}

type BLEErrorMsg struct {
	Err error
}

// listenToMessages returns a command that blocks reading from msgChan and returns the message.
// This command runs in a goroutine managed by Bubble Tea and continuously listens for messages
// from the BLE subscription to forward them to the update loop.
func listenToMessages(msgChan chan tea.Msg) tea.Cmd {
	return func() tea.Msg {
		return <-msgChan
	}
}

func (m model) Init() tea.Cmd {
	return tea.Batch(InitBLEConnection(m.msgChan), listenToMessages(m.msgChan))
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
	case BLEConnectedMsg:
		m.connected = true
		m.err = nil
		m.controlChar = msg.ControlChar
		cmds = append(cmds, tickEvery())
	case BLEStatusMsg:
		m.speed = msg.Speed
		m.lastUpdate = msg.Timestamp
		m.err = nil
		cmds = append(cmds, listenToMessages(m.msgChan))
	case BLEErrorMsg:
		m.err = msg.Err
		m.connected = false
	case tea.KeyMsg:
		cmds = append(cmds, tea.Quit)
	case TickMsg:
		if m.targetSpeed >= 0.75 && m.targetSpeed <= 0.85 {
			m.targetSpeed = 0.6
		} else {
			m.targetSpeed = 0.8
		}
		if m.controlChar != nil {
			if _, err := m.controlChar.Write(encodeSpeedCommand(m.targetSpeed)); err != nil {
				m.err = fmt.Errorf("speed write failed: %w", err)
			}
		}
		cmds = append(cmds, tickEvery())
	}
	return m, tea.Batch(cmds...)
}

func (m model) View() string {
	var status string
	switch {
	case m.err != nil:
		status = lipgloss.NewStyle().
			Foreground(lipgloss.Color("1")).
			Render(fmt.Sprintf("Error: %v", m.err))
	case m.connected:
		status = lipgloss.NewStyle().
			Foreground(lipgloss.Color("2")).
			Render(fmt.Sprintf("Speed: %.1f mph", m.speed))
	default:
		status = lipgloss.NewStyle().
			Foreground(lipgloss.Color("3")).
			Render("Disconnected")
	}
	return status
}

func main() {
	// Enable BLE stack and scan first
	if err := adapter.Enable(); err != nil {
		fmt.Fprintf(os.Stderr, "Failed to enable BLE: %v\n", err)
		return
	}

	p := tea.NewProgram(model{msgChan: make(chan tea.Msg, 10)})
	if _, err := p.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "Alas, there's been an error: %v", err)
	}
}

// nolint: unused
func run() error {
	if err := adapter.Enable(); err != nil {
		return fmt.Errorf("enable BLE stack: %w", err)
	}

	if len(os.Args) < 2 {
		return scanDevices()
	}

	if len(os.Args) == 2 {
		return connectAndHandshake(os.Args[1])
	}

	return fmt.Errorf("usage: tread [ADDRESS]")
}

// nolint: unused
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

	// Scan for 4 seconds then stop
	time.Sleep(4 * time.Second)
	if err := adapter.StopScan(); err != nil {
		return fmt.Errorf("stop scan: %w", err)
	}
	fmt.Printf("\nFound %d unique devices\n", len(seen))
	return nil
}

// nolint: unused
func connectAndHandshake(addrStr string) error {
	fmt.Printf("Connecting to %s...\n", addrStr)

	device, err := connectDevice(addrStr)
	if err != nil {
		return fmt.Errorf("connect: %w", err)
	}
	defer func() {
		if err := device.Disconnect(); err != nil {
			fmt.Fprintf(os.Stderr, "Disconnect error: %v\n", err)
		}
	}()

	fmt.Println("Connected")

	// Discover FTMS service
	services, err := device.DiscoverServices(nil)
	if err != nil {
		return fmt.Errorf("discover services: %w", err)
	}

	var ftmsService bluetooth.DeviceService
	for _, service := range services {
		if service.UUID().String() == ftmsServiceUUID {
			ftmsService = service
			break
		}
	}
	if ftmsService.UUID().String() != ftmsServiceUUID {
		return fmt.Errorf("FTMS service not found")
	}

	// Find control characteristic
	chars, err := ftmsService.DiscoverCharacteristics(nil)
	if err != nil {
		return fmt.Errorf("discover characteristics: %w", err)
	}

	var controlChar *bluetooth.DeviceCharacteristic
	for i := range chars {
		if chars[i].UUID().String() == ftmsControlUUID {
			controlChar = &chars[i]
			break
		}
	}
	if controlChar == nil {
		return fmt.Errorf("control characteristic not found")
	}

	// Write 0x00 to request control
	_, err = controlChar.WriteWithoutResponse([]byte{0x00})
	if err != nil {
		return fmt.Errorf("handshake write: %w", err)
	}

	fmt.Println("Handshake complete")
	fmt.Println("Press Ctrl+C to exit")

	// Keep alive
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt)
	<-sigChan

	fmt.Println("\nDisconnecting...")
	return nil
}
