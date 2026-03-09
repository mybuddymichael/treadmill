package main

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"strings"
)

const (
	defaultDotEnvPath   = ".env"
	treadmillAddressEnv = "TREADMILL_ADDRESS"
)

type config struct {
	TreadmillAddress string
}

func loadConfig() (config, error) {
	return loadConfigFromPath(defaultDotEnvPath)
}

func loadConfigFromPath(path string) (config, error) {
	values, err := readDotEnv(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return config{}, err
	}

	address := strings.TrimSpace(os.Getenv(treadmillAddressEnv))
	if address == "" {
		address = values[treadmillAddressEnv]
	}
	if address == "" {
		return config{}, fmt.Errorf("%s is required", treadmillAddressEnv)
	}

	return config{TreadmillAddress: address}, nil
}

func readDotEnv(path string) (map[string]string, error) {
	//nolint:gosec // path is limited to a local config file chosen by the process/tests.
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() {
		_ = file.Close()
	}()

	values := make(map[string]string)
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")

		key, value, ok := strings.Cut(line, "=")
		if !ok {
			return nil, fmt.Errorf("invalid .env line: %q", line)
		}
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		if len(value) >= 2 {
			if (value[0] == '"' && value[len(value)-1] == '"') || (value[0] == '\'' && value[len(value)-1] == '\'') {
				value = value[1 : len(value)-1]
			}
		}
		values[key] = value
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}

	return values, nil
}
