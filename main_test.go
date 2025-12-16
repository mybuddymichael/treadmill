package main

import (
	"fmt"
	"testing"

	"tinygo.org/x/bluetooth"
)

type mockAdapter struct {
	connectCalled bool
	connectAddr   bluetooth.Address
	connectErr    error
	device        *bluetooth.Device
}

func (m *mockAdapter) Connect(addr bluetooth.Address, _ bluetooth.ConnectionParams) (*bluetooth.Device, error) {
	m.connectCalled = true
	m.connectAddr = addr
	return m.device, m.connectErr
}

func TestConnectDevice_Success(t *testing.T) {
	// Setup mock
	originalConnector := connector
	t.Cleanup(func() { connector = originalConnector })

	mockDev := &bluetooth.Device{}
	mock := &mockAdapter{device: mockDev}
	connector = mock

	// Test
	result := connectDevice("12345678-1234-1234-1234-1234567890AB")

	// Verify
	if !mock.connectCalled {
		t.Error("Connect not called")
	}
	if result != mockDev {
		t.Error("Wrong device returned")
	}
}

func TestConnectDevice_ParsesAddress(t *testing.T) {
	originalConnector := connector
	t.Cleanup(func() { connector = originalConnector })

	mock := &mockAdapter{device: &bluetooth.Device{}}
	connector = mock

	connectDevice("12345678-1234-1234-1234-1234567890AB")

	expected := "f96ca48b-e191-d079-eac7-248a064a5d23"
	if mock.connectAddr.String() != expected {
		t.Errorf("Address mismatch: got %s, want %s", mock.connectAddr.String(), expected)
	}
}

func TestConnectDevice_PanicsOnError(t *testing.T) {
	originalConnector := connector
	defer func() {
		connector = originalConnector
		if r := recover(); r == nil {
			t.Error("Expected panic on connection error")
		}
	}()

	mock := &mockAdapter{connectErr: fmt.Errorf("connection failed")}
	connector = mock

	connectDevice("12345678-1234-1234-1234-1234567890AB")
}
