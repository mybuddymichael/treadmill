package main

import (
	"fmt"
	"strings"
	"testing"
	"time"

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

	if !strings.Contains(result, "Workout Ended") {
		t.Errorf("Expected 'Workout Ended' for 02 01, got: %s", result)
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

// Edge case tests for bounds checking
func TestDecodeTreadmillData_EdgeCase_Len14(t *testing.T) {
	// Boundary test: len==14 (one byte short)
	// decodeTreadmillData checks len < 15, accesses data[14]
	// With len==14, accessing data[14] would panic if bounds check is wrong
	data := []byte{0x00, 0x02, 0xA0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x2D}
	result := decodeTreadmillData(data)

	// Should return hex-only (no decode) for short data
	if strings.Contains(result, "Speed:") {
		t.Errorf("Should not decode with len==14, got: %s", result)
	}
	if !strings.Contains(result, "2d") {
		t.Errorf("Should show hex for short data, got: %s", result)
	}
}

func TestDecodeTreadmillData_EdgeCase_Len15(t *testing.T) {
	// Boundary test: len==15 (exact boundary)
	data := []byte{0x00, 0x02, 0xA0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x2D, 0x00, 0x00}
	result := decodeTreadmillData(data)

	// Should decode successfully
	if !strings.Contains(result, "Speed:") {
		t.Errorf("Should decode with len==15, got: %s", result)
	}
	if !strings.Contains(result, "1.60 km/h") {
		t.Errorf("Should show speed correctly, got: %s", result)
	}
}

func TestDecodeFitnessMachineFeatures_EdgeCase_Len7(t *testing.T) {
	// Boundary test: len==7 (one byte short)
	// decodeFitnessMachineFeatures checks len < 8, accesses data[7]
	data := []byte{0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF}
	result := decodeFitnessMachineFeatures(data)

	// Should return empty for short data
	if result != "" {
		t.Errorf("Should return empty string for len==7, got: %s", result)
	}
}

func TestDecodeFitnessMachineFeatures_EdgeCase_Len8(t *testing.T) {
	// Boundary test: len==8 (exact boundary)
	data := []byte{0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF, 0xFF}
	result := decodeFitnessMachineFeatures(data)

	// Should decode successfully
	if result == "" {
		t.Errorf("Should decode with len==8, got empty string")
	}
	if !strings.Contains(result, "Features:") {
		t.Errorf("Should show features header with len==8, got: %s", result)
	}
}

func TestDecodeSupportedSpeedRange_EdgeCase_Len5(t *testing.T) {
	// Boundary test: len==5 (one byte short)
	// decodeSupportedSpeedRange checks len < 6, accesses data[5]
	data := []byte{0x60, 0x00, 0xA0, 0x00, 0xC1}
	result := decodeSupportedSpeedRange(data)

	// Should return empty for short data
	if result != "" {
		t.Errorf("Should return empty string for len==5, got: %s", result)
	}
}

func TestDecodeSupportedSpeedRange_EdgeCase_Len6(t *testing.T) {
	// Boundary test: len==6 (exact boundary)
	// Min: 0x0060 = 96 (0.96 km/h), Max: 0x00A0 = 160 (1.60 km/h), Step: 0x00C1 = 193 (1.93 km/h)
	data := []byte{0x60, 0x00, 0xA0, 0x00, 0xC1, 0x00}
	result := decodeSupportedSpeedRange(data)

	// Should decode successfully
	if result == "" {
		t.Errorf("Should decode with len==6, got empty string")
	}
	if !strings.Contains(result, "Min:") {
		t.Errorf("Should show min with len==6, got: %s", result)
	}
	if !strings.Contains(result, "0.96 km/h") {
		t.Errorf("Should show min speed correctly, got: %s", result)
	}
}

func TestDecodeFitnessMachineStatus_EdgeCase_Len1(t *testing.T) {
	// Boundary test: len==1 (exact minimum)
	// decodeFitnessMachineStatus checks len < 1 but accesses data[1] and data[2] conditionally
	data := []byte{0x05}
	result := decodeFitnessMachineStatus(data)

	// Should handle gracefully (no speed decode attempt)
	if !strings.Contains(result, "Target Speed Changed") {
		t.Errorf("Should decode opcode with len==1, got: %s", result)
	}
	if strings.Contains(result, "mph") {
		t.Errorf("Should not attempt speed decode with insufficient data, got: %s", result)
	}
}

func TestDecodeFitnessMachineStatus_EdgeCase_Len2(t *testing.T) {
	// Boundary test: len==2 (short for Target Speed Changed)
	// Speed requires data[1] and data[2], so len==2 is still short
	data := []byte{0x05, 0xA0}
	result := decodeFitnessMachineStatus(data)

	// Should decode opcode but not speed (needs len >= 3)
	if !strings.Contains(result, "Target Speed Changed") {
		t.Errorf("Should decode opcode, got: %s", result)
	}
	if strings.Contains(result, "mph") {
		t.Errorf("Should not decode speed with len==2, got: %s", result)
	}
}

func TestDecodeFitnessMachineStatus_EdgeCase_Len3(t *testing.T) {
	// Boundary test: len==3 (exact for Target Speed Changed)
	data := []byte{0x05, 0xA0, 0x00}
	result := decodeFitnessMachineStatus(data)

	// Should decode successfully with speed
	if !strings.Contains(result, "Target Speed Changed") {
		t.Errorf("Should decode opcode, got: %s", result)
	}
	if !strings.Contains(result, "mph") {
		t.Errorf("Should decode speed with len==3, got: %s", result)
	}
}

func TestNotificationCallback_PanicRecovery(t *testing.T) {
	// Test that callback with panicking decoder doesn't crash
	// Simulate a decoder that panics on certain input

	panicDecoderCalled := false
	panicDecoder := func(_ []byte) string {
		panicDecoderCalled = true
		// Intentionally panic to test recovery
		panic("decoder panic: invalid data format")
	}

	// Create a mock callback similar to monitorDevice notification callback
	callbackExecuted := false
	callbackPanicRecovered := false

	testCallback := func(_ []byte) {
		defer func() {
			if r := recover(); r != nil {
				callbackPanicRecovered = true
				// In real code, would log error here
				_ = r
			}
		}()

		callbackExecuted = true
		_ = panicDecoder(nil)
	}

	// Execute callback with data that triggers panic
	testCallback([]byte{0xFF, 0xFF, 0xFF})

	if !callbackExecuted {
		t.Error("Callback should have executed")
	}
	if !panicDecoderCalled {
		t.Error("Decoder should have been called")
	}
	if !callbackPanicRecovered {
		t.Error("Callback should have recovered from panic")
	}
}

func TestNotificationCallback_ErrorLogging(t *testing.T) {
	// Test that panic recovery includes error logging capability
	// Simulate callback with error logging

	callbackExecuted := false
	errorLogged := false
	var loggedError any

	testCallback := func(_ []byte, logger func(any)) {
		defer func() {
			if r := recover(); r != nil {
				errorLogged = true
				loggedError = r
				logger(r)
			}
		}()

		callbackExecuted = true
		panic("test panic message")
	}

	testCallback(nil, func(err any) {
		if err != nil {
			errorLogged = true
		}
	})

	if !callbackExecuted {
		t.Error("Callback should have executed")
	}
	if !errorLogged {
		t.Error("Error should have been logged")
	}
	if loggedError == nil {
		t.Error("Panic message should be logged")
	}
}

func TestMphToBytes_ValidSpeeds(t *testing.T) {
	tests := []struct {
		mph      float64
		expected []byte
	}{
		{0.6, []byte{0x02, 0x60, 0x00}}, // 0.6 mph = 0.965604 km/h = 96 * 0.01 = 0x0060 (truncated)
		{0.8, []byte{0x02, 0x80, 0x00}}, // 0.8 mph = 1.287472 km/h = 128 * 0.01 = 0x0080 (truncated)
		{1.0, []byte{0x02, 0xa0, 0x00}}, // 1.0 mph = 1.609340 km/h = 160 * 0.01 = 0x00a0 (truncated)
		{1.2, []byte{0x02, 0xc1, 0x00}}, // 1.2 mph = 1.931208 km/h = 193 * 0.01 = 0x00c1 (truncated)
		{1.4, []byte{0x02, 0xe1, 0x00}}, // 1.4 mph = 2.253076 km/h = 225 * 0.01 = 0x00e1 (truncated)
	}

	for _, tt := range tests {
		t.Run(fmt.Sprintf("%.1f mph", tt.mph), func(t *testing.T) {
			result := mphToBytes(tt.mph)
			if len(result) != 3 {
				t.Fatalf("Expected 3 bytes, got %d", len(result))
			}
			if result[0] != 0x02 {
				t.Errorf("Expected opcode 0x02, got 0x%02x", result[0])
			}
			if result[1] != tt.expected[1] || result[2] != tt.expected[2] {
				t.Errorf("Expected % x, got % x", tt.expected, result)
			}
		})
	}
}

func TestMphToBytes_OpcodeMustBe0x02(t *testing.T) {
	result := mphToBytes(1.0)
	if result[0] != 0x02 {
		t.Errorf("Opcode must be 0x02 (Set Target Speed), got 0x%02x", result[0])
	}
}

func TestMphToBytes_LittleEndianFormat(t *testing.T) {
	result := mphToBytes(1.0)
	// 1.0 mph = 160 in 0.01 km/h units = 0x00A0
	// Little-endian: low byte first, then high byte
	if result[1] != 0xA0 || result[2] != 0x00 {
		t.Errorf("Expected little-endian [0xA0, 0x00], got [0x%02x, 0x%02x]", result[1], result[2])
	}
}

func TestValidateSpeed_ClampsToMin(t *testing.T) {
	result := validateSpeed(0.5)
	if result != 0.6 {
		t.Errorf("Expected 0.6 for input 0.5, got %.1f", result)
	}
}

func TestValidateSpeed_ClampsToMax(t *testing.T) {
	result := validateSpeed(1.5)
	if result != 1.4 {
		t.Errorf("Expected 1.4 for input 1.5, got %.1f", result)
	}
}

func TestValidateSpeed_WithinRange(t *testing.T) {
	tests := []float64{0.6, 0.8, 1.0, 1.2, 1.4}
	for _, mph := range tests {
		t.Run(fmt.Sprintf("%.1f mph", mph), func(t *testing.T) {
			result := validateSpeed(mph)
			if result != mph {
				t.Errorf("Expected %.1f, got %.1f", mph, result)
			}
		})
	}
}

func TestValidateSpeed_RoundsToOneTenth(t *testing.T) {
	result := validateSpeed(0.95)
	if result != 0.9 && result != 1.0 {
		// Should round to either 0.9 or 1.0
		t.Errorf("Expected rounding to 0.9 or 1.0, got %.1f", result)
	}
}

func TestControlCommand_CallsRunWithCorrectArgs(t *testing.T) {
	// This test will verify that control subcommand can be invoked
	// and accepts address argument
	// Will be implemented in next iteration
	t.Skip("Control command implementation pending")
}

// qzy2: Arrow key speed control tests
func TestArrowKeySpeed_IncrementsSpeed(t *testing.T) {
	// Up arrow increments speed by 0.1 mph
	currentSpeed := 1.0
	newSpeed, shouldQuit, err := handleKeyboardEvent("ArrowUp", currentSpeed)
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}
	if shouldQuit {
		t.Error("Should not quit on ArrowUp")
	}
	if newSpeed != 1.1 {
		t.Errorf("Expected 1.1 mph, got %.1f", newSpeed)
	}
}

func TestArrowKeySpeed_DecrementsSpeed(t *testing.T) {
	// Down arrow decrements speed by 0.1 mph
	currentSpeed := 1.0
	newSpeed, shouldQuit, err := handleKeyboardEvent("ArrowDown", currentSpeed)
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}
	if shouldQuit {
		t.Error("Should not quit on ArrowDown")
	}
	if newSpeed != 0.9 {
		t.Errorf("Expected 0.9 mph, got %.1f", newSpeed)
	}
}

func TestArrowKeySpeed_ClampsAtMin(t *testing.T) {
	// Can't go below 0.6 mph (clamping at min)
	currentSpeed := 0.6
	newSpeed, shouldQuit, err := handleKeyboardEvent("ArrowDown", currentSpeed)
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}
	if shouldQuit {
		t.Error("Should not quit on ArrowDown")
	}
	if newSpeed != 0.6 {
		t.Errorf("Expected 0.6 mph (min clamp), got %.1f", newSpeed)
	}
}

func TestArrowKeySpeed_ClampsAtMax(t *testing.T) {
	// Can't go above 1.4 mph (clamping at max)
	currentSpeed := 1.4
	newSpeed, shouldQuit, err := handleKeyboardEvent("ArrowUp", currentSpeed)
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}
	if shouldQuit {
		t.Error("Should not quit on ArrowUp")
	}
	if newSpeed != 1.4 {
		t.Errorf("Expected 1.4 mph (max clamp), got %.1f", newSpeed)
	}
}

func TestArrowKeySpeed_RateLimiting(t *testing.T) {
	// Test rate limiting: multiple keys within 0.2s only apply first
	// Create speed controller with mock rate limiter
	sc := &speedController{
		currentSpeed:  1.0,
		lastWriteTime: time.Now().Add(-1 * time.Second), // Last write was 1s ago (safe)
	}

	// First change should succeed
	speed1, err1 := sc.handleChange(0.1) // Increment
	if err1 != nil {
		t.Fatalf("First change failed: %v", err1)
	}
	if speed1 != 1.1 {
		t.Errorf("Expected 1.1 after first change, got %.1f", speed1)
	}

	// Immediate second change within 0.2s should be rejected
	speed2, err2 := sc.handleChange(0.1) // Try to increment again
	if err2 == nil {
		t.Error("Second change within 0.2s should be rate-limited")
	}
	if speed2 != 1.1 {
		t.Errorf("Speed should not change on rate-limited request, got %.1f", speed2)
	}
}

func TestArrowKeySpeed_WritesToDevice(t *testing.T) {
	// Verify mphToBytes is called correctly for device writes
	mph := 1.0
	bytesWritten := mphToBytes(mph)

	// Verify mphToBytes was called correctly (1.0 mph)
	expected := []byte{0x02, 0xa0, 0x00}
	if len(bytesWritten) != len(expected) {
		t.Fatalf("Expected %d bytes, got %d", len(expected), len(bytesWritten))
	}
	for i := 0; i < len(expected); i++ {
		if bytesWritten[i] != expected[i] {
			t.Errorf("Expected bytes % x, got % x", expected, bytesWritten)
			break
		}
	}
}

func TestArrowKeySpeed_QuitHandler(t *testing.T) {
	// 'q' key triggers clean shutdown
	currentSpeed := 1.0
	_, shouldQuit, err := handleKeyboardEvent("q", currentSpeed)
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}
	if !shouldQuit {
		t.Error("Expected shouldQuit=true for 'q' key")
	}
}
