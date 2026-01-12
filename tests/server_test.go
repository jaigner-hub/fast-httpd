package tests

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/enum/fastserver/cmd/cache"
	"github.com/enum/fastserver/cmd/server"
)

func TestServeHTTP404(t *testing.T) {
	c := cache.New(1024 * 1024)
	s := server.New(c)

	req := httptest.NewRequest("GET", "/nonexistent", nil)
	w := httptest.NewRecorder()

	s.ServeHTTP(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("expected 404, got %d", w.Code)
	}
}

func TestServeHTTPFound(t *testing.T) {
	c := cache.New(1024 * 1024)
	entry := &cache.CacheEntry{
		Path:        "/index.html",
		Original:    []byte("<html>Hello</html>"),
		Size:        19,
		ETag:        "\"abc123\"",
		ContentType: "text/html",
	}
	c.Set("/index.html", entry)

	s := server.New(c)
	req := httptest.NewRequest("GET", "/index.html", nil)
	w := httptest.NewRecorder()

	s.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}

	body, _ := io.ReadAll(w.Body)
	if string(body) != "<html>Hello</html>" {
		t.Errorf("body mismatch: got %q", string(body))
	}

	// Check headers
	if w.Header().Get("Content-Type") != "text/html" {
		t.Errorf("Content-Type mismatch: got %q", w.Header().Get("Content-Type"))
	}

	if w.Header().Get("ETag") != "\"abc123\"" {
		t.Errorf("ETag header mismatch: got %q", w.Header().Get("ETag"))
	}
}

func TestServeHTTPRootRedirectsToIndex(t *testing.T) {
	c := cache.New(1024 * 1024)
	entry := &cache.CacheEntry{
		Path:        "/index.html",
		Original:    []byte("<html>Index</html>"),
		Size:        18,
		ETag:        "\"idx\"",
		ContentType: "text/html",
	}
	c.Set("/index.html", entry)

	s := server.New(c)
	req := httptest.NewRequest("GET", "/", nil)
	w := httptest.NewRecorder()

	s.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200 for root path, got %d", w.Code)
	}

	body, _ := io.ReadAll(w.Body)
	if string(body) != "<html>Index</html>" {
		t.Errorf("body mismatch: got %q", string(body))
	}
}

func TestServeHTTP304NotModified(t *testing.T) {
	c := cache.New(1024 * 1024)
	entry := &cache.CacheEntry{
		Path:        "/index.html",
		Original:    []byte("<html>Hello</html>"),
		Size:        19,
		ETag:        "\"abc123\"",
		ContentType: "text/html",
	}
	c.Set("/index.html", entry)

	s := server.New(c)
	req := httptest.NewRequest("GET", "/index.html", nil)
	req.Header.Set("If-None-Match", "\"abc123\"")
	w := httptest.NewRecorder()

	s.ServeHTTP(w, req)

	if w.Code != http.StatusNotModified {
		t.Errorf("expected 304, got %d", w.Code)
	}

	body, _ := io.ReadAll(w.Body)
	if len(body) != 0 {
		t.Errorf("expected empty body for 304, got %q", string(body))
	}
}

func TestMetricsIncrement(t *testing.T) {
	c := cache.New(1024 * 1024)
	s := server.New(c)

	initialCount := s.GetMetrics().RequestsTotal

	req := httptest.NewRequest("GET", "/test", nil)
	w := httptest.NewRecorder()

	s.ServeHTTP(w, req)

	finalCount := s.GetMetrics().RequestsTotal
	if finalCount != initialCount+1 {
		t.Errorf("metrics not incremented: %d -> %d", initialCount, finalCount)
	}
}

func TestCacheHitMissMetrics(t *testing.T) {
	c := cache.New(1024 * 1024)
	entry := &cache.CacheEntry{
		Path:        "/exists.html",
		Original:    []byte("content"),
		ETag:        "\"x\"",
		ContentType: "text/html",
	}
	c.Set("/exists.html", entry)

	s := server.New(c)

	// Request existing file - should be a hit
	req1 := httptest.NewRequest("GET", "/exists.html", nil)
	w1 := httptest.NewRecorder()
	s.ServeHTTP(w1, req1)

	metrics := s.GetMetrics()
	if metrics.CacheHits != 1 {
		t.Errorf("expected 1 cache hit, got %d", metrics.CacheHits)
	}

	// Request non-existing file - should be a miss
	req2 := httptest.NewRequest("GET", "/notexists.html", nil)
	w2 := httptest.NewRecorder()
	s.ServeHTTP(w2, req2)

	metrics = s.GetMetrics()
	if metrics.CacheMisses != 1 {
		t.Errorf("expected 1 cache miss, got %d", metrics.CacheMisses)
	}
}

func TestGzipContent(t *testing.T) {
	c := cache.New(1024 * 1024)
	entry := &cache.CacheEntry{
		Path:        "/test.html",
		Original:    []byte("<html>Hello World with some content to compress</html>"),
		Gzipped:     []byte{0x1f, 0x8b, 0x08, 0x00}, // Mock gzip header
		Size:        54,
		ETag:        "\"gzip\"",
		ContentType: "text/html",
	}
	c.Set("/test.html", entry)

	s := server.New(c)
	req := httptest.NewRequest("GET", "/test.html", nil)
	req.Header.Set("Accept-Encoding", "gzip, deflate")
	w := httptest.NewRecorder()

	s.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}

	if w.Header().Get("Content-Encoding") != "gzip" {
		t.Errorf("expected gzip encoding, got %q", w.Header().Get("Content-Encoding"))
	}
}
