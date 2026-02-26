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

	defaultCheckInterval = 3 * time.Minute
	minCheckInterval     = 30 * time.Second
	maxCheckInterval     = 10 * time.Minute
	checkIntervalStep    = 30 * time.Second
	countdownInterval    = 1 * time.Second
	pauseChance          = 0.2
	minSpeedMPH          = 0.6
	maxSpeedMPH          = 1.8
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
	checkInterval   time.Duration
	tickGeneration  int
	intensityLevel  int
}

func newModel() model {
	return model{
		msgChan:        make(chan tea.Msg, 10),
		targetSpeed:    0.8,
		checkInterval:  defaultCheckInterval,
		intensityLevel: 1,
	}
}

// TickMsg is sent every 3 minutes to change speed.
type TickMsg struct {
	At         time.Time
	Generation int
}

// speedTick returns a command that fires TickMsg after 3 minutes.
func speedTick() tea.Cmd {
	return speedTickAfter(defaultCheckInterval, 0)
}

func speedTickAfter(interval time.Duration, generation int) tea.Cmd {
	return tea.Tick(interval, func(t time.Time) tea.Msg {
		return TickMsg{
			At:         t,
			Generation: generation,
		}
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

// levelSpeeds defines the speeds available at each intensity level.
// Level 1: {0.6, 0.8}, Levels 2-6: {low, mid, high}, Level 7: {1.6, 1.8}
var levelSpeeds = map[int][]float64{
	1: {0.6, 0.8},
	2: {0.6, 0.8, 1.0},
	3: {0.8, 1.0, 1.2},
	4: {1.0, 1.2, 1.4},
	5: {1.2, 1.4, 1.6},
	6: {1.4, 1.6, 1.8},
	7: {1.6, 1.8},
}

// nextSpeedByIntensity returns the next speed for the given intensity level.
// Edge levels (1, 7): 75% center, 25% edge
// Middle levels (2-6): 25% low, 50% mid, 25% high
func nextSpeedByIntensity(_ float64, level int) float64 {
	// math/rand is acceptable here: we're generating treadmill speed patterns for UX variety,
	// not security-critical operations. Cryptographic randomness is unnecessary overhead.
	// nolint: gosec
	return nextSpeedByIntensityRoll(rand.Float64(), level)
}

func nextSpeedByIntensityRoll(roll float64, level int) float64 {
	speeds, ok := levelSpeeds[level]
	if !ok {
		speeds = levelSpeeds[1]
	}

	if len(speeds) == 2 {
		if level == 1 {
			if roll < 0.667 {
				return speeds[0]
			}
			return speeds[1]
		}
		// Level 7: 50% / 50%
		if roll < 0.5 {
			return speeds[0]
		}
		return speeds[1]
	}

	// 3 speeds: 33% / 33% / 33%
	if roll < 0.333 {
		return speeds[0]
	}
	if roll < 0.667 {
		return speeds[1]
	}
	return speeds[2]
}

func chooseNextSpeed(level int, checkInterval time.Duration, pauseRoll float64, speedRoll float64) (float64, time.Duration) {
	if pauseRoll < pauseChance {
		return 0, checkInterval
	}

	return nextSpeedByIntensityRoll(speedRoll, level), checkInterval
}

// speedForIntensityChange returns the deterministic speed to apply when
// intensity changes. 3-speed levels use the middle preset. Level 1 uses the
// lower preset, and level 7 uses the upper preset.
func speedForIntensityChange(level int) float64 {
	speeds, ok := levelSpeeds[level]
	if !ok {
		speeds = levelSpeeds[1]
	}

	if len(speeds) == 0 {
		return minSpeedMPH
	}
	if len(speeds) == 2 {
		if level == 7 {
			return speeds[len(speeds)-1]
		}
		return speeds[0]
	}
	return speeds[len(speeds)/2]
}

// listenToMessages returns a command that blocks reading from msgChan and returns the message.
// This command runs in a goroutine managed by Bubble Tea and continuously listens for messages
// from the BLE subscription to forward them to the update loop.
func listenToMessages(msgChan chan tea.Msg) tea.Cmd {
	return func() tea.Msg {
		return <-msgChan
	}
}

func clampCheckInterval(interval time.Duration) time.Duration {
	if interval < minCheckInterval {
		return minCheckInterval
	}
	if interval > maxCheckInterval {
		return maxCheckInterval
	}
	return interval
}

func clampGlobalSpeed(speed float64) float64 {
	if speed < minSpeedMPH {
		return minSpeedMPH
	}
	if speed > maxSpeedMPH {
		return maxSpeedMPH
	}
	return speed
}

func writeSpeedCommand(controlChar *bluetooth.DeviceCharacteristic, speed float64) error {
	safeSpeed := clampGlobalSpeed(speed)
	if _, err := controlChar.Write(encodeStartResumeCommand()); err != nil {
		return fmt.Errorf("start/resume write failed: %w", err)
	}
	if _, err := controlChar.Write(encodeSpeedCommand(safeSpeed)); err != nil {
		return fmt.Errorf("speed write failed: %w", err)
	}
	return nil
}

func (m model) Init() tea.Cmd {
	return tea.Batch(InitBLEConnection(m.msgChan), listenToMessages(m.msgChan))
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd
	if m.checkInterval == 0 {
		m.checkInterval = defaultCheckInterval
	}
	m.checkInterval = clampCheckInterval(m.checkInterval)
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
	case BLEConnectedMsg:
		m.connected = true
		m.err = nil
		m.controlChar = msg.ControlChar
		m.nextSpeedChange = time.Now().Add(m.checkInterval)
		m.tickGeneration++
		cmds = append(cmds, tea.Batch(speedTickAfter(m.checkInterval, m.tickGeneration), countdownEvery()))
	case BLEStatusMsg:
		m.speed = msg.Speed
		m.lastUpdate = msg.Timestamp
		m.err = nil
		cmds = append(cmds, listenToMessages(m.msgChan))
	case BLEErrorMsg:
		m.err = msg.Err
		m.connected = false
		m.controlChar = nil
		m.nextSpeedChange = time.Time{}
		m.tickGeneration++
	case tea.KeyMsg:
		switch msg.Type {
		case tea.KeyLeft:
			if m.intensityLevel > 1 {
				m.intensityLevel--
				m.targetSpeed = clampGlobalSpeed(speedForIntensityChange(m.intensityLevel))
				if m.connected && m.controlChar != nil {
					if err := writeSpeedCommand(m.controlChar, m.targetSpeed); err != nil {
						m.err = err
					}
				}
			}
		case tea.KeyRight:
			if m.intensityLevel < 7 {
				m.intensityLevel++
				m.targetSpeed = clampGlobalSpeed(speedForIntensityChange(m.intensityLevel))
				if m.connected && m.controlChar != nil {
					if err := writeSpeedCommand(m.controlChar, m.targetSpeed); err != nil {
						m.err = err
					}
				}
			}
		case tea.KeyUp:
			m.checkInterval = clampCheckInterval(m.checkInterval + checkIntervalStep)
			if m.connected {
				m.nextSpeedChange = time.Now().Add(m.checkInterval)
				m.tickGeneration++
				cmds = append(cmds, speedTickAfter(m.checkInterval, m.tickGeneration))
			}
		case tea.KeyDown:
			m.checkInterval = clampCheckInterval(m.checkInterval - checkIntervalStep)
			if m.connected {
				m.nextSpeedChange = time.Now().Add(m.checkInterval)
				m.tickGeneration++
				cmds = append(cmds, speedTickAfter(m.checkInterval, m.tickGeneration))
			}
		case tea.KeyRunes:
			if len(msg.Runes) > 0 && msg.Runes[0] == 'q' {
				cmds = append(cmds, tea.Quit)
			}
		}
	case TickMsg:
		if !m.connected {
			break
		}
		if msg.Generation != m.tickGeneration {
			break
		}
		// math/rand is acceptable here: we're generating treadmill speed patterns for UX variety,
		// not security-critical operations. Cryptographic randomness is unnecessary overhead.
		// nolint: gosec
		nextSpeed, nextInterval := chooseNextSpeed(m.intensityLevel, m.checkInterval, rand.Float64(), rand.Float64())
		m.targetSpeed = nextSpeed
		if m.connected && m.controlChar != nil {
			if m.targetSpeed == 0 {
				if _, err := m.controlChar.Write(encodePauseCommand()); err != nil {
					m.err = fmt.Errorf("pause write failed: %w", err)
				}
			} else {
				m.targetSpeed = clampGlobalSpeed(m.targetSpeed)
				if err := writeSpeedCommand(m.controlChar, m.targetSpeed); err != nil {
					m.err = err
				}
			}
		}
		m.nextSpeedChange = time.Now().Add(nextInterval)
		m.tickGeneration++
		cmds = append(cmds, speedTickAfter(nextInterval, m.tickGeneration))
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
		return "Stopped: 20% | 0.6mph: 40% | 0.8mph: 40%"
	case 2:
		return "Stopped: 20% | 0.6mph: 27% | 0.8mph: 27% | 1.0mph: 27%"
	case 3:
		return "Stopped: 20% | 0.8mph: 27% | 1.0mph: 27% | 1.2mph: 27%"
	case 4:
		return "Stopped: 20% | 1.0mph: 27% | 1.2mph: 27% | 1.4mph: 27%"
	case 5:
		return "Stopped: 20% | 1.2mph: 27% | 1.4mph: 27% | 1.6mph: 27%"
	case 6:
		return "Stopped: 20% | 1.4mph: 27% | 1.6mph: 27% | 1.8mph: 27%"
	case 7:
		return "Stopped: 20% | 1.6mph: 40% | 1.8mph: 40%"
	default:
		return "Stopped: 20% | 0.6mph: 40% | 0.8mph: 40%"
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
			Render(fmt.Sprintf("Speed: %.1f mph | Intensity: %d/7 | Next: %02d:%02d", m.speed, m.intensityLevel, mins, secs))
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
