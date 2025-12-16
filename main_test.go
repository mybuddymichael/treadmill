package main

import (
	"fmt"
	"strings"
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

func TestDecodeTreadmillData_ValidData(t *testing.T) {
	// Speed: 1.60 km/h (0x00A0 = 160), Time: 45s (0x002D = 45)
	data := []byte{
		0x00, 0x02, // Flags
		0xA0, 0x00, // Speed: 160 * 0.01 = 1.60 km/h
		0x00, 0x00, 0x00, // Distance
		0x00, 0x00, 0x00, 0x00, // Padding
		0x00, 0x00,
		0x2D, 0x00, // Elapsed: 45s
	}

	result := decodeTreadmillData(data)

	if !strings.Contains(result, "1.60 km/h") {
		t.Errorf("Expected '1.60 km/h' in output, got: %s", result)
	}
	if !strings.Contains(result, "45s") {
		t.Errorf("Expected '45s' in output, got: %s", result)
	}
	if !strings.Contains(result, "a0 00") {
		t.Errorf("Expected hex 'a0 00' in output, got: %s", result)
	}
}

func TestDecodeTreadmillData_ShortData(t *testing.T) {
	data := []byte{0x00, 0x02}
	result := decodeTreadmillData(data)

	if !strings.Contains(result, "00 02") {
		t.Errorf("Expected hex output for short data, got: %s", result)
	}
	if strings.Contains(result, "Speed:") {
		t.Errorf("Should not decode short data, got: %s", result)
	}
}

func TestDecodeFitnessMachineStatus_KnownOpCode(t *testing.T) {
	data := []byte{0x05, 0xA0, 0x00} // Target Speed Changed
	result := decodeFitnessMachineStatus(data)

	if !strings.Contains(result, "Target Speed Changed") {
		t.Errorf("Expected decoded status, got: %s", result)
	}
	if !strings.Contains(result, "0x05") {
		t.Errorf("Expected op code in output, got: %s", result)
	}
	if !strings.Contains(result, "05 a0 00") {
		t.Errorf("Expected hex in output, got: %s", result)
	}
}

func TestDecodeFitnessMachineStatus_UnknownOpCode(t *testing.T) {
	data := []byte{0xFF}
	result := decodeFitnessMachineStatus(data)

	if !strings.Contains(result, "Unknown") {
		t.Errorf("Expected 'Unknown' status, got: %s", result)
	}
	if !strings.Contains(result, "0xff") {
		t.Errorf("Expected op code in output, got: %s", result)
	}
}
