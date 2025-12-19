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
