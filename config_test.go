package main

import (
	"os"
	"path/filepath"
	"testing"
)

const testTreadmillAddress = "12345678-1234-1234-1234-1234567890AB"

func TestLoadConfigFromPath_LoadsDotEnvValue(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(path, []byte("TREADMILL_ADDRESS="+testTreadmillAddress+"\n"), 0o600); err != nil {
		t.Fatalf("write .env: %v", err)
	}

	cfg, err := loadConfigFromPath(path)
	if err != nil {
		t.Fatalf("loadConfigFromPath returned error: %v", err)
	}
	if cfg.TreadmillAddress != testTreadmillAddress {
		t.Fatalf("TreadmillAddress = %q, want %q", cfg.TreadmillAddress, testTreadmillAddress)
	}
}

func TestLoadConfigFromPath_EnvOverridesDotEnv(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(path, []byte("TREADMILL_ADDRESS=00000000-0000-0000-0000-000000000000\n"), 0o600); err != nil {
		t.Fatalf("write .env: %v", err)
	}
	t.Setenv("TREADMILL_ADDRESS", testTreadmillAddress)

	cfg, err := loadConfigFromPath(path)
	if err != nil {
		t.Fatalf("loadConfigFromPath returned error: %v", err)
	}
	if cfg.TreadmillAddress != testTreadmillAddress {
		t.Fatalf("TreadmillAddress = %q, want %q", cfg.TreadmillAddress, testTreadmillAddress)
	}
}

func TestLoadConfigFromPath_MissingAddressReturnsError(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(path, []byte("OTHER_KEY=value\n"), 0o600); err != nil {
		t.Fatalf("write .env: %v", err)
	}

	_, err := loadConfigFromPath(path)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
}
