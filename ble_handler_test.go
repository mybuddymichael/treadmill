package main

import (
	"math"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

func TestDecodeTreadmillSpeed_1mph(t *testing.T) {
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

func TestSubscribeToNotifications_WritesToChannel(t *testing.T) {
	mock := &mockCharacteristic{}
	msgChan := make(chan tea.Msg, 1)

	err := subscribeToNotifications(mock, msgChan)
	if err != nil {
		t.Fatalf("subscribeToNotifications failed: %v", err)
	}

	// Simulate notification with 1mph data (FTMS format: [flags, speed_low, speed_high])
	testData := []byte{0x00, 0xa0, 0x00}
	mock.notifyCallback(testData)

	// Read message from channel
	select {
	case msg := <-msgChan:
		bleMsg, ok := msg.(BLEStatusMsg)
		if !ok {
			t.Fatalf("Expected BLEStatusMsg, got %T", msg)
		}
		if math.Abs(bleMsg.Speed-1.0) > 0.01 {
			t.Errorf("Expected ~1.0 mph, got %f", bleMsg.Speed)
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
