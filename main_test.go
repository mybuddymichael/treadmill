package main

import (
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"tinygo.org/x/bluetooth"
)

type mockAdapter struct {
	connectCalled bool
	connectAddr   bluetooth.Address
	connectErr    error
	device        *mockDevice
}

func (m *mockAdapter) Connect(addr bluetooth.Address, _ bluetooth.ConnectionParams) (*bluetooth.Device, error) {
	m.connectCalled = true
	m.connectAddr = addr
	if m.device == nil {
		return nil, m.connectErr
	}
	return &m.device.Device, m.connectErr
}

type mockDevice struct {
	bluetooth.Device
	disconnectCalled bool
	disconnectErr    error
}

func (m *mockDevice) Disconnect() error {
	m.disconnectCalled = true
	return m.disconnectErr
}

func TestConnectDevice_Success(t *testing.T) {
	// Setup mock
	originalConnector := connector
	t.Cleanup(func() { connector = originalConnector })

	mockDev := &mockDevice{}
	mock := &mockAdapter{device: mockDev}
	connector = mock

	// Test
	_, err := connectDevice("12345678-1234-1234-1234-1234567890AB")
	// Verify
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}
	if !mock.connectCalled {
		t.Error("Connect not called")
	}
}

func TestConnectDevice_ParsesAddress(t *testing.T) {
	originalConnector := connector
	t.Cleanup(func() { connector = originalConnector })

	mock := &mockAdapter{device: &mockDevice{}}
	connector = mock

	_, _ = connectDevice("12345678-1234-1234-1234-1234567890AB")

	expected := "f96ca48b-e191-d079-eac7-248a064a5d23"
	if mock.connectAddr.String() != expected {
		t.Errorf("Address mismatch: got %s, want %s", mock.connectAddr.String(), expected)
	}
}

func TestConnectDevice_ReturnsError(t *testing.T) {
	originalConnector := connector
	t.Cleanup(func() { connector = originalConnector })

	mock := &mockAdapter{connectErr: fmt.Errorf("connection failed")}
	connector = mock

	_, err := connectDevice("12345678-1234-1234-1234-1234567890AB")
	if err == nil {
		t.Fatal("Expected error, got nil")
	}
	if !strings.Contains(err.Error(), "connect") {
		t.Errorf("Expected 'connect' in error, got: %v", err)
	}
}

func TestModelUpdate_BLEStatusMsg(t *testing.T) {
	m := model{msgChan: make(chan tea.Msg, 10)}
	timestamp := time.Now()
	msg := BLEStatusMsg{Speed: 1.2, Timestamp: timestamp}

	result, _ := m.Update(msg)
	updated := result.(model)

	if math.Abs(updated.speed-1.2) > 0.01 {
		t.Errorf("Expected speed 1.2, got %f", updated.speed)
	}
	if !updated.lastUpdate.Equal(timestamp) {
		t.Errorf("Timestamp mismatch")
	}
	if updated.err != nil {
		t.Errorf("Expected nil error, got %v", updated.err)
	}
}

func TestModelUpdate_BLEErrorMsg(t *testing.T) {
	m := model{connected: true, msgChan: make(chan tea.Msg, 10)}
	testErr := fmt.Errorf("connection lost")
	msg := BLEErrorMsg{Err: testErr}

	result, _ := m.Update(msg)
	updated := result.(model)

	if updated.err == nil {
		t.Fatal("Expected error to be set")
	}
	if updated.err.Error() != testErr.Error() {
		t.Errorf("Error mismatch: got %v, want %v", updated.err, testErr)
	}
	if updated.connected {
		t.Error("Expected connected=false after error")
	}
}

func TestModelView_DisplaysSpeed(t *testing.T) {
	m := model{
		connected: true,
		speed:     1.5,
		msgChan:   make(chan tea.Msg, 10),
	}

	view := m.View()

	if !strings.Contains(view, "1.5") {
		t.Errorf("Expected view to contain '1.5', got: %s", view)
	}
	if !strings.Contains(view, "mph") {
		t.Errorf("Expected view to contain 'mph', got: %s", view)
	}
}

func TestListenToMessages_ReadsFromChannel(t *testing.T) {
	msgChan := make(chan tea.Msg)
	cmd := listenToMessages(msgChan)

	if cmd == nil {
		t.Fatal("Expected non-nil command from listenToMessages()")
	}

	// Send message through channel and verify it's received
	expected := BLEStatusMsg{Speed: 3.5, Timestamp: time.Now()}
	go func() {
		msgChan <- expected
	}()

	msg := cmd()
	if msg == nil {
		t.Fatal("Expected message from command, got nil")
	}

	received, ok := msg.(BLEStatusMsg)
	if !ok {
		t.Fatalf("Expected BLEStatusMsg, got %T", msg)
	}

	if math.Abs(received.Speed-expected.Speed) > 0.01 {
		t.Errorf("Expected speed %f, got %f", expected.Speed, received.Speed)
	}
}

func TestModelUpdate_ValueReceiver_BLEStatusMsg(t *testing.T) {
	m := model{msgChan: make(chan tea.Msg, 10)}
	timestamp := time.Now()
	msg := BLEStatusMsg{Speed: 2.5, Timestamp: timestamp}

	result, _ := m.Update(msg)
	updated := result.(model)

	if math.Abs(updated.speed-2.5) > 0.01 {
		t.Errorf("Expected speed 2.5, got %f", updated.speed)
	}
	if !updated.lastUpdate.Equal(timestamp) {
		t.Errorf("Timestamp mismatch")
	}
	if updated.err != nil {
		t.Errorf("Expected nil error, got %v", updated.err)
	}
}

func TestModelInit_ReturnsCommand(t *testing.T) {
	m := model{msgChan: make(chan tea.Msg, 10)}
	cmd := m.Init()

	if cmd == nil {
		t.Fatal("Expected non-nil command from Init()")
	}
}

func TestModelUpdate_WindowSizeMsg(t *testing.T) {
	m := model{speed: 1.0, connected: true, msgChan: make(chan tea.Msg, 10)}

	result, _ := m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	updated := result.(model)

	view := updated.View()
	if view == "" {
		t.Error("Expected non-empty view")
	}

	if updated.width != 80 || updated.height != 24 {
		t.Error("Expected width=80, height=24 after WindowSizeMsg")
	}
}

func TestSpeedTick_ReturnsCommand(t *testing.T) {
	cmd := speedTick()
	if cmd == nil {
		t.Fatal("Expected non-nil command from speedTick()")
	}
}

func TestCountdownEvery_ReturnsCommand(t *testing.T) {
	cmd := countdownEvery()
	if cmd == nil {
		t.Fatal("Expected non-nil command from countdownEvery()")
	}
}

func TestModelUpdate_TickMsg_UpdatesSpeedViaMarkov(t *testing.T) {
	m := model{
		speed:       0.6,
		targetSpeed: 0.6,
		connected:   true,
		msgChan:     make(chan tea.Msg, 10),
	}

	result, cmd := m.Update(TickMsg(time.Now()))
	updated := result.(model)

	// Should be one of the Markov outputs
	if updated.targetSpeed != 0.6 && updated.targetSpeed != 0.8 {
		t.Errorf("Expected targetSpeed 0.6 or 0.8, got %f", updated.targetSpeed)
	}
	if cmd == nil {
		t.Fatal("Expected command to be returned")
	}
	// nextSpeedChange should be set
	if updated.nextSpeedChange.IsZero() {
		t.Error("Expected nextSpeedChange to be set")
	}
}

func TestModelUpdate_BLEConnectedMsg_StartsTickersAndStoresControlChar(t *testing.T) {
	m := model{msgChan: make(chan tea.Msg, 10)}

	result, cmd := m.Update(BLEConnectedMsg{ControlChar: nil})
	updated := result.(model)

	if !updated.connected {
		t.Error("Expected connected=true after BLEConnectedMsg")
	}
	if cmd == nil {
		t.Fatal("Expected command to be returned (speedTick and countdownEvery)")
	}
	if updated.nextSpeedChange.IsZero() {
		t.Error("Expected nextSpeedChange to be set")
	}
}

func TestNextSpeedMarkov_From0_6(t *testing.T) {
	// From 0.6: 66.7% -> 0.6, 33.3% -> 0.8
	counts := make(map[float64]int)
	samples := 1000

	for range samples {
		next := nextSpeedMarkov(0.6)
		counts[next]++
		if next != 0.6 && next != 0.8 {
			t.Fatalf("Expected 0.6 or 0.8, got %f", next)
		}
	}

	// 33.3% should go to 0.8
	ratio := float64(counts[0.8]) / float64(samples)
	if ratio < 0.25 || ratio > 0.42 {
		t.Errorf("Expected ~33.3%% to transition to 0.8, got %.1f%%", ratio*100)
	}
}

func TestNextSpeedMarkov_From0_8(t *testing.T) {
	// From 0.8: 60% -> 0.6, 30% -> 0.8, 10% -> 1.0
	counts := make(map[float64]int)
	samples := 1000

	for range samples {
		next := nextSpeedMarkov(0.8)
		counts[next]++
		if next != 0.6 && next != 0.8 && next != 1.0 {
			t.Fatalf("Expected 0.6, 0.8, or 1.0, got %f", next)
		}
	}

	// 60% should go to 0.6
	ratio := float64(counts[0.6]) / float64(samples)
	if ratio < 0.50 || ratio > 0.70 {
		t.Errorf("Expected ~60%% to transition to 0.6, got %.1f%%", ratio*100)
	}
}

func TestNextSpeedMarkov_From1_0(t *testing.T) {
	// From 1.0: 75% -> 0.8, 25% -> 1.0
	counts := make(map[float64]int)
	samples := 1000

	for range samples {
		next := nextSpeedMarkov(1.0)
		counts[next]++
		if next != 0.8 && next != 1.0 {
			t.Fatalf("Expected 0.8 or 1.0, got %f", next)
		}
	}

	// 75% should go to 0.8
	ratio := float64(counts[0.8]) / float64(samples)
	if ratio < 0.65 || ratio > 0.85 {
		t.Errorf("Expected ~75%% to transition to 0.8, got %.1f%%", ratio*100)
	}
}

func TestNextSpeedLevel1(t *testing.T) {
	// Level 1: 80% 0.6mph, 20% 0.8mph
	counts := make(map[float64]int)
	samples := 1000

	for range samples {
		next := nextSpeedLevel1(0.6)
		counts[next]++
		if next != 0.6 && next != 0.8 {
			t.Fatalf("Expected 0.6 or 0.8, got %f", next)
		}
	}

	ratio := float64(counts[0.6]) / float64(samples)
	if ratio < 0.70 || ratio > 0.90 {
		t.Errorf("Expected ~80%% to be 0.6, got %.1f%%", ratio*100)
	}
}

func TestNextSpeedLevel2(t *testing.T) {
	// Level 2: 50% 0.6mph, 30% 0.8mph, 20% 1.0mph
	counts := make(map[float64]int)
	samples := 1000

	for range samples {
		next := nextSpeedLevel2(0.8)
		counts[next]++
		if next != 0.6 && next != 0.8 && next != 1.0 {
			t.Fatalf("Expected 0.6, 0.8, or 1.0, got %f", next)
		}
	}

	ratio0_6 := float64(counts[0.6]) / float64(samples)
	if ratio0_6 < 0.40 || ratio0_6 > 0.60 {
		t.Errorf("Expected ~50%% to be 0.6, got %.1f%%", ratio0_6*100)
	}

	ratio0_8 := float64(counts[0.8]) / float64(samples)
	if ratio0_8 < 0.20 || ratio0_8 > 0.40 {
		t.Errorf("Expected ~30%% to be 0.8, got %.1f%%", ratio0_8*100)
	}
}

func TestNextSpeedLevel3(t *testing.T) {
	// Level 3: 25% 0.6mph, 50% 0.8mph, 25% 1.0mph
	counts := make(map[float64]int)
	samples := 1000

	for range samples {
		next := nextSpeedLevel3(1.0)
		counts[next]++
		if next != 0.6 && next != 0.8 && next != 1.0 {
			t.Fatalf("Expected 0.6, 0.8, or 1.0, got %f", next)
		}
	}

	ratio0_8 := float64(counts[0.8]) / float64(samples)
	if ratio0_8 < 0.40 || ratio0_8 > 0.60 {
		t.Errorf("Expected ~50%% to be 0.8, got %.1f%%", ratio0_8*100)
	}

	ratio0_6 := float64(counts[0.6]) / float64(samples)
	if ratio0_6 < 0.15 || ratio0_6 > 0.35 {
		t.Errorf("Expected ~25%% to be 0.6, got %.1f%%", ratio0_6*100)
	}

	ratio1_0 := float64(counts[1.0]) / float64(samples)
	if ratio1_0 < 0.15 || ratio1_0 > 0.35 {
		t.Errorf("Expected ~25%% to be 1.0, got %.1f%%", ratio1_0*100)
	}
}

func TestNextSpeedLevel4(t *testing.T) {
	// Level 4: 20% 0.6mph, 30% 0.8mph, 50% 1.0mph
	counts := make(map[float64]int)
	samples := 1000

	for range samples {
		next := nextSpeedLevel4(0.6)
		counts[next]++
		if next != 0.6 && next != 0.8 && next != 1.0 {
			t.Fatalf("Expected 0.6, 0.8, or 1.0, got %f", next)
		}
	}

	ratio1_0 := float64(counts[1.0]) / float64(samples)
	if ratio1_0 < 0.40 || ratio1_0 > 0.60 {
		t.Errorf("Expected ~50%% to be 1.0, got %.1f%%", ratio1_0*100)
	}

	ratio0_8 := float64(counts[0.8]) / float64(samples)
	if ratio0_8 < 0.20 || ratio0_8 > 0.40 {
		t.Errorf("Expected ~30%% to be 0.8, got %.1f%%", ratio0_8*100)
	}
}

func TestNextSpeedLevel5(t *testing.T) {
	// Level 5: 20% 0.8mph, 80% 1.0mph
	counts := make(map[float64]int)
	samples := 1000

	for range samples {
		next := nextSpeedLevel5(1.0)
		counts[next]++
		if next != 0.8 && next != 1.0 {
			t.Fatalf("Expected 0.8 or 1.0, got %f", next)
		}
	}

	ratio := float64(counts[1.0]) / float64(samples)
	if ratio < 0.70 || ratio > 0.90 {
		t.Errorf("Expected ~80%% to be 1.0, got %.1f%%", ratio*100)
	}
}

func TestNextSpeedByIntensity(t *testing.T) {
	tests := []struct {
		level    int
		current  float64
		expected []float64
	}{
		{1, 0.6, []float64{0.6, 0.8}},
		{2, 0.8, []float64{0.6, 0.8, 1.0}},
		{3, 1.0, []float64{0.6, 0.8, 1.0}},
		{4, 0.6, []float64{0.6, 0.8, 1.0}},
		{5, 1.0, []float64{0.8, 1.0}},
	}

	for _, tt := range tests {
		next := nextSpeedByIntensity(tt.current, tt.level)
		valid := false
		for _, exp := range tt.expected {
			if math.Abs(next-exp) < 0.01 {
				valid = true
				break
			}
		}
		if !valid {
			t.Errorf("nextSpeedByIntensity(%f, %d) = %f, want one of %v", tt.current, tt.level, next, tt.expected)
		}
	}
}

func TestModelUpdate_KeyMsg_LeftArrow_DecreasesIntensity(t *testing.T) {
	m := model{
		intensityLevel: 3,
		msgChan:        make(chan tea.Msg, 10),
	}

	result, _ := m.Update(tea.KeyMsg{Type: tea.KeyLeft})
	updated := result.(model)

	if updated.intensityLevel != 2 {
		t.Errorf("Expected intensity 2, got %d", updated.intensityLevel)
	}
}

func TestModelUpdate_KeyMsg_RightArrow_IncreasesIntensity(t *testing.T) {
	m := model{
		intensityLevel: 2,
		msgChan:        make(chan tea.Msg, 10),
	}

	result, _ := m.Update(tea.KeyMsg{Type: tea.KeyRight})
	updated := result.(model)

	if updated.intensityLevel != 3 {
		t.Errorf("Expected intensity 3, got %d", updated.intensityLevel)
	}
}

func TestModelUpdate_KeyMsg_QuitKey_SendsQuit(t *testing.T) {
	m := model{msgChan: make(chan tea.Msg, 10)}

	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}})

	if cmd == nil {
		t.Fatal("Expected quit command")
	}
}

func TestModelUpdate_IntensityDownMsg_ClampsAt1(t *testing.T) {
	m := model{
		intensityLevel: 1,
		msgChan:        make(chan tea.Msg, 10),
	}

	result, _ := m.Update(tea.KeyMsg{Type: tea.KeyLeft})
	updated := result.(model)

	if updated.intensityLevel != 1 {
		t.Errorf("Expected intensity to clamp at 1, got %d", updated.intensityLevel)
	}
}

func TestModelUpdate_IntensityUpMsg_ClampsAt5(t *testing.T) {
	m := model{
		intensityLevel: 5,
		msgChan:        make(chan tea.Msg, 10),
	}

	result, _ := m.Update(tea.KeyMsg{Type: tea.KeyRight})
	updated := result.(model)

	if updated.intensityLevel != 5 {
		t.Errorf("Expected intensity to clamp at 5, got %d", updated.intensityLevel)
	}
}

func TestModelUpdate_TickMsg_UsesCurrentIntensity(t *testing.T) {
	m := model{
		intensityLevel: 5,
		targetSpeed:    1.0,
		connected:      true,
		msgChan:        make(chan tea.Msg, 10),
	}

	result, _ := m.Update(TickMsg(time.Now()))
	updated := result.(model)

	// Level 5 only produces 0.8 or 1.0
	if updated.targetSpeed != 0.8 && updated.targetSpeed != 1.0 {
		t.Errorf("Expected targetSpeed 0.8 or 1.0 for level 5, got %f", updated.targetSpeed)
	}
}

func TestModelView_DisplaysIntensityLevel(t *testing.T) {
	m := model{
		connected:       true,
		speed:           0.8,
		intensityLevel:  3,
		nextSpeedChange: time.Now().Add(2 * time.Minute),
		msgChan:         make(chan tea.Msg, 10),
	}

	view := m.View()

	if !strings.Contains(view, "3/5") {
		t.Errorf("Expected view to contain '3/5', got: %s", view)
	}
}

func TestModelView_IntensityLevelFormatting(t *testing.T) {
	tests := []struct {
		level    int
		expected string
	}{
		{1, "1/5"},
		{2, "2/5"},
		{3, "3/5"},
		{4, "4/5"},
		{5, "5/5"},
	}

	for _, tt := range tests {
		m := model{
			connected:       true,
			speed:           0.8,
			intensityLevel:  tt.level,
			nextSpeedChange: time.Now().Add(2 * time.Minute),
			msgChan:         make(chan tea.Msg, 10),
		}

		view := m.View()
		if !strings.Contains(view, tt.expected) {
			t.Errorf("Expected view to contain '%s' for level %d, got: %s", tt.expected, tt.level, view)
		}
	}
}

func TestModelUpdate_IntensityChange_ClampsSpeed_0_6_To_Level5(t *testing.T) {
	m := model{
		intensityLevel: 1,
		targetSpeed:    0.6,
		speed:          0.6,
		connected:      true,
		msgChan:        make(chan tea.Msg, 10),
	}

	result, _ := m.Update(tea.KeyMsg{Type: tea.KeyRight})
	result, _ = result.(model).Update(tea.KeyMsg{Type: tea.KeyRight})
	result, _ = result.(model).Update(tea.KeyMsg{Type: tea.KeyRight})
	updated, _ := result.(model).Update(tea.KeyMsg{Type: tea.KeyRight})
	final := updated.(model)

	if final.intensityLevel != 5 {
		t.Errorf("Expected intensity 5, got %d", final.intensityLevel)
	}
	if math.Abs(final.targetSpeed-0.8) > 0.01 {
		t.Errorf("Expected targetSpeed 0.8 (clamped from 0.6), got %f", final.targetSpeed)
	}
}

func TestModelUpdate_IntensityChange_ClampsSpeed_1_0_To_Level1(t *testing.T) {
	m := model{
		intensityLevel: 5,
		targetSpeed:    1.0,
		speed:          1.0,
		connected:      true,
		msgChan:        make(chan tea.Msg, 10),
	}

	result, _ := m.Update(tea.KeyMsg{Type: tea.KeyLeft})
	result, _ = result.(model).Update(tea.KeyMsg{Type: tea.KeyLeft})
	result, _ = result.(model).Update(tea.KeyMsg{Type: tea.KeyLeft})
	updated, _ := result.(model).Update(tea.KeyMsg{Type: tea.KeyLeft})
	final := updated.(model)

	if final.intensityLevel != 1 {
		t.Errorf("Expected intensity 1, got %d", final.intensityLevel)
	}
	if math.Abs(final.targetSpeed-0.8) > 0.01 {
		t.Errorf("Expected targetSpeed 0.8 (clamped from 1.0), got %f", final.targetSpeed)
	}
}

func TestModelUpdate_IntensityChange_KeepsValidSpeed(t *testing.T) {
	tests := []struct {
		name          string
		startLevel    int
		startSpeed    float64
		endLevel      int
		expectedSpeed float64
	}{
		{"0.6 valid for level 2", 1, 0.6, 2, 0.6},
		{"0.8 valid for all", 3, 0.8, 5, 0.8},
		{"1.0 valid for level 4", 5, 1.0, 4, 1.0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := model{
				intensityLevel: tt.startLevel,
				targetSpeed:    tt.startSpeed,
				speed:          tt.startSpeed,
				connected:      true,
				msgChan:        make(chan tea.Msg, 10),
			}

			// Navigate to end level
			var result tea.Model = m
			if tt.endLevel > tt.startLevel {
				for i := tt.startLevel; i < tt.endLevel; i++ {
					result, _ = result.(model).Update(tea.KeyMsg{Type: tea.KeyRight})
				}
			} else {
				for i := tt.startLevel; i > tt.endLevel; i-- {
					result, _ = result.(model).Update(tea.KeyMsg{Type: tea.KeyLeft})
				}
			}

			final := result.(model)
			if math.Abs(final.targetSpeed-tt.expectedSpeed) > 0.01 {
				t.Errorf("Expected targetSpeed %f, got %f", tt.expectedSpeed, final.targetSpeed)
			}
		})
	}
}

func TestGetDistributionText(t *testing.T) {
	tests := []struct {
		level    int
		expected string
	}{
		{1, "0.6mph: 80% | 0.8mph: 20%"},
		{2, "0.6mph: 50% | 0.8mph: 30% | 1.0mph: 20%"},
		{3, "0.6mph: 25% | 0.8mph: 50% | 1.0mph: 25%"},
		{4, "0.6mph: 20% | 0.8mph: 30% | 1.0mph: 50%"},
		{5, "0.8mph: 20% | 1.0mph: 80%"},
		{0, "0.6mph: 80% | 0.8mph: 20%"},  // default case
		{99, "0.6mph: 80% | 0.8mph: 20%"}, // default case
	}

	for _, tt := range tests {
		got := getDistributionText(tt.level)
		if got != tt.expected {
			t.Errorf("getDistributionText(%d) = %q, want %q", tt.level, got, tt.expected)
		}
	}
}

func TestModelView_DisplaysDistribution(t *testing.T) {
	m := model{
		connected:       true,
		speed:           0.8,
		intensityLevel:  3,
		nextSpeedChange: time.Now().Add(2 * time.Minute),
		msgChan:         make(chan tea.Msg, 10),
	}

	view := m.View()

	expected := "0.6mph: 25% | 0.8mph: 50% | 1.0mph: 25%"
	if !strings.Contains(view, expected) {
		t.Errorf("Expected view to contain distribution %q, got: %s", expected, view)
	}
}

func TestModelUpdate_IntensityChange_UsesActualSpeed_NotTargetSpeed(t *testing.T) {
	// Simulates: targetSpeed is 0.8 (from initialization), but actual speed is 0.6
	// When increasing intensity from 1->2, should preserve actual speed (0.6), not targetSpeed (0.8)
	m := model{
		intensityLevel: 1,
		targetSpeed:    0.8, // stale target
		speed:          0.6, // actual current speed
		connected:      true,
		msgChan:        make(chan tea.Msg, 10),
	}

	result, _ := m.Update(tea.KeyMsg{Type: tea.KeyRight})
	updated := result.(model)

	if updated.intensityLevel != 2 {
		t.Errorf("Expected intensity 2, got %d", updated.intensityLevel)
	}
	if math.Abs(updated.targetSpeed-0.6) > 0.01 {
		t.Errorf("Expected targetSpeed to be 0.6 (from actual speed), got %f", updated.targetSpeed)
	}
}
