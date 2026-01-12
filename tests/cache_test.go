package tests

import (
	"testing"

	"github.com/enum/fastserver/cmd/cache"
)

func TestCacheBasic(t *testing.T) {
	c := cache.New(1024 * 1024)

	entry := &cache.CacheEntry{
		Path:        "/test.html",
		Original:    []byte("hello"),
		Size:        5,
		ETag:        "\"test\"",
		ContentType: "text/html",
	}

	err := c.Set("/test.html", entry)
	if err != nil {
		t.Fatalf("Set failed: %v", err)
	}

	retrieved, ok := c.Get("/test.html")
	if !ok {
		t.Fatal("expected cache hit")
	}

	if retrieved.ETag != "\"test\"" {
		t.Errorf("ETag mismatch: got %q, want %q", retrieved.ETag, "\"test\"")
	}

	if string(retrieved.Original) != "hello" {
		t.Errorf("content mismatch: got %q, want %q", string(retrieved.Original), "hello")
	}
}

func TestCacheMiss(t *testing.T) {
	c := cache.New(1024 * 1024)
	_, ok := c.Get("/nonexistent")
	if ok {
		t.Fatal("expected cache miss")
	}
}

func TestCacheFull(t *testing.T) {
	c := cache.New(100) // Only 100 bytes

	entry := &cache.CacheEntry{
		Path:     "/large.bin",
		Original: make([]byte, 200),
		Size:     200,
	}

	err := c.Set("/large.bin", entry)
	if err == nil {
		t.Fatal("expected error when cache full")
	}
}

func TestETagGeneration(t *testing.T) {
	content := []byte("test content")
	etag := cache.GenerateETag(content)

	if etag == "" {
		t.Fatal("ETag should not be empty")
	}

	if etag[0] != '"' || etag[len(etag)-1] != '"' {
		t.Fatal("ETag should be quoted")
	}

	// Same content should produce same ETag
	etag2 := cache.GenerateETag(content)
	if etag != etag2 {
		t.Fatal("same content should produce same ETag")
	}

	// Different content should produce different ETag
	etag3 := cache.GenerateETag([]byte("different"))
	if etag == etag3 {
		t.Fatal("different content should produce different ETag")
	}
}

func TestGuessContentType(t *testing.T) {
	tests := []struct {
		path     string
		expected string
	}{
		{"/index.html", "text/html"},
		{"/style.css", "text/css"},
		{"/app.js", "application/javascript"},
		{"/data.json", "application/json"},
		{"/unknown", "application/octet-stream"},
	}

	for _, tt := range tests {
		got := cache.GuessContentType(tt.path)
		// Check for partial match since content types may include charset
		if got != tt.expected && !contains(got, tt.expected) {
			t.Errorf("GuessContentType(%q) = %q, want %q", tt.path, got, tt.expected)
		}
	}
}

func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || s[:len(substr)] == substr)
}

func TestCacheSize(t *testing.T) {
	c := cache.New(1024 * 1024)

	if c.Size() != 0 {
		t.Errorf("new cache should have 0 entries, got %d", c.Size())
	}

	entry := &cache.CacheEntry{
		Path:     "/test.html",
		Original: []byte("hello"),
	}
	c.Set("/test.html", entry)

	if c.Size() != 1 {
		t.Errorf("cache should have 1 entry, got %d", c.Size())
	}
}

func TestCacheUsed(t *testing.T) {
	c := cache.New(1024 * 1024)

	if c.Used() != 0 {
		t.Errorf("new cache should have 0 bytes used, got %d", c.Used())
	}

	content := []byte("hello world")
	entry := &cache.CacheEntry{
		Path:     "/test.html",
		Original: content,
	}
	c.Set("/test.html", entry)

	if c.Used() != int64(len(content)) {
		t.Errorf("cache should have %d bytes used, got %d", len(content), c.Used())
	}
}
