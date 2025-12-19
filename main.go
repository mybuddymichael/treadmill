// Package main provides BLE control for FTMS-compatible treadmills.
package main

import (
	"fmt"
	"math/rand"
	"os"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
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

const (
	ftmsServiceUUID       = "00001826-0000-1000-8000-00805f9b34fb"
	ftmsControlUUID       = "00002ad9-0000-1000-8000-00805f9b34fb"
	ftmsTreadmillDataUUID = "00002acd-0000-1000-8000-00805f9b34fb"
	treadmillAddress      = "12345678-1234-1234-1234-1234567890AB"

	speedTickInterval = 3 * time.Minute
	countdownInterval = 1 * time.Second
)

type model struct {
	width, height int
	// BLE state
	speed           float64
	targetSpeed     float64
	lastUpdate      time.Time
	connected       bool
	err             error
	msgChan         chan tea.Msg
	controlChar     *bluetooth.DeviceCharacteristic
	nextSpeedChange time.Time
}

func newModel() model {
	return model{
		msgChan:     make(chan tea.Msg, 10),
		targetSpeed: 0.8,
	}
}

// TickMsg is sent every 3 minutes to change speed.
type TickMsg time.Time

// speedTick returns a command that fires TickMsg after 3 minutes.
func speedTick() tea.Cmd {
	return tea.Tick(speedTickInterval, func(t time.Time) tea.Msg {
		return TickMsg(t)
	})
}

// CountdownMsg is sent every second to update countdown display.
type CountdownMsg time.Time

// countdownEvery returns a command that fires CountdownMsg every second.
func countdownEvery() tea.Cmd {
	return tea.Every(countdownInterval, func(t time.Time) tea.Msg {
		return CountdownMsg(t)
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

// nextSpeedMarkov returns the next speed based on a Markov chain transition.
// From 0.6: 66.7% -> 0.6, 33.3% -> 0.8
// From 0.8: 60% -> 0.6, 30% -> 0.8, 10% -> 1.0
// From 1.0: 75% -> 0.8, 25% -> 1.0
func nextSpeedMarkov(current float64) float64 {
	// math/rand is acceptable here: we're generating treadmill speed patterns for UX variety,
	// not security-critical operations. Cryptographic randomness is unnecessary overhead.
	// nolint: gosec
	r := rand.Float64()
	if current == 0.6 {
		if r < 0.667 {
			return 0.6
		}
		return 0.8
	}
	if current == 0.8 {
		if r < 0.60 {
			return 0.6
		}
		if r < 0.90 {
			return 0.8
		}
		return 1.0
	}
	// From 1.0
	if r < 0.75 {
		return 0.8
	}
	return 1.0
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
		m.nextSpeedChange = time.Now().Add(speedTickInterval)
		cmds = append(cmds, tea.Batch(speedTick(), countdownEvery()))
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
		m.targetSpeed = nextSpeedMarkov(m.targetSpeed)
		if m.controlChar != nil {
			if _, err := m.controlChar.Write(encodeSpeedCommand(m.targetSpeed)); err != nil {
				m.err = fmt.Errorf("speed write failed: %w", err)
			}
		}
		m.nextSpeedChange = time.Now().Add(speedTickInterval)
		cmds = append(cmds, speedTick())
	case CountdownMsg:
		// Trigger UI refresh
		cmds = append(cmds, countdownEvery())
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
		remaining := max(time.Until(m.nextSpeedChange), 0)
		mins := int(remaining.Minutes())
		secs := int(remaining.Seconds()) % 60
		status = lipgloss.NewStyle().
			Foreground(lipgloss.Color("2")).
			Render(fmt.Sprintf("Speed: %.1f mph | Next: %02d:%02d", m.speed, mins, secs))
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

	p := tea.NewProgram(newModel())
	if _, err := p.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "Alas, there's been an error: %v", err)
	}
}
