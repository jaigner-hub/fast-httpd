package config

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"
)

// Config holds all configuration for FastServer
type Config struct {
	Server struct {
		Listen    string
		ListenTLS string
		TLSCert   string
		TLSKey    string
		HTTP2     bool
	}
	Cache struct {
		Enabled      bool
		MaxSize      string
		Preload      bool
		LazyLoad     bool
		WatchChanges bool
	}
	Compression struct {
		Gzip      bool
		GzipLevel int
		Brotli    bool
		MinSize   int
	}
	Metrics struct {
		Enabled  bool
		Port     int
		Detailed bool
	}
}

// Default returns default configuration
func Default() *Config {
	c := &Config{}
	c.Server.Listen = ":8080"
	c.Server.HTTP2 = true
	c.Cache.Enabled = true
	c.Cache.MaxSize = "512MB"
	c.Cache.Preload = true
	c.Compression.Gzip = true
	c.Compression.GzipLevel = 6
	c.Metrics.Enabled = true
	c.Metrics.Port = 9090
	return c
}

// Load loads configuration from TOML file
func Load(path string) (*Config, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("failed to open config file: %w", err)
	}
	defer file.Close()

	cfg := Default()
	currentSection := ""

	scanner := bufio.NewScanner(file)
	lineNum := 0

	for scanner.Scan() {
		lineNum++
		line := strings.TrimSpace(scanner.Text())

		// Skip empty lines and comments
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		// Section header [section]
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			currentSection = strings.ToLower(strings.Trim(line, "[]"))
			continue
		}

		// Key = value
		parts := strings.SplitN(line, "=", 2)
		if len(parts) != 2 {
			return nil, fmt.Errorf("line %d: invalid syntax: %s", lineNum, line)
		}

		key := strings.TrimSpace(parts[0])
		value := strings.TrimSpace(parts[1])

		// Remove quotes from string values
		if (strings.HasPrefix(value, "\"") && strings.HasSuffix(value, "\"")) ||
			(strings.HasPrefix(value, "'") && strings.HasSuffix(value, "'")) {
			value = value[1 : len(value)-1]
		}

		if err := cfg.setValue(currentSection, key, value); err != nil {
			return nil, fmt.Errorf("line %d: %w", lineNum, err)
		}
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("failed to read config file: %w", err)
	}

	return cfg, nil
}

// setValue sets a configuration value based on section and key
func (c *Config) setValue(section, key, value string) error {
	key = strings.ToLower(key)

	switch section {
	case "server":
		switch key {
		case "listen":
			c.Server.Listen = value
		case "listen_tls", "listentls":
			c.Server.ListenTLS = value
		case "tls_cert", "tlscert":
			c.Server.TLSCert = value
		case "tls_key", "tlskey":
			c.Server.TLSKey = value
		case "http2":
			c.Server.HTTP2 = parseBool(value)
		default:
			return fmt.Errorf("unknown server key: %s", key)
		}

	case "cache":
		switch key {
		case "enabled":
			c.Cache.Enabled = parseBool(value)
		case "max_size", "maxsize":
			c.Cache.MaxSize = value
		case "preload":
			c.Cache.Preload = parseBool(value)
		case "lazy_load", "lazyload":
			c.Cache.LazyLoad = parseBool(value)
		case "watch_changes", "watchchanges":
			c.Cache.WatchChanges = parseBool(value)
		default:
			return fmt.Errorf("unknown cache key: %s", key)
		}

	case "compression":
		switch key {
		case "gzip":
			c.Compression.Gzip = parseBool(value)
		case "gzip_level", "gziplevel":
			level, err := strconv.Atoi(value)
			if err != nil {
				return fmt.Errorf("invalid gzip_level: %s", value)
			}
			c.Compression.GzipLevel = level
		case "brotli":
			c.Compression.Brotli = parseBool(value)
		case "min_size", "minsize":
			size, err := strconv.Atoi(value)
			if err != nil {
				return fmt.Errorf("invalid min_size: %s", value)
			}
			c.Compression.MinSize = size
		default:
			return fmt.Errorf("unknown compression key: %s", key)
		}

	case "metrics":
		switch key {
		case "enabled":
			c.Metrics.Enabled = parseBool(value)
		case "port":
			port, err := strconv.Atoi(value)
			if err != nil {
				return fmt.Errorf("invalid metrics port: %s", value)
			}
			c.Metrics.Port = port
		case "detailed":
			c.Metrics.Detailed = parseBool(value)
		default:
			return fmt.Errorf("unknown metrics key: %s", key)
		}

	case "":
		// Top-level keys (before any section) - ignore for now
		return nil

	default:
		return fmt.Errorf("unknown section: %s", section)
	}

	return nil
}

// parseBool parses a boolean value from string
func parseBool(s string) bool {
	s = strings.ToLower(s)
	return s == "true" || s == "1" || s == "yes" || s == "on"
}

// ParseSize parses a size string like "512MB" into bytes
func ParseSize(s string) (int64, error) {
	s = strings.TrimSpace(strings.ToUpper(s))
	if s == "" {
		return 0, fmt.Errorf("empty size string")
	}

	// Find where the number ends
	var numStr string
	var unit string
	for i, c := range s {
		if c >= '0' && c <= '9' || c == '.' {
			numStr = s[:i+1]
		} else {
			unit = s[i:]
			break
		}
	}
	if unit == "" && numStr == "" {
		numStr = s
	}

	num, err := strconv.ParseFloat(numStr, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid number: %s", numStr)
	}

	var multiplier float64 = 1
	switch strings.TrimSpace(unit) {
	case "", "B":
		multiplier = 1
	case "K", "KB":
		multiplier = 1024
	case "M", "MB":
		multiplier = 1024 * 1024
	case "G", "GB":
		multiplier = 1024 * 1024 * 1024
	case "T", "TB":
		multiplier = 1024 * 1024 * 1024 * 1024
	default:
		return 0, fmt.Errorf("unknown size unit: %s", unit)
	}

	return int64(num * multiplier), nil
}
