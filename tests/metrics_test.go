package tests

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/enum/fastserver/cmd/metrics"
)

func TestMetricsNew(t *testing.T) {
	mc := metrics.New()
	if mc == nil {
		t.Fatal("metrics.New() returned nil")
	}
}

func TestMetricsRecordRequest(t *testing.T) {
	mc := metrics.New()

	// Record a cache hit
	mc.RecordRequest(100_000, true, false, 1024) // 100us, cache hit, not 304, 1KB

	// Record a cache miss
	mc.RecordRequest(500_000, false, false, 0) // 500us, cache miss

	// Record a 304
	mc.RecordRequest(50_000, true, true, 0) // 50us, cache hit, 304
}

func TestMetricsHandler(t *testing.T) {
	mc := metrics.New()

	// Record some requests
	mc.RecordRequest(100_000, true, false, 1024)
	mc.RecordRequest(500_000, false, false, 0)
	mc.RecordRequest(50_000, true, true, 0)
	mc.UpdateCacheStats(10, 1024*1024, 512*1024*1024)

	// Create test request
	req := httptest.NewRequest("GET", "/metrics", nil)
	w := httptest.NewRecorder()

	// Call handler
	mc.Handler().ServeHTTP(w, req)

	// Check response
	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}

	body, _ := io.ReadAll(w.Body)
	bodyStr := string(body)

	// Verify content type
	contentType := w.Header().Get("Content-Type")
	if !strings.Contains(contentType, "text/plain") {
		t.Errorf("expected text/plain content type, got %s", contentType)
	}

	// Verify metrics are present
	expectedMetrics := []string{
		"fastserver_uptime_seconds",
		"fastserver_requests_total 3",
		"fastserver_cache_hits_total 2",
		"fastserver_cache_misses_total 1",
		"fastserver_not_modified_total 1",
		"fastserver_bytes_served_total 1024",
		"fastserver_request_duration_seconds",
		"fastserver_cache_entries 10",
		"fastserver_cache_bytes 1048576",
		"fastserver_cache_hit_ratio",
	}

	for _, expected := range expectedMetrics {
		if !strings.Contains(bodyStr, expected) {
			t.Errorf("expected metric %q not found in output", expected)
		}
	}
}

func TestMetricsLatencyBuckets(t *testing.T) {
	mc := metrics.New()

	// Test different latency buckets
	testCases := []struct {
		latencyNs int64
		desc      string
	}{
		{50_000, "50us - bucket 0"},
		{200_000, "200us - bucket 1"},
		{800_000, "800us - bucket 2"},
		{3_000_000, "3ms - bucket 3"},
		{8_000_000, "8ms - bucket 4"},
		{30_000_000, "30ms - bucket 5"},
		{80_000_000, "80ms - bucket 6"},
		{200_000_000, "200ms - bucket 7"},
	}

	for _, tc := range testCases {
		mc.RecordRequest(tc.latencyNs, true, false, 100)
	}

	// Verify buckets in histogram output
	req := httptest.NewRequest("GET", "/metrics", nil)
	w := httptest.NewRecorder()
	mc.Handler().ServeHTTP(w, req)

	body, _ := io.ReadAll(w.Body)
	bodyStr := string(body)

	// Check histogram output exists
	if !strings.Contains(bodyStr, "fastserver_request_duration_seconds_bucket") {
		t.Error("histogram buckets not found in output")
	}

	// Verify count matches
	if !strings.Contains(bodyStr, "fastserver_request_duration_seconds_count 8") {
		t.Error("expected 8 requests in histogram count")
	}
}

func TestMetricsUpdateCacheStats(t *testing.T) {
	mc := metrics.New()

	mc.UpdateCacheStats(100, 50*1024*1024, 512*1024*1024)

	req := httptest.NewRequest("GET", "/metrics", nil)
	w := httptest.NewRecorder()
	mc.Handler().ServeHTTP(w, req)

	body, _ := io.ReadAll(w.Body)
	bodyStr := string(body)

	if !strings.Contains(bodyStr, "fastserver_cache_entries 100") {
		t.Error("cache entries not updated correctly")
	}

	if !strings.Contains(bodyStr, "fastserver_cache_bytes 52428800") {
		t.Error("cache bytes not updated correctly")
	}
}

func TestHealthEndpoint(t *testing.T) {
	mc := metrics.New()

	// Create a test server
	mux := http.NewServeMux()
	mux.Handle("/metrics", mc.Handler())
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("OK\n"))
	})

	req := httptest.NewRequest("GET", "/health", nil)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("expected 200, got %d", w.Code)
	}

	body, _ := io.ReadAll(w.Body)
	if string(body) != "OK\n" {
		t.Errorf("expected 'OK\\n', got %q", string(body))
	}
}

func BenchmarkMetricsRecordRequest(b *testing.B) {
	mc := metrics.New()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		mc.RecordRequest(100_000, true, false, 1024)
	}
}

func BenchmarkMetricsHandler(b *testing.B) {
	mc := metrics.New()
	mc.RecordRequest(100_000, true, false, 1024)
	mc.UpdateCacheStats(100, 50*1024*1024, 512*1024*1024)

	req := httptest.NewRequest("GET", "/metrics", nil)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		w := httptest.NewRecorder()
		mc.Handler().ServeHTTP(w, req)
	}
}
