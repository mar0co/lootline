// Package config reads service settings from environment variables.
//
// In Docker every value comes from docker-compose.yml. For local development
// LoadDotEnv lets the services read the same .env file that compose uses, so
// there is one place to keep settings and secrets.
package config

import (
	"bufio"
	"os"
	"strconv"
	"strings"
	"time"
)

// String returns the environment variable key, or fallback when it is unset or empty.
func String(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

// Int returns the environment variable key parsed as an int, or fallback.
func Int(key string, fallback int) int {
	if v, err := strconv.Atoi(os.Getenv(key)); err == nil {
		return v
	}
	return fallback
}

// Duration returns the environment variable key parsed as a duration ("300ms", "2s"), or fallback.
func Duration(key string, fallback time.Duration) time.Duration {
	if v, err := time.ParseDuration(os.Getenv(key)); err == nil {
		return v
	}
	return fallback
}

// LoadDotEnv reads KEY=VALUE lines from the first file in paths that exists and
// sets them as environment variables. Variables that are already set win, so
// real environment (Docker, CI) always overrides the file. Missing files are fine.
func LoadDotEnv(paths ...string) {
	for _, path := range paths {
		f, err := os.Open(path)
		if err != nil {
			continue
		}
		defer f.Close()
		scanner := bufio.NewScanner(f)
		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			key, value, ok := strings.Cut(line, "=")
			if !ok {
				continue
			}
			key = strings.TrimSpace(key)
			value = strings.Trim(strings.TrimSpace(value), `"'`)
			if _, exists := os.LookupEnv(key); !exists {
				os.Setenv(key, value)
			}
		}
		return
	}
}
