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
	intensityLevel  int
}

func newModel() model {
	return model{
		msgChan:        make(chan tea.Msg, 10),
		targetSpeed:    0.8,
		intensityLevel: 1,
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

// nextSpeedLevel1 returns next speed for intensity level 1.
// 80% -> 0.6mph, 20% -> 0.8mph
func nextSpeedLevel1(_ float64) float64 {
	// nolint: gosec
	r := rand.Float64()
	if r < 0.80 {
		return 0.6
	}
	return 0.8
}

// nextSpeedLevel2 returns next speed for intensity level 2.
// 50% -> 0.6mph, 30% -> 0.8mph, 20% -> 1.0mph
func nextSpeedLevel2(_ float64) float64 {
	// nolint: gosec
	r := rand.Float64()
	if r < 0.50 {
		return 0.6
	}
	if r < 0.80 {
		return 0.8
	}
	return 1.0
}

// nextSpeedLevel3 returns next speed for intensity level 3.
// 25% -> 0.6mph, 50% -> 0.8mph, 25% -> 1.0mph
func nextSpeedLevel3(_ float64) float64 {
	// nolint: gosec
	r := rand.Float64()
	if r < 0.25 {
		return 0.6
	}
	if r < 0.75 {
		return 0.8
	}
	return 1.0
}

// nextSpeedLevel4 returns next speed for intensity level 4.
// 20% -> 0.6mph, 30% -> 0.8mph, 50% -> 1.0mph
func nextSpeedLevel4(_ float64) float64 {
	// nolint: gosec
	r := rand.Float64()
	if r < 0.20 {
		return 0.6
	}
	if r < 0.50 {
		return 0.8
	}
	return 1.0
}

// nextSpeedLevel5 returns next speed for intensity level 5.
// 20% -> 0.8mph, 80% -> 1.0mph
func nextSpeedLevel5(_ float64) float64 {
	// nolint: gosec
	r := rand.Float64()
	if r < 0.20 {
		return 0.8
	}
	return 1.0
}

// nextSpeedByIntensity dispatches to the appropriate level function.
func nextSpeedByIntensity(current float64, level int) float64 {
	switch level {
	case 1:
		return nextSpeedLevel1(current)
	case 2:
		return nextSpeedLevel2(current)
	case 3:
		return nextSpeedLevel3(current)
	case 4:
		return nextSpeedLevel4(current)
	case 5:
		return nextSpeedLevel5(current)
	default:
		return nextSpeedLevel1(current)
	}
}

// clampSpeedForIntensity adjusts speed to valid range for intensity level.
// Only moves ±0.2 mph at a time.
func clampSpeedForIntensity(current float64, level int) float64 {
	// Level 1: {0.6, 0.8} - if at 1.0, clamp down to 0.8
	if level == 1 && current == 1.0 {
		return 0.8
	}
	// Level 5: {0.8, 1.0} - if at 0.6, clamp up to 0.8
	if level == 5 && current == 0.6 {
		return 0.8
	}
	// Levels 2-4: {0.6, 0.8, 1.0} - all speeds valid
	// 0.8 is valid for all levels
	return current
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
		switch msg.Type {
		case tea.KeyLeft:
			if m.intensityLevel > 1 {
				m.intensityLevel--
				m.targetSpeed = clampSpeedForIntensity(m.speed, m.intensityLevel)
				if m.controlChar != nil {
					if _, err := m.controlChar.Write(encodeSpeedCommand(m.targetSpeed)); err != nil {
						m.err = fmt.Errorf("speed write failed: %w", err)
					}
				}
			}
		case tea.KeyRight:
			if m.intensityLevel < 5 {
				m.intensityLevel++
				m.targetSpeed = clampSpeedForIntensity(m.speed, m.intensityLevel)
				if m.controlChar != nil {
					if _, err := m.controlChar.Write(encodeSpeedCommand(m.targetSpeed)); err != nil {
						m.err = fmt.Errorf("speed write failed: %w", err)
					}
				}
			}
		case tea.KeyRunes:
			if len(msg.Runes) > 0 && msg.Runes[0] == 'q' {
				cmds = append(cmds, tea.Quit)
			}
		}
	case TickMsg:
		m.targetSpeed = nextSpeedByIntensity(m.targetSpeed, m.intensityLevel)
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

// getDistributionText returns the speed distribution for the given intensity level.
func getDistributionText(level int) string {
	switch level {
	case 1:
		return "0.6mph: 80% | 0.8mph: 20%"
	case 2:
		return "0.6mph: 50% | 0.8mph: 30% | 1.0mph: 20%"
	case 3:
		return "0.6mph: 25% | 0.8mph: 50% | 1.0mph: 25%"
	case 4:
		return "0.6mph: 20% | 0.8mph: 30% | 1.0mph: 50%"
	case 5:
		return "0.8mph: 20% | 1.0mph: 80%"
	default:
		return "0.6mph: 80% | 0.8mph: 20%"
	}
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
		mainLine := lipgloss.NewStyle().
			Foreground(lipgloss.Color("2")).
			Render(fmt.Sprintf("Speed: %.1f mph | Intensity: %d/5 | Next: %02d:%02d", m.speed, m.intensityLevel, mins, secs))
		distLine := lipgloss.NewStyle().
			Foreground(lipgloss.Color("8")).
			Render(getDistributionText(m.intensityLevel))
		status = mainLine + "\n" + distLine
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
