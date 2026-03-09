package main

import (
	"bytes"
	"math"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

func TestEncodeSpeedCommand_0_6mph(t *testing.T) {
	cmd := encodeSpeedCommand(0.6)
	expected := []byte{0x02, 0x60, 0x00}
	if !bytes.Equal(cmd, expected) {
		t.Errorf("Expected %v, got %v", expected, cmd)
	}
}

func TestEncodeSpeedCommand_0_8mph(t *testing.T) {
	cmd := encodeSpeedCommand(0.8)
	expected := []byte{0x02, 0x80, 0x00}
	if !bytes.Equal(cmd, expected) {
		t.Errorf("Expected %v, got %v", expected, cmd)
	}
}

func TestEncodePauseCommand(t *testing.T) {
	cmd := encodePauseCommand()
	expected := []byte{0x08, 0x02}
	if !bytes.Equal(cmd, expected) {
		t.Errorf("Expected %v, got %v", expected, cmd)
	}
}

func TestEncodeStartResumeCommand(t *testing.T) {
	cmd := encodeStartResumeCommand()
	expected := []byte{0x07}
	if !bytes.Equal(cmd, expected) {
		t.Errorf("Expected %v, got %v", expected, cmd)
	}
}

func TestEncodeSpeedCommand_RoundTrip(t *testing.T) {
	testCases := []float64{0.5, 0.6, 0.8, 1.0}
	for _, mph := range testCases {
		cmd := encodeSpeedCommand(mph)
		decoded, err := decodeTreadmillSpeed(cmd[1:])
		if err != nil {
			t.Fatalf("Failed to decode: %v", err)
		}
		if math.Abs(decoded-mph) > 0.02 {
			t.Errorf("Round-trip for %.2f mph: got %.2f", mph, decoded)
		}
	}
}

func TestDecodeTreadmillSpeed_1mph(t *testing.T) {
	// 160 in decimal = 0x00a0 little-endian = 0xa0, 0x00
	// 160 * 0.01 km/h = 1.6 km/h = 0.994 mph (≈ 1.0 mph)
	data := []byte{0xa0, 0x00}
	mph, err := decodeTreadmillSpeed(data)
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}
	if math.Abs(mph-1.0) > 0.01 {
		t.Errorf("Expected ~1.0 mph, got %f", mph)
	}
}

func TestDecodeTreadmillSpeed_ZeroSpeed(t *testing.T) {
	data := []byte{0x00, 0x00}
	mph, err := decodeTreadmillSpeed(data)
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}
	if mph != 0.0 {
		t.Errorf("Expected 0.0 mph, got %f", mph)
	}
}

func TestDecodeTreadmillSpeed_HalfMph(t *testing.T) {
	data := []byte{0x50, 0x00}
	mph, err := decodeTreadmillSpeed(data)
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}
	if math.Abs(mph-0.5) > 0.01 {
		t.Errorf("Expected ~0.5 mph, got %f", mph)
	}
}

func TestDecodeTreadmillSpeed_InvalidFormat(t *testing.T) {
	data := []byte{0x00}
	_, err := decodeTreadmillSpeed(data)
	if err == nil {
		t.Fatal("Expected error for invalid format, got nil")
	}
}

type mockCharacteristic struct {
	notifyCallback func([]byte)
}

func (m *mockCharacteristic) EnableNotifications(callback func([]byte)) error {
	m.notifyCallback = callback
	return nil
}

func TestDecodeFTMSPayload_ExtractsSpeed(t *testing.T) {
	// Real FTMS payload from device: [0x84, 0x4, 0x80, 0x0, ...]
	// Speed is at bytes[2:4] = [0x80, 0x00]
	// 0x80 | (0x00 << 8) = 128 decimal
	// 128 * 0.01 km/h = 1.28 km/h = 0.80 mph
	payload := []byte{0x84, 0x4, 0x80, 0x0, 0x7d, 0xc, 0x0, 0x17, 0x1, 0xff, 0xff, 0xff, 0x70, 0x21}
	mph, err := decodeFTMSPayload(payload)
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}
	expectedMPH := 0.80
	if math.Abs(mph-expectedMPH) > 0.01 {
		t.Errorf("Expected ~%.2f mph, got %f", expectedMPH, mph)
	}
}

func TestSubscribeToNotifications_WritesToChannel(t *testing.T) {
	mock := &mockCharacteristic{}
	msgChan := make(chan tea.Msg, 1)

	err := subscribeToNotifications(mock, msgChan)
	if err != nil {
		t.Fatalf("subscribeToNotifications failed: %v", err)
	}

	// Simulate notification with real FTMS payload
	testData := []byte{0x84, 0x4, 0x80, 0x0, 0x7d, 0xc, 0x0, 0x17, 0x1, 0xff, 0xff, 0xff, 0x70, 0x21}
	mock.notifyCallback(testData)

	// Read message from channel
	select {
	case msg := <-msgChan:
		bleMsg, ok := msg.(BLEStatusMsg)
		if !ok {
			t.Fatalf("Expected BLEStatusMsg, got %T", msg)
		}
		expectedMPH := 0.80
		if math.Abs(bleMsg.Speed-expectedMPH) > 0.01 {
			t.Errorf("Expected ~%.2f mph, got %f", expectedMPH, bleMsg.Speed)
		}
		if bleMsg.Timestamp.IsZero() {
			t.Error("Expected timestamp to be set")
		}
	case <-time.After(100 * time.Millisecond):
		t.Fatal("Timeout waiting for message")
	}
}

func TestSubscribeToNotifications_InvalidData(t *testing.T) {
	mock := &mockCharacteristic{}
	msgChan := make(chan tea.Msg, 1)

	err := subscribeToNotifications(mock, msgChan)
	if err != nil {
		t.Fatalf("subscribeToNotifications failed: %v", err)
	}

	// Simulate invalid notification (too short)
	testData := []byte{0x00}
	mock.notifyCallback(testData)

	// Should not write to channel
	select {
	case msg := <-msgChan:
		t.Fatalf("Expected no message, got %v", msg)
	case <-time.After(50 * time.Millisecond):
		// Expected - no message sent
	}
}

func TestInitBLEConnection_ReturnsCommand(t *testing.T) {
	msgChan := make(chan tea.Msg, 10)
	cmd := InitBLEConnection(msgChan, testTreadmillAddress)

	if cmd == nil {
		t.Fatal("Expected non-nil command from InitBLEConnection()")
	}
}

func TestSubscribeToNotifications_RapidSpeedChanges(t *testing.T) {
	mock := &mockCharacteristic{}
	msgChan := make(chan tea.Msg, 10)

	err := subscribeToNotifications(mock, msgChan)
	if err != nil {
		t.Fatalf("subscribeToNotifications failed: %v", err)
	}

	// Simulate rapid speed changes
	speeds := [][]byte{
		{0xa0, 0x00}, // ~1.0 mph
		{0x50, 0x00}, // ~0.5 mph
		{0x80, 0x0},  // ~0.8 mph
	}

	ftmsPayload := func(speedBytes []byte) []byte {
		return append([]byte{0x84, 0x04}, append(speedBytes, 0x7d, 0x0c, 0x00, 0x17, 0x01, 0xff, 0xff, 0xff, 0x70, 0x21)...)
	}

	for i, speedBytes := range speeds {
		mock.notifyCallback(ftmsPayload(speedBytes))

		select {
		case msg := <-msgChan:
			bleMsg, ok := msg.(BLEStatusMsg)
			if !ok {
				t.Fatalf("Message %d: expected BLEStatusMsg, got %T", i, msg)
			}
			if bleMsg.Speed < 0 || bleMsg.Speed > 2 {
				t.Errorf("Message %d: speed out of expected range: %f", i, bleMsg.Speed)
			}
		case <-time.After(100 * time.Millisecond):
			t.Fatalf("Message %d: timeout waiting for message", i)
		}
	}
}
