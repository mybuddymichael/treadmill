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
	m := model{
		connected:       true,
		nextSpeedChange: time.Now().Add(2 * time.Minute),
		tickGeneration:  3,
		controlChar:     &bluetooth.DeviceCharacteristic{},
		msgChan:         make(chan tea.Msg, 10),
	}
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
	if updated.controlChar != nil {
		t.Fatal("Expected controlChar cleared after error")
	}
	if updated.tickGeneration != 4 {
		t.Fatalf("Expected tickGeneration incremented to 4, got %d", updated.tickGeneration)
	}
	if !updated.nextSpeedChange.IsZero() {
		t.Fatalf("Expected nextSpeedChange reset, got %v", updated.nextSpeedChange)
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

	result, cmd := m.Update(TickMsg{At: time.Now(), Generation: 0})
	updated := result.(model)

	// Should be one of the intensity outputs or pause
	if updated.targetSpeed != 0.0 && updated.targetSpeed != 0.6 && updated.targetSpeed != 0.8 {
		t.Errorf("Expected targetSpeed 0.0, 0.6, or 0.8, got %f", updated.targetSpeed)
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

func TestNextSpeedByIntensity_Level1(t *testing.T) {
	// Level 1: 66% 0.6mph, 33% 0.8mph
	counts := make(map[float64]int)
	samples := 1000

	for range samples {
		next := nextSpeedByIntensity(0.6, 1)
		counts[next]++
		if next != 0.6 && next != 0.8 {
			t.Fatalf("Expected 0.6 or 0.8, got %f", next)
		}
	}

	ratio := float64(counts[0.6]) / float64(samples)
	if ratio < 0.56 || ratio > 0.76 {
		t.Errorf("Expected ~66%% to be 0.6, got %.1f%%", ratio*100)
	}
}

func TestNextSpeedByIntensity_Level2(t *testing.T) {
	// Level 2: 33% 0.6mph, 33% 0.8mph, 33% 1.0mph
	counts := make(map[float64]int)
	samples := 1000

	for range samples {
		next := nextSpeedByIntensity(0.8, 2)
		counts[next]++
		if next != 0.6 && next != 0.8 && next != 1.0 {
			t.Fatalf("Expected 0.6, 0.8, or 1.0, got %f", next)
		}
	}

	ratio0_6 := float64(counts[0.6]) / float64(samples)
	if ratio0_6 < 0.23 || ratio0_6 > 0.43 {
		t.Errorf("Expected ~33%% to be 0.6, got %.1f%%", ratio0_6*100)
	}

	ratio0_8 := float64(counts[0.8]) / float64(samples)
	if ratio0_8 < 0.23 || ratio0_8 > 0.43 {
		t.Errorf("Expected ~33%% to be 0.8, got %.1f%%", ratio0_8*100)
	}

	ratio1_0 := float64(counts[1.0]) / float64(samples)
	if ratio1_0 < 0.23 || ratio1_0 > 0.43 {
		t.Errorf("Expected ~33%% to be 1.0, got %.1f%%", ratio1_0*100)
	}
}

func TestNextSpeedByIntensity_Level3(t *testing.T) {
	// Level 3: 33% 0.8mph, 33% 1.0mph, 33% 1.2mph
	counts := make(map[float64]int)
	samples := 1000

	for range samples {
		next := nextSpeedByIntensity(1.0, 3)
		counts[next]++
		if next != 0.8 && next != 1.0 && next != 1.2 {
			t.Fatalf("Expected 0.8, 1.0, or 1.2, got %f", next)
		}
	}

	ratio0_8 := float64(counts[0.8]) / float64(samples)
	if ratio0_8 < 0.23 || ratio0_8 > 0.43 {
		t.Errorf("Expected ~33%% to be 0.8, got %.1f%%", ratio0_8*100)
	}

	ratio1_0 := float64(counts[1.0]) / float64(samples)
	if ratio1_0 < 0.23 || ratio1_0 > 0.43 {
		t.Errorf("Expected ~33%% to be 1.0, got %.1f%%", ratio1_0*100)
	}

	ratio1_2 := float64(counts[1.2]) / float64(samples)
	if ratio1_2 < 0.23 || ratio1_2 > 0.43 {
		t.Errorf("Expected ~33%% to be 1.2, got %.1f%%", ratio1_2*100)
	}
}

func TestNextSpeedByIntensity_Level4(t *testing.T) {
	// Level 4: 33% 1.0mph, 33% 1.2mph, 33% 1.4mph
	counts := make(map[float64]int)
	samples := 1000

	for range samples {
		next := nextSpeedByIntensity(1.2, 4)
		counts[next]++
		if next != 1.0 && next != 1.2 && next != 1.4 {
			t.Fatalf("Expected 1.0, 1.2, or 1.4, got %f", next)
		}
	}

	ratio1_0 := float64(counts[1.0]) / float64(samples)
	if ratio1_0 < 0.23 || ratio1_0 > 0.43 {
		t.Errorf("Expected ~33%% to be 1.0, got %.1f%%", ratio1_0*100)
	}

	ratio1_2 := float64(counts[1.2]) / float64(samples)
	if ratio1_2 < 0.23 || ratio1_2 > 0.43 {
		t.Errorf("Expected ~33%% to be 1.2, got %.1f%%", ratio1_2*100)
	}

	ratio1_4 := float64(counts[1.4]) / float64(samples)
	if ratio1_4 < 0.23 || ratio1_4 > 0.43 {
		t.Errorf("Expected ~33%% to be 1.4, got %.1f%%", ratio1_4*100)
	}
}

func TestNextSpeedByIntensity_Level5(t *testing.T) {
	// Level 5: 33% 1.2mph, 33% 1.4mph, 33% 1.6mph
	counts := make(map[float64]int)
	samples := 1000

	for range samples {
		next := nextSpeedByIntensity(1.4, 5)
		counts[next]++
		if next != 1.2 && next != 1.4 && next != 1.6 {
			t.Fatalf("Expected 1.2, 1.4, or 1.6, got %f", next)
		}
	}

	ratio1_2 := float64(counts[1.2]) / float64(samples)
	if ratio1_2 < 0.23 || ratio1_2 > 0.43 {
		t.Errorf("Expected ~33%% to be 1.2, got %.1f%%", ratio1_2*100)
	}

	ratio1_4 := float64(counts[1.4]) / float64(samples)
	if ratio1_4 < 0.23 || ratio1_4 > 0.43 {
		t.Errorf("Expected ~33%% to be 1.4, got %.1f%%", ratio1_4*100)
	}

	ratio1_6 := float64(counts[1.6]) / float64(samples)
	if ratio1_6 < 0.23 || ratio1_6 > 0.43 {
		t.Errorf("Expected ~33%% to be 1.6, got %.1f%%", ratio1_6*100)
	}
}

func TestNextSpeedByIntensity_Level6(t *testing.T) {
	// Level 6: 33% 1.4mph, 33% 1.6mph, 33% 1.8mph
	counts := make(map[float64]int)
	samples := 1000

	for range samples {
		next := nextSpeedByIntensity(1.6, 6)
		counts[next]++
		if next != 1.4 && next != 1.6 && next != 1.8 {
			t.Fatalf("Expected 1.4, 1.6, or 1.8, got %f", next)
		}
	}

	ratio1_4 := float64(counts[1.4]) / float64(samples)
	if ratio1_4 < 0.23 || ratio1_4 > 0.43 {
		t.Errorf("Expected ~33%% to be 1.4, got %.1f%%", ratio1_4*100)
	}

	ratio1_6 := float64(counts[1.6]) / float64(samples)
	if ratio1_6 < 0.23 || ratio1_6 > 0.43 {
		t.Errorf("Expected ~33%% to be 1.6, got %.1f%%", ratio1_6*100)
	}

	ratio1_8 := float64(counts[1.8]) / float64(samples)
	if ratio1_8 < 0.23 || ratio1_8 > 0.43 {
		t.Errorf("Expected ~33%% to be 1.8, got %.1f%%", ratio1_8*100)
	}
}

func TestNextSpeedByIntensity_Level7(t *testing.T) {
	// Level 7: 50% 1.6mph, 50% 1.8mph
	counts := make(map[float64]int)
	samples := 1000

	for range samples {
		next := nextSpeedByIntensity(1.8, 7)
		counts[next]++
		if next != 1.6 && next != 1.8 {
			t.Fatalf("Expected 1.6 or 1.8, got %f", next)
		}
	}

	ratio := float64(counts[1.8]) / float64(samples)
	if ratio < 0.40 || ratio > 0.60 {
		t.Errorf("Expected ~50%% to be 1.8, got %.1f%%", ratio*100)
	}
}

func TestNextSpeedByIntensity_AllLevels(t *testing.T) {
	tests := []struct {
		level    int
		current  float64
		expected []float64
	}{
		{1, 0.6, []float64{0.6, 0.8}},
		{2, 0.8, []float64{0.6, 0.8, 1.0}},
		{3, 1.0, []float64{0.8, 1.0, 1.2}},
		{4, 1.2, []float64{1.0, 1.2, 1.4}},
		{5, 1.4, []float64{1.2, 1.4, 1.6}},
		{6, 1.6, []float64{1.4, 1.6, 1.8}},
		{7, 1.8, []float64{1.6, 1.8}},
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
		speed:          1.8,
		targetSpeed:    1.6,
		msgChan:        make(chan tea.Msg, 10),
	}

	result, _ := m.Update(tea.KeyMsg{Type: tea.KeyLeft})
	updated := result.(model)

	if updated.intensityLevel != 2 {
		t.Errorf("Expected intensity 2, got %d", updated.intensityLevel)
	}
	if math.Abs(updated.targetSpeed-0.8) > 0.01 {
		t.Errorf("Expected targetSpeed 0.8 for level 2, got %f", updated.targetSpeed)
	}
}

func TestModelUpdate_KeyMsg_RightArrow_IncreasesIntensity(t *testing.T) {
	m := model{
		intensityLevel: 2,
		speed:          0.6,
		targetSpeed:    0.8,
		msgChan:        make(chan tea.Msg, 10),
	}

	result, _ := m.Update(tea.KeyMsg{Type: tea.KeyRight})
	updated := result.(model)

	if updated.intensityLevel != 3 {
		t.Errorf("Expected intensity 3, got %d", updated.intensityLevel)
	}
	if math.Abs(updated.targetSpeed-1.0) > 0.01 {
		t.Errorf("Expected targetSpeed 1.0 for level 3, got %f", updated.targetSpeed)
	}
}

func TestModelUpdate_KeyMsg_UpArrow_IncreasesCheckIntervalImmediately(t *testing.T) {
	m := model{
		connected:       true,
		nextSpeedChange: time.Now().Add(1 * time.Minute),
		msgChan:         make(chan tea.Msg, 10),
	}

	before := time.Now()
	result, cmd := m.Update(tea.KeyMsg{Type: tea.KeyUp})
	after := time.Now()
	updated := result.(model)

	if cmd == nil {
		t.Fatal("Expected non-nil command when increasing check interval")
	}

	minExpected := before.Add(3*time.Minute + 30*time.Second - 250*time.Millisecond)
	maxExpected := after.Add(3*time.Minute + 30*time.Second + 250*time.Millisecond)
	if updated.nextSpeedChange.Before(minExpected) || updated.nextSpeedChange.After(maxExpected) {
		t.Fatalf("Expected nextSpeedChange in [%v, %v], got %v", minExpected, maxExpected, updated.nextSpeedChange)
	}
}

func TestModelUpdate_KeyMsg_DownArrow_DecreasesCheckIntervalImmediately(t *testing.T) {
	m := model{
		connected:       true,
		nextSpeedChange: time.Now().Add(9 * time.Minute),
		msgChan:         make(chan tea.Msg, 10),
	}

	before := time.Now()
	result, cmd := m.Update(tea.KeyMsg{Type: tea.KeyDown})
	after := time.Now()
	updated := result.(model)

	if cmd == nil {
		t.Fatal("Expected non-nil command when decreasing check interval")
	}

	minExpected := before.Add(2*time.Minute + 30*time.Second - 250*time.Millisecond)
	maxExpected := after.Add(2*time.Minute + 30*time.Second + 250*time.Millisecond)
	if updated.nextSpeedChange.Before(minExpected) || updated.nextSpeedChange.After(maxExpected) {
		t.Fatalf("Expected nextSpeedChange in [%v, %v], got %v", minExpected, maxExpected, updated.nextSpeedChange)
	}
}

func TestModelUpdate_KeyMsg_UpArrow_ClampsAtTenMinutes(t *testing.T) {
	m := model{
		connected: true,
		msgChan:   make(chan tea.Msg, 10),
	}

	var result tea.Model = m
	for range 30 {
		result, _ = result.(model).Update(tea.KeyMsg{Type: tea.KeyUp})
	}
	updated := result.(model)

	remaining := time.Until(updated.nextSpeedChange)
	if remaining < 9*time.Minute+45*time.Second || remaining > 10*time.Minute+250*time.Millisecond {
		t.Fatalf("Expected clamped interval near 10m, got %v", remaining)
	}
}

func TestModelUpdate_KeyMsg_DownArrow_ClampsAtThirtySeconds(t *testing.T) {
	m := model{
		connected: true,
		msgChan:   make(chan tea.Msg, 10),
	}

	var result tea.Model = m
	for range 30 {
		result, _ = result.(model).Update(tea.KeyMsg{Type: tea.KeyDown})
	}
	updated := result.(model)

	remaining := time.Until(updated.nextSpeedChange)
	if remaining < 250*time.Millisecond || remaining > 30*time.Second+250*time.Millisecond {
		t.Fatalf("Expected clamped interval near 30s, got %v", remaining)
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

func TestModelUpdate_IntensityUpMsg_ClampsAt7(t *testing.T) {
	m := model{
		intensityLevel: 7,
		msgChan:        make(chan tea.Msg, 10),
	}

	result, _ := m.Update(tea.KeyMsg{Type: tea.KeyRight})
	updated := result.(model)

	if updated.intensityLevel != 7 {
		t.Errorf("Expected intensity to clamp at 7, got %d", updated.intensityLevel)
	}
}

func TestModelUpdate_TickMsg_UsesCurrentIntensity(t *testing.T) {
	m := model{
		intensityLevel: 7,
		targetSpeed:    1.8,
		connected:      true,
		msgChan:        make(chan tea.Msg, 10),
	}

	result, _ := m.Update(TickMsg{At: time.Now(), Generation: 0})
	updated := result.(model)

	// Level 7 produces 1.6 or 1.8, plus pause
	if updated.targetSpeed != 0.0 && updated.targetSpeed != 1.6 && updated.targetSpeed != 1.8 {
		t.Errorf("Expected targetSpeed 0.0, 1.6, or 1.8 for level 7, got %f", updated.targetSpeed)
	}
}

func TestModelUpdate_TickMsg_IgnoresStaleGeneration(t *testing.T) {
	next := time.Now().Add(2 * time.Minute)
	m := model{
		connected:       true,
		targetSpeed:     0.8,
		nextSpeedChange: next,
		checkInterval:   3 * time.Minute,
		tickGeneration:  2,
		msgChan:         make(chan tea.Msg, 10),
	}

	result, cmd := m.Update(TickMsg{At: time.Now(), Generation: 1})
	updated := result.(model)

	if cmd != nil {
		t.Fatal("Expected nil command when stale tick is ignored")
	}
	if updated.targetSpeed != 0.8 {
		t.Fatalf("Expected targetSpeed unchanged at 0.8, got %f", updated.targetSpeed)
	}
	if !updated.nextSpeedChange.Equal(next) {
		t.Fatalf("Expected nextSpeedChange unchanged at %v, got %v", next, updated.nextSpeedChange)
	}
}

func TestModelUpdate_TickMsg_IgnoresWhenDisconnected(t *testing.T) {
	next := time.Now().Add(2 * time.Minute)
	m := model{
		connected:       false,
		targetSpeed:     0.8,
		nextSpeedChange: next,
		checkInterval:   3 * time.Minute,
		tickGeneration:  2,
		msgChan:         make(chan tea.Msg, 10),
	}

	result, cmd := m.Update(TickMsg{At: time.Now(), Generation: 2})
	updated := result.(model)

	if cmd != nil {
		t.Fatal("Expected nil command when disconnected tick is ignored")
	}
	if updated.targetSpeed != 0.8 {
		t.Fatalf("Expected targetSpeed unchanged at 0.8, got %f", updated.targetSpeed)
	}
	if !updated.nextSpeedChange.Equal(next) {
		t.Fatalf("Expected nextSpeedChange unchanged at %v, got %v", next, updated.nextSpeedChange)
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

	if !strings.Contains(view, "3/7") {
		t.Errorf("Expected view to contain '3/7', got: %s", view)
	}
}

func TestModelView_IntensityLevelFormatting(t *testing.T) {
	tests := []struct {
		level    int
		expected string
	}{
		{1, "1/7"},
		{2, "2/7"},
		{3, "3/7"},
		{4, "4/7"},
		{5, "5/7"},
		{6, "6/7"},
		{7, "7/7"},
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

func TestModelUpdate_IntensityChange_SetsLevel7UpperPresetOnIncrease(t *testing.T) {
	m := model{
		intensityLevel: 1,
		targetSpeed:    0.6,
		speed:          0.6,
		connected:      true,
		msgChan:        make(chan tea.Msg, 10),
	}

	// Go from level 1 to level 7 (6 key presses)
	result, _ := m.Update(tea.KeyMsg{Type: tea.KeyRight})
	result, _ = result.(model).Update(tea.KeyMsg{Type: tea.KeyRight})
	result, _ = result.(model).Update(tea.KeyMsg{Type: tea.KeyRight})
	result, _ = result.(model).Update(tea.KeyMsg{Type: tea.KeyRight})
	result, _ = result.(model).Update(tea.KeyMsg{Type: tea.KeyRight})
	updated, _ := result.(model).Update(tea.KeyMsg{Type: tea.KeyRight})
	final := updated.(model)

	if final.intensityLevel != 7 {
		t.Errorf("Expected intensity 7, got %d", final.intensityLevel)
	}
	if math.Abs(final.targetSpeed-1.8) > 0.01 {
		t.Errorf("Expected targetSpeed 1.8 for level 7 upper preset on increase, got %f", final.targetSpeed)
	}
}

func TestModelUpdate_IntensityChange_SetsLevel1LowerPreset(t *testing.T) {
	m := model{
		intensityLevel: 7,
		targetSpeed:    1.8,
		speed:          1.8,
		connected:      true,
		msgChan:        make(chan tea.Msg, 10),
	}

	// Go from level 7 to level 1 (6 key presses)
	result, _ := m.Update(tea.KeyMsg{Type: tea.KeyLeft})
	result, _ = result.(model).Update(tea.KeyMsg{Type: tea.KeyLeft})
	result, _ = result.(model).Update(tea.KeyMsg{Type: tea.KeyLeft})
	result, _ = result.(model).Update(tea.KeyMsg{Type: tea.KeyLeft})
	result, _ = result.(model).Update(tea.KeyMsg{Type: tea.KeyLeft})
	updated, _ := result.(model).Update(tea.KeyMsg{Type: tea.KeyLeft})
	final := updated.(model)

	if final.intensityLevel != 1 {
		t.Errorf("Expected intensity 1, got %d", final.intensityLevel)
	}
	if math.Abs(final.targetSpeed-0.6) > 0.01 {
		t.Errorf("Expected targetSpeed 0.6 for level 1 lower preset, got %f", final.targetSpeed)
	}
}

func TestModelUpdate_IntensityChange_UsesDeterministicLevelSpeed(t *testing.T) {
	tests := []struct {
		name        string
		startLevel  int
		startSpeed  float64
		startTarget float64
		endLevel    int
		expected    float64
	}{
		{"right sets level 3 middle", 2, 0.6, 0.8, 3, 1.0},
		{"right sets level 6 middle", 5, 1.2, 1.4, 6, 1.6},
		{"right sets level 7 upper preset", 6, 1.4, 1.6, 7, 1.8},
		{"left sets level 4 middle", 5, 1.8, 1.6, 4, 1.2},
		{"left sets level 1 lower preset", 2, 1.0, 0.8, 1, 0.6},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := model{
				intensityLevel: tt.startLevel,
				targetSpeed:    tt.startTarget,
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
			if math.Abs(final.targetSpeed-tt.expected) > 0.01 {
				t.Errorf("Expected targetSpeed %f, got %f", tt.expected, final.targetSpeed)
			}
		})
	}
}

func TestSpeedForIntensityChange(t *testing.T) {
	tests := []struct {
		level    int
		expected float64
	}{
		{1, 0.6},
		{2, 0.8},
		{3, 1.0},
		{4, 1.2},
		{5, 1.4},
		{6, 1.6},
		{7, 1.8},
		{0, 0.6},
		{99, 0.6},
	}

	for _, tt := range tests {
		got := speedForIntensityChange(tt.level)
		if math.Abs(got-tt.expected) > 0.01 {
			t.Errorf("speedForIntensityChange(%d) = %f, want %f", tt.level, got, tt.expected)
		}
	}
}

func TestChooseNextSpeed_UsesProvidedCheckInterval(t *testing.T) {
	_, interval := chooseNextSpeed(2, 4*time.Minute, 0.9, 0.2)
	if interval != 4*time.Minute {
		t.Fatalf("Expected interval 4m, got %v", interval)
	}
}

func TestChooseNextSpeed_PauseUsesProvidedCheckInterval(t *testing.T) {
	speed, interval := chooseNextSpeed(2, 4*time.Minute, 0.1, 0.2)
	if speed != 0 {
		t.Fatalf("Expected pause speed 0, got %f", speed)
	}
	if interval != 4*time.Minute {
		t.Fatalf("Expected interval 4m, got %v", interval)
	}
}

func TestClampGlobalSpeed(t *testing.T) {
	tests := []struct {
		name     string
		input    float64
		expected float64
	}{
		{"below minimum", 0.2, 0.6},
		{"at minimum", 0.6, 0.6},
		{"in range", 1.4, 1.4},
		{"at maximum", 1.8, 1.8},
		{"above maximum", 2.5, 1.8},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := clampGlobalSpeed(tt.input)
			if got != tt.expected {
				t.Fatalf("clampGlobalSpeed(%f) = %f, want %f", tt.input, got, tt.expected)
			}
		})
	}
}

func TestGetDistributionText(t *testing.T) {
	tests := []struct {
		level    int
		expected string
	}{
		{1, "Stopped: 20% | 0.6mph: 40% | 0.8mph: 40%"},
		{2, "Stopped: 20% | 0.6mph: 27% | 0.8mph: 27% | 1.0mph: 27%"},
		{3, "Stopped: 20% | 0.8mph: 27% | 1.0mph: 27% | 1.2mph: 27%"},
		{4, "Stopped: 20% | 1.0mph: 27% | 1.2mph: 27% | 1.4mph: 27%"},
		{5, "Stopped: 20% | 1.2mph: 27% | 1.4mph: 27% | 1.6mph: 27%"},
		{6, "Stopped: 20% | 1.4mph: 27% | 1.6mph: 27% | 1.8mph: 27%"},
		{7, "Stopped: 20% | 1.6mph: 40% | 1.8mph: 40%"},
		{0, "Stopped: 20% | 0.6mph: 40% | 0.8mph: 40%"},  // default case
		{99, "Stopped: 20% | 0.6mph: 40% | 0.8mph: 40%"}, // default case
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
		speed:           1.0,
		intensityLevel:  3,
		nextSpeedChange: time.Now().Add(2 * time.Minute),
		msgChan:         make(chan tea.Msg, 10),
	}

	view := m.View()

	expected := "Stopped: 20% | 0.8mph: 27% | 1.0mph: 27% | 1.2mph: 27%"
	if !strings.Contains(view, expected) {
		t.Errorf("Expected view to contain distribution %q, got: %s", expected, view)
	}
}

func TestModelUpdate_IntensityChange_UsesLevelSpeed_NotActualOrTarget(t *testing.T) {
	m := model{
		intensityLevel: 1,
		targetSpeed:    0.8,
		speed:          1.8,
		connected:      true,
		msgChan:        make(chan tea.Msg, 10),
	}

	result, _ := m.Update(tea.KeyMsg{Type: tea.KeyRight})
	updated := result.(model)

	if updated.intensityLevel != 2 {
		t.Errorf("Expected intensity 2, got %d", updated.intensityLevel)
	}
	if math.Abs(updated.targetSpeed-0.8) > 0.01 {
		t.Errorf("Expected targetSpeed to be 0.8 (level 2 speed), got %f", updated.targetSpeed)
	}
}
