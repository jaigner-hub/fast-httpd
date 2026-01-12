package metrics

import (
	"fmt"
	"net/http"
	"sync/atomic"
	"time"
)

// Collector holds all metrics for the server
type Collector struct {
	// Request metrics
	RequestsTotal   int64
	RequestsActive  int64
	CacheHits       int64
	CacheMisses     int64
	NotModified     int64
	BytesServed     int64

	// Latency tracking (simple histogram buckets in nanoseconds)
	LatencySum      int64
	LatencyCount    int64
	LatencyBuckets  [8]int64 // <100us, <500us, <1ms, <5ms, <10ms, <50ms, <100ms, >100ms

	// Cache metrics
	CacheEntries    int64
	CacheBytes      int64
	CacheMaxBytes   int64

	// Server info
	StartTime       time.Time
}

// New creates a new metrics collector
func New() *Collector {
	return &Collector{
		StartTime: time.Now(),
	}
}

// RecordRequest records a request with its latency
func (c *Collector) RecordRequest(latencyNs int64, cacheHit bool, notModified bool, bytesServed int64) {
	atomic.AddInt64(&c.RequestsTotal, 1)
	atomic.AddInt64(&c.LatencySum, latencyNs)
	atomic.AddInt64(&c.LatencyCount, 1)
	atomic.AddInt64(&c.BytesServed, bytesServed)

	if cacheHit {
		atomic.AddInt64(&c.CacheHits, 1)
	} else {
		atomic.AddInt64(&c.CacheMisses, 1)
	}

	if notModified {
		atomic.AddInt64(&c.NotModified, 1)
	}

	// Record in histogram bucket
	bucket := latencyToBucket(latencyNs)
	atomic.AddInt64(&c.LatencyBuckets[bucket], 1)
}

// latencyToBucket converts latency to histogram bucket index
func latencyToBucket(ns int64) int {
	switch {
	case ns < 100_000:      // <100us
		return 0
	case ns < 500_000:      // <500us
		return 1
	case ns < 1_000_000:    // <1ms
		return 2
	case ns < 5_000_000:    // <5ms
		return 3
	case ns < 10_000_000:   // <10ms
		return 4
	case ns < 50_000_000:   // <50ms
		return 5
	case ns < 100_000_000:  // <100ms
		return 6
	default:                // >100ms
		return 7
	}
}

// UpdateCacheStats updates cache-related metrics
func (c *Collector) UpdateCacheStats(entries int64, bytesUsed int64, maxBytes int64) {
	atomic.StoreInt64(&c.CacheEntries, entries)
	atomic.StoreInt64(&c.CacheBytes, bytesUsed)
	atomic.StoreInt64(&c.CacheMaxBytes, maxBytes)
}

// Handler returns an HTTP handler for the /metrics endpoint
func (c *Collector) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")

		// Server info
		uptime := time.Since(c.StartTime).Seconds()
		fmt.Fprintf(w, "# HELP fastserver_uptime_seconds Time since server started\n")
		fmt.Fprintf(w, "# TYPE fastserver_uptime_seconds gauge\n")
		fmt.Fprintf(w, "fastserver_uptime_seconds %.3f\n\n", uptime)

		// Request counters
		fmt.Fprintf(w, "# HELP fastserver_requests_total Total number of HTTP requests\n")
		fmt.Fprintf(w, "# TYPE fastserver_requests_total counter\n")
		fmt.Fprintf(w, "fastserver_requests_total %d\n\n", atomic.LoadInt64(&c.RequestsTotal))

		// Cache hit/miss
		fmt.Fprintf(w, "# HELP fastserver_cache_hits_total Total number of cache hits\n")
		fmt.Fprintf(w, "# TYPE fastserver_cache_hits_total counter\n")
		fmt.Fprintf(w, "fastserver_cache_hits_total %d\n\n", atomic.LoadInt64(&c.CacheHits))

		fmt.Fprintf(w, "# HELP fastserver_cache_misses_total Total number of cache misses\n")
		fmt.Fprintf(w, "# TYPE fastserver_cache_misses_total counter\n")
		fmt.Fprintf(w, "fastserver_cache_misses_total %d\n\n", atomic.LoadInt64(&c.CacheMisses))

		// 304 responses
		fmt.Fprintf(w, "# HELP fastserver_not_modified_total Total number of 304 responses\n")
		fmt.Fprintf(w, "# TYPE fastserver_not_modified_total counter\n")
		fmt.Fprintf(w, "fastserver_not_modified_total %d\n\n", atomic.LoadInt64(&c.NotModified))

		// Bytes served
		fmt.Fprintf(w, "# HELP fastserver_bytes_served_total Total bytes served\n")
		fmt.Fprintf(w, "# TYPE fastserver_bytes_served_total counter\n")
		fmt.Fprintf(w, "fastserver_bytes_served_total %d\n\n", atomic.LoadInt64(&c.BytesServed))

		// Latency histogram
		fmt.Fprintf(w, "# HELP fastserver_request_duration_seconds Request latency histogram\n")
		fmt.Fprintf(w, "# TYPE fastserver_request_duration_seconds histogram\n")

		bucketBounds := []float64{0.0001, 0.0005, 0.001, 0.005, 0.01, 0.05, 0.1}
		cumulative := int64(0)
		for i, bound := range bucketBounds {
			cumulative += atomic.LoadInt64(&c.LatencyBuckets[i])
			fmt.Fprintf(w, "fastserver_request_duration_seconds_bucket{le=\"%.4f\"} %d\n", bound, cumulative)
		}
		cumulative += atomic.LoadInt64(&c.LatencyBuckets[7])
		fmt.Fprintf(w, "fastserver_request_duration_seconds_bucket{le=\"+Inf\"} %d\n", cumulative)

		latencySum := atomic.LoadInt64(&c.LatencySum)
		latencyCount := atomic.LoadInt64(&c.LatencyCount)
		fmt.Fprintf(w, "fastserver_request_duration_seconds_sum %.9f\n", float64(latencySum)/1e9)
		fmt.Fprintf(w, "fastserver_request_duration_seconds_count %d\n\n", latencyCount)

		// Cache stats
		fmt.Fprintf(w, "# HELP fastserver_cache_entries Number of entries in cache\n")
		fmt.Fprintf(w, "# TYPE fastserver_cache_entries gauge\n")
		fmt.Fprintf(w, "fastserver_cache_entries %d\n\n", atomic.LoadInt64(&c.CacheEntries))

		fmt.Fprintf(w, "# HELP fastserver_cache_bytes Bytes used by cache\n")
		fmt.Fprintf(w, "# TYPE fastserver_cache_bytes gauge\n")
		fmt.Fprintf(w, "fastserver_cache_bytes %d\n\n", atomic.LoadInt64(&c.CacheBytes))

		fmt.Fprintf(w, "# HELP fastserver_cache_max_bytes Maximum cache size in bytes\n")
		fmt.Fprintf(w, "# TYPE fastserver_cache_max_bytes gauge\n")
		fmt.Fprintf(w, "fastserver_cache_max_bytes %d\n\n", atomic.LoadInt64(&c.CacheMaxBytes))

		// Cache hit ratio (calculated)
		hits := atomic.LoadInt64(&c.CacheHits)
		misses := atomic.LoadInt64(&c.CacheMisses)
		total := hits + misses
		hitRatio := float64(0)
		if total > 0 {
			hitRatio = float64(hits) / float64(total)
		}
		fmt.Fprintf(w, "# HELP fastserver_cache_hit_ratio Cache hit ratio (0-1)\n")
		fmt.Fprintf(w, "# TYPE fastserver_cache_hit_ratio gauge\n")
		fmt.Fprintf(w, "fastserver_cache_hit_ratio %.4f\n", hitRatio)
	})
}

// ListenAndServe starts the metrics server on the given address
func (c *Collector) ListenAndServe(addr string) error {
	mux := http.NewServeMux()
	mux.Handle("/metrics", c.Handler())
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("OK\n"))
	})
	return http.ListenAndServe(addr, mux)
}
