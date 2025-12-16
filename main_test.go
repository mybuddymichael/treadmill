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

func TestDecodeFitnessMachineStatus_TargetSpeedChanged_WithSpeed(t *testing.T) {
	// Speed: 0xA0 (160) = 1.60 km/h = ~0.99 mph
	data := []byte{0x05, 0xA0, 0x00}
	result := decodeFitnessMachineStatus(data)

	if !strings.Contains(result, "Target Speed Changed") {
		t.Errorf("Expected 'Target Speed Changed', got: %s", result)
	}
	if !strings.Contains(result, "1.60 km/h") {
		t.Errorf("Expected '1.60 km/h' in output, got: %s", result)
	}
	if !strings.Contains(result, "mph") {
		t.Errorf("Expected mph in output, got: %s", result)
	}
	if !strings.Contains(result, "05 a0 00") {
		t.Errorf("Expected hex in output, got: %s", result)
	}
}

func TestDecodeFitnessMachineStatus_TargetSpeedChanged_ShortData(t *testing.T) {
	data := []byte{0x05}
	result := decodeFitnessMachineStatus(data)

	if !strings.Contains(result, "Target Speed Changed") {
		t.Errorf("Expected 'Target Speed Changed', got: %s", result)
	}
	// Should still show hex when no speed data
	if !strings.Contains(result, "05") {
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

func TestDecodeFitnessMachineStatus_PauseTreadmill(t *testing.T) {
	// Status code 02 02 = pause treadmill
	data := []byte{0x02, 0x02}
	result := decodeFitnessMachineStatus(data)

	if !strings.Contains(result, "Stopped/Paused") {
		t.Errorf("Expected 'Stopped/Paused' for 02 02, got: %s", result)
	}
	if !strings.Contains(result, "0x02") {
		t.Errorf("Expected opcode 0x02 in output, got: %s", result)
	}
}

func TestDecodeFitnessMachineStatus_EndWorkout(t *testing.T) {
	// Status code 02 01 = end workout
	data := []byte{0x02, 0x01}
	result := decodeFitnessMachineStatus(data)

	if !strings.Contains(result, "Stopped/Paused") && !strings.Contains(result, "End Workout") {
		t.Errorf("Expected status name for 02 01, got: %s", result)
	}
	if !strings.Contains(result, "0x02") {
		t.Errorf("Expected opcode 0x02 in output, got: %s", result)
	}
}

func TestDecodeFitnessMachineStatus_StartMovement(t *testing.T) {
	// Status code 04 = start movement (NOT "Stop by User")
	data := []byte{0x04}
	result := decodeFitnessMachineStatus(data)

	if strings.Contains(result, "Stop by User") {
		t.Errorf("Should NOT show 'Stop by User' for 0x04, got: %s", result)
	}
	if !strings.Contains(result, "0x04") {
		t.Errorf("Expected opcode 0x04 in output, got: %s", result)
	}
}

type mockService struct {
	discoverErr error
	chars       []bluetooth.DeviceCharacteristic
}

func (m *mockService) DiscoverCharacteristics(_ []bluetooth.UUID) ([]bluetooth.DeviceCharacteristic, error) {
	return m.chars, m.discoverErr
}

func TestFindCharacteristic_DiscoverError(t *testing.T) {
	service := &mockService{
		discoverErr: fmt.Errorf("discovery failed"),
	}

	_, err := findCharacteristic(service, "00002acd-0000-1000-8000-00805f9b34fb")
	if err == nil {
		t.Fatal("Expected error, got nil")
	}
	if !strings.Contains(err.Error(), "discover characteristics") {
		t.Errorf("Expected 'discover characteristics' in error, got: %v", err)
	}
}

func TestFindCharacteristic_NotFound(t *testing.T) {
	service := &mockService{
		chars: []bluetooth.DeviceCharacteristic{},
	}

	_, err := findCharacteristic(service, "00002ada-0000-1000-8000-00805f9b34fb")
	if err == nil {
		t.Fatal("Expected error, got nil")
	}
	if !strings.Contains(err.Error(), "not found") {
		t.Errorf("Expected 'not found' in error, got: %v", err)
	}
}

func TestGetDecoderForUUID_TreadmillData(t *testing.T) {
	decoder := getDecoderForUUID(treadmillDataUUID)
	if decoder == nil {
		t.Fatal("Expected decoder for treadmill data UUID")
	}

	// Test that decoder returns expected output format
	result := decoder([]byte{
		0x00, 0x02,
		0xA0, 0x00, // Speed
		0x00, 0x00, 0x00,
		0x00, 0x00, 0x00, 0x00,
		0x00, 0x00,
		0x2D, 0x00, // Elapsed
	})

	if !strings.Contains(result, "Speed:") {
		t.Errorf("Expected 'Speed:' in decoded output, got: %s", result)
	}
}

func TestGetDecoderForUUID_FitnessMachineStatus(t *testing.T) {
	decoder := getDecoderForUUID(ftmsStatusUUID)
	if decoder == nil {
		t.Fatal("Expected decoder for status UUID")
	}

	result := decoder([]byte{0x05, 0xA0, 0x00})
	if !strings.Contains(result, "Target Speed Changed") {
		t.Errorf("Expected 'Target Speed Changed', got: %s", result)
	}
}

func TestGetDecoderForUUID_UnknownUUID(t *testing.T) {
	decoder := getDecoderForUUID("00001234-0000-1000-8000-00805f9b34fb")
	if decoder == nil {
		t.Fatal("Expected fallback decoder for unknown UUID")
	}

	// Fallback should return hex representation
	result := decoder([]byte{0xFF, 0xAA, 0xBB})
	if !strings.Contains(result, "ff aa bb") {
		t.Errorf("Expected hex output, got: %s", result)
	}
}

func TestIsTreadmillDataKeepAlive_TrueCase(t *testing.T) {
	// Keep-alive pattern (14 bytes): 84 04 00 00 00 00 00 00 00 ff ff ff 00 00
	// Flags, Speed=0, ..., Elapsed=0
	data := []byte{0x84, 0x04, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0xFF, 0xFF, 0xFF, 0x00, 0x00}
	if !isTreadmillDataKeepAlive(data) {
		t.Errorf("Expected keep-alive detection, got false")
	}
}

func TestIsTreadmillDataKeepAlive_RealData(t *testing.T) {
	// Real speed data (14 bytes): speed=0xA0 0x00 (1.6 km/h), elapsed=0x2D 0x00 (45s)
	data := []byte{0x00, 0x02, 0xA0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x2D, 0x00}
	if isTreadmillDataKeepAlive(data) {
		t.Errorf("Expected false for real data, got true")
	}
}

func TestIsTreadmillDataKeepAlive_ShortData(t *testing.T) {
	data := []byte{0x84, 0x04, 0x00}
	if isTreadmillDataKeepAlive(data) {
		t.Errorf("Expected false for short data, got true")
	}
}

func TestIsTreadmillDataKeepAlive_NonZeroSpeed(t *testing.T) {
	// Same pattern but with non-zero speed
	data := []byte{0x84, 0x04, 0xA0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0xFF, 0xFF, 0xFF, 0x00, 0x00}
	if isTreadmillDataKeepAlive(data) {
		t.Errorf("Expected false when speed is non-zero, got true")
	}
}

func TestIsTreadmillDataKeepAlive_NonZeroElapsed(t *testing.T) {
	// Same pattern but with non-zero elapsed time
	data := []byte{0x84, 0x04, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0xFF, 0xFF, 0xFF, 0x2D, 0x00}
	if isTreadmillDataKeepAlive(data) {
		t.Errorf("Expected false when elapsed is non-zero, got true")
	}
}

func TestIsTreadmillDataDuplicate_SameSpeedOnly(t *testing.T) {
	// Packet 1: 84 04 60 00 ... 00 00 (speed=0x60, elapsed=0x00)
	data1 := []byte{0x84, 0x04, 0x60, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0xFF, 0xFF, 0xFF, 0x00, 0x00}
	// Packet 2: 84 04 60 00 ... 01 00 (same speed, elapsed incremented)
	data2 := []byte{0x84, 0x04, 0x60, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0xFF, 0xFF, 0xFF, 0x01, 0x00}

	// Should not be duplicate on first call (no last speed recorded)
	isDup1 := isTreadmillDataDuplicate(data1, nil)
	if isDup1 {
		t.Errorf("First packet should not be considered duplicate")
	}

	// Store speed from first packet
	lastSpeed := extractTreadmillDataSpeed(data1)

	// Should be duplicate on second call with same speed
	isDup2 := isTreadmillDataDuplicate(data2, &lastSpeed)
	if !isDup2 {
		t.Errorf("Expected duplicate for same speed, got false")
	}
}

func TestIsTreadmillDataDuplicate_SpeedChanged(t *testing.T) {
	// Packet 1: speed=0x60 (0.96 km/h)
	data1 := []byte{0x84, 0x04, 0x60, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0xFF, 0xFF, 0xFF, 0x00, 0x00}
	// Packet 2: speed=0xA0 (1.60 km/h) - different speed
	data2 := []byte{0x84, 0x04, 0xA0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0xFF, 0xFF, 0xFF, 0x01, 0x00}

	lastSpeed := extractTreadmillDataSpeed(data1)

	// Should NOT be duplicate when speed changed
	isDup := isTreadmillDataDuplicate(data2, &lastSpeed)
	if isDup {
		t.Errorf("Expected false when speed changed, got true")
	}
}

func TestIsTreadmillDataDuplicate_ShortData(t *testing.T) {
	data := []byte{0x84, 0x04}
	lastSpeed := uint16(100)

	isDup := isTreadmillDataDuplicate(data, &lastSpeed)
	if isDup {
		t.Errorf("Expected false for short data, got true")
	}
}

func TestExtractTreadmillDataSpeed_ValidData(t *testing.T) {
	// Speed: 0x60 00 = 0x0060 = 96 (0.96 km/h)
	data := []byte{0x84, 0x04, 0x60, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0xFF, 0xFF, 0xFF, 0x00, 0x00}
	speed := extractTreadmillDataSpeed(data)
	expectedSpeed := uint16(0x60)
	if speed != expectedSpeed {
		t.Errorf("Expected speed %d, got %d", expectedSpeed, speed)
	}
}

func TestExtractTreadmillDataSpeed_LittleEndian(t *testing.T) {
	// Speed: 0xA0 00 = 0x00A0 = 160 (1.60 km/h) - little-endian
	data := []byte{0x84, 0x04, 0xA0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0xFF, 0xFF, 0xFF, 0x01, 0x00}
	speed := extractTreadmillDataSpeed(data)
	expectedSpeed := uint16(160)
	if speed != expectedSpeed {
		t.Errorf("Expected speed %d, got %d", expectedSpeed, speed)
	}
}

func TestExtractTreadmillDataSpeed_ShortData(t *testing.T) {
	data := []byte{0x84, 0x04}
	speed := extractTreadmillDataSpeed(data)
	if speed != 0 {
		t.Errorf("Expected 0 for short data, got %d", speed)
	}
}

func TestIsVendorDebugLog_ValidDebugMessage(t *testing.T) {
	// [504064319] (E) tsvp: recv fh error\r\n
	data := []byte{0x5b, 0x35, 0x30, 0x34, 0x30, 0x36, 0x34, 0x33, 0x31, 0x39, 0x5d, 0x20, 0x28, 0x45, 0x29, 0x20, 0x74, 0x73, 0x76, 0x70, 0x3a, 0x20, 0x72, 0x65, 0x63, 0x76, 0x20, 0x66, 0x68, 0x20, 0x65, 0x72, 0x72, 0x6f, 0x72, 0x0d, 0x0a}
	if !isVendorDebugLog(data) {
		t.Errorf("Expected true for valid debug message, got false")
	}
}

func TestIsVendorDebugLog_ValidInfoMessage(t *testing.T) {
	// [504072048] (D) api: sport event: 55\r\n
	data := []byte{0x5b, 0x35, 0x30, 0x34, 0x30, 0x37, 0x32, 0x30, 0x34, 0x38, 0x5d, 0x20, 0x28, 0x44, 0x29, 0x20, 0x61, 0x70, 0x69, 0x3a, 0x20, 0x73, 0x70, 0x6f, 0x72, 0x74, 0x20, 0x65, 0x76, 0x65, 0x6e, 0x74, 0x3a, 0x20, 0x35, 0x35, 0x0d, 0x0a}
	if !isVendorDebugLog(data) {
		t.Errorf("Expected true for valid info message, got false")
	}
}

func TestIsVendorDebugLog_NoStartBracket(t *testing.T) {
	// Missing [ at start
	data := []byte{0x58, 0x35, 0x30, 0x34, 0x30, 0x36, 0x34, 0x33, 0x31, 0x39, 0x5d, 0x0d, 0x0a}
	if isVendorDebugLog(data) {
		t.Errorf("Expected false when missing start bracket, got true")
	}
}

func TestIsVendorDebugLog_NoEndCRLF(t *testing.T) {
	// Missing \r\n at end
	data := []byte{0x5b, 0x35, 0x30, 0x34, 0x30, 0x36, 0x34, 0x33, 0x31, 0x39, 0x5d, 0x20, 0x45, 0x72, 0x72, 0x6f, 0x72, 0x00, 0x00}
	if isVendorDebugLog(data) {
		t.Errorf("Expected false when missing CRLF, got true")
	}
}

func TestIsVendorDebugLog_ShortData(t *testing.T) {
	data := []byte{0x5b, 0x0d}
	if isVendorDebugLog(data) {
		t.Errorf("Expected false for short data, got true")
	}
}

func TestIsVendorDebugLog_EmptyData(t *testing.T) {
	if isVendorDebugLog([]byte{}) {
		t.Errorf("Expected false for empty data, got true")
	}
}
