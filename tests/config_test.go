package tests

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/enum/fastserver/cmd/config"
)

func TestDefault(t *testing.T) {
	cfg := config.Default()

	if cfg.Server.Listen != ":8080" {
		t.Errorf("expected :8080, got %s", cfg.Server.Listen)
	}
	if !cfg.Server.HTTP2 {
		t.Error("expected HTTP2 to be true")
	}
	if !cfg.Cache.Enabled {
		t.Error("expected cache to be enabled")
	}
	if cfg.Cache.MaxSize != "512MB" {
		t.Errorf("expected 512MB, got %s", cfg.Cache.MaxSize)
	}
	if cfg.Compression.GzipLevel != 6 {
		t.Errorf("expected gzip level 6, got %d", cfg.Compression.GzipLevel)
	}
	if cfg.Metrics.Port != 9090 {
		t.Errorf("expected metrics port 9090, got %d", cfg.Metrics.Port)
	}
}

func TestLoadValidConfig(t *testing.T) {
	// Create temp config file
	content := `
[server]
listen = ":9000"
http2 = false

[cache]
enabled = true
max_size = "1GB"
preload = false

[compression]
gzip = true
gzip_level = 9

[metrics]
enabled = false
port = 8080
`
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.toml")
	if err := os.WriteFile(configPath, []byte(content), 0644); err != nil {
		t.Fatalf("failed to write temp config: %v", err)
	}

	cfg, err := config.Load(configPath)
	if err != nil {
		t.Fatalf("failed to load config: %v", err)
	}

	if cfg.Server.Listen != ":9000" {
		t.Errorf("expected :9000, got %s", cfg.Server.Listen)
	}
	if cfg.Server.HTTP2 {
		t.Error("expected HTTP2 to be false")
	}
	if cfg.Cache.MaxSize != "1GB" {
		t.Errorf("expected 1GB, got %s", cfg.Cache.MaxSize)
	}
	if cfg.Cache.Preload {
		t.Error("expected preload to be false")
	}
	if cfg.Compression.GzipLevel != 9 {
		t.Errorf("expected gzip level 9, got %d", cfg.Compression.GzipLevel)
	}
	if cfg.Metrics.Enabled {
		t.Error("expected metrics to be disabled")
	}
	if cfg.Metrics.Port != 8080 {
		t.Errorf("expected metrics port 8080, got %d", cfg.Metrics.Port)
	}
}

func TestLoadConfigWithComments(t *testing.T) {
	content := `
# This is a comment
[server]
listen = ":3000"  # inline comment not supported, but line comment is

# Another comment
[cache]
enabled = true
`
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.toml")
	if err := os.WriteFile(configPath, []byte(content), 0644); err != nil {
		t.Fatalf("failed to write temp config: %v", err)
	}

	cfg, err := config.Load(configPath)
	if err != nil {
		t.Fatalf("failed to load config: %v", err)
	}

	// Note: inline comments after values are included in value
	// This is a limitation of the simple parser
	if cfg.Server.Listen != ":3000  # inline comment not supported, but line comment is" {
		// If the parser strips inline comments, check for just the value
		if cfg.Server.Listen != ":3000" {
			t.Errorf("unexpected listen value: %s", cfg.Server.Listen)
		}
	}
}

func TestLoadConfigWithQuotes(t *testing.T) {
	content := `
[server]
listen = ":8080"
tls_cert = "/path/to/cert.pem"

[cache]
max_size = '256MB'
`
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.toml")
	if err := os.WriteFile(configPath, []byte(content), 0644); err != nil {
		t.Fatalf("failed to write temp config: %v", err)
	}

	cfg, err := config.Load(configPath)
	if err != nil {
		t.Fatalf("failed to load config: %v", err)
	}

	if cfg.Server.Listen != ":8080" {
		t.Errorf("expected :8080, got %s", cfg.Server.Listen)
	}
	if cfg.Server.TLSCert != "/path/to/cert.pem" {
		t.Errorf("expected /path/to/cert.pem, got %s", cfg.Server.TLSCert)
	}
	if cfg.Cache.MaxSize != "256MB" {
		t.Errorf("expected 256MB, got %s", cfg.Cache.MaxSize)
	}
}

func TestLoadConfigBooleans(t *testing.T) {
	content := `
[server]
http2 = true

[cache]
enabled = yes
preload = 1
lazy_load = on
watch_changes = false
`
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.toml")
	if err := os.WriteFile(configPath, []byte(content), 0644); err != nil {
		t.Fatalf("failed to write temp config: %v", err)
	}

	cfg, err := config.Load(configPath)
	if err != nil {
		t.Fatalf("failed to load config: %v", err)
	}

	if !cfg.Server.HTTP2 {
		t.Error("expected HTTP2 true")
	}
	if !cfg.Cache.Enabled {
		t.Error("expected enabled yes")
	}
	if !cfg.Cache.Preload {
		t.Error("expected preload 1")
	}
	if !cfg.Cache.LazyLoad {
		t.Error("expected lazy_load on")
	}
	if cfg.Cache.WatchChanges {
		t.Error("expected watch_changes false")
	}
}

func TestLoadMissingFile(t *testing.T) {
	_, err := config.Load("/nonexistent/path/config.toml")
	if err == nil {
		t.Error("expected error for missing file")
	}
}

func TestLoadInvalidSyntax(t *testing.T) {
	content := `
[server]
this is invalid
`
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.toml")
	if err := os.WriteFile(configPath, []byte(content), 0644); err != nil {
		t.Fatalf("failed to write temp config: %v", err)
	}

	_, err := config.Load(configPath)
	if err == nil {
		t.Error("expected error for invalid syntax")
	}
}

func TestLoadUnknownSection(t *testing.T) {
	content := `
[unknown_section]
key = "value"
`
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.toml")
	if err := os.WriteFile(configPath, []byte(content), 0644); err != nil {
		t.Fatalf("failed to write temp config: %v", err)
	}

	_, err := config.Load(configPath)
	if err == nil {
		t.Error("expected error for unknown section")
	}
}

func TestParseSize(t *testing.T) {
	tests := []struct {
		input    string
		expected int64
		hasError bool
	}{
		{"100", 100, false},
		{"100B", 100, false},
		{"1KB", 1024, false},
		{"1K", 1024, false},
		{"1MB", 1024 * 1024, false},
		{"1M", 1024 * 1024, false},
		{"512MB", 512 * 1024 * 1024, false},
		{"1GB", 1024 * 1024 * 1024, false},
		{"1G", 1024 * 1024 * 1024, false},
		{"1TB", 1024 * 1024 * 1024 * 1024, false},
		{"1.5GB", int64(1.5 * 1024 * 1024 * 1024), false},
		{"", 0, true},
		{"invalid", 0, true},
		{"100XB", 0, true},
	}

	for _, tc := range tests {
		result, err := config.ParseSize(tc.input)
		if tc.hasError {
			if err == nil {
				t.Errorf("ParseSize(%q) expected error, got %d", tc.input, result)
			}
		} else {
			if err != nil {
				t.Errorf("ParseSize(%q) unexpected error: %v", tc.input, err)
			}
			if result != tc.expected {
				t.Errorf("ParseSize(%q) = %d, expected %d", tc.input, result, tc.expected)
			}
		}
	}
}
