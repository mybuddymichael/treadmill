package main

import (
	"math"
	"testing"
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
