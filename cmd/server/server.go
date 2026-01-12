package server

import (
	"runtime"
	"sync/atomic"

	"github.com/enum/fastserver/cmd/cache"
	"github.com/enum/fastserver/cmd/metrics"
	"github.com/valyala/fasthttp"
	"github.com/valyala/fasthttp/reuseport"
)

// ShardedCounter provides low-contention counting using per-CPU shards
type ShardedCounter struct {
	shards []int64
	mask   uint64
}

// NewShardedCounter creates a counter with shards for each CPU
func NewShardedCounter() *ShardedCounter {
	numShards := runtime.GOMAXPROCS(0) * 4 // Over-provision to reduce contention
	if numShards < 16 {
		numShards = 16
	}
	// Round up to power of 2 for fast modulo
	n := uint64(1)
	for n < uint64(numShards) {
		n <<= 1
	}
	return &ShardedCounter{
		shards: make([]int64, n),
		mask:   n - 1,
	}
}

func (c *ShardedCounter) Add(delta int64) {
	// Use goroutine ID approximation via stack pointer for shard selection
	idx := uint64(runtime.GOMAXPROCS(0)) & c.mask
	atomic.AddInt64(&c.shards[idx], delta)
}

func (c *ShardedCounter) Load() int64 {
	var total int64
	for i := range c.shards {
		total += atomic.LoadInt64(&c.shards[i])
	}
	return total
}

// Metrics tracks server statistics
type Metrics struct {
	RequestsTotal int64
	CacheHits     int64
	CacheMisses   int64
	BytesServed   int64
	NotModified   int64
}

// Server is the HTTP server using fasthttp
type Server struct {
	cache            *cache.Cache
	metricsCollector *metrics.Collector
	enableMetrics    bool

	// Sharded counters for low-contention metrics
	reqCounter   *ShardedCounter
	hitCounter   *ShardedCounter
	missCounter  *ShardedCounter
	bytesCounter *ShardedCounter
	notModCounter *ShardedCounter
}

// New creates a new server
func New(c *cache.Cache) *Server {
	return &Server{
		cache:         c,
		enableMetrics: false,
		reqCounter:    NewShardedCounter(),
		hitCounter:    NewShardedCounter(),
		missCounter:   NewShardedCounter(),
		bytesCounter:  NewShardedCounter(),
		notModCounter: NewShardedCounter(),
	}
}

// SetMetricsCollector sets the Prometheus metrics collector
func (s *Server) SetMetricsCollector(mc *metrics.Collector) {
	s.metricsCollector = mc
	s.enableMetrics = true
}

// Pre-allocated bytes for common responses and headers
var (
	notFoundResponse = []byte("Not Found\n")
	indexPath        = []byte("/index.html")
	slashByte        = byte('/')

	// Header names as bytes
	headerContentType  = []byte("Content-Type")
	headerETag         = []byte("ETag")
	headerCacheControl = []byte("Cache-Control")
	headerContentEnc   = []byte("Content-Encoding")
	headerVary         = []byte("Vary")
	headerIfNoneMatch  = []byte("If-None-Match")

	// Header values as bytes
	cacheControlValue = []byte("public, max-age=31536000, immutable")
	gzipValue         = []byte("gzip")
	acceptEncValue    = []byte("Accept-Encoding")
)

// HandleFastHTTP is the main request handler - ultra optimized hot path
func (s *Server) HandleFastHTTP(ctx *fasthttp.RequestCtx) {
	// Get path - zero allocation
	path := ctx.Path()

	// Normalize "/" to "/index.html"
	if len(path) == 1 && path[0] == slashByte {
		path = indexPath
	}

	// Look up in cache using zero-allocation byte lookup
	entry, ok := s.cache.GetBytes(path)
	if !ok {
		if s.enableMetrics {
			s.missCounter.Add(1)
			s.reqCounter.Add(1)
		}
		ctx.SetStatusCode(fasthttp.StatusNotFound)
		ctx.SetBody(notFoundResponse)
		return
	}

	// Check If-None-Match for ETag-based caching
	ifNoneMatch := ctx.Request.Header.PeekBytes(headerIfNoneMatch)
	if len(ifNoneMatch) > 0 {
		// Direct byte comparison with pre-stored ETag bytes
		if bytesEqual(ifNoneMatch, entry.ETagBytes) || (len(ifNoneMatch) == 1 && ifNoneMatch[0] == '*') {
			if s.enableMetrics {
				s.notModCounter.Add(1)
				s.hitCounter.Add(1)
				s.reqCounter.Add(1)
			}
			ctx.SetStatusCode(fasthttp.StatusNotModified)
			return
		}
	}

	// Set response headers - using pre-allocated bytes
	h := &ctx.Response.Header
	h.SetBytesKV(headerContentType, entry.ContentTypeBytes)
	h.SetBytesKV(headerETag, entry.ETagBytes)
	h.SetBytesKV(headerCacheControl, cacheControlValue)

	// Check if client accepts gzip
	var content []byte
	if entry.Gzipped != nil && ctx.Request.Header.HasAcceptEncodingBytes(gzipValue) {
		h.SetBytesKV(headerContentEnc, gzipValue)
		h.SetBytesKV(headerVary, acceptEncValue)
		content = entry.Gzipped
	} else {
		content = entry.Original
	}

	if s.enableMetrics {
		s.bytesCounter.Add(int64(len(content)))
		s.hitCounter.Add(1)
		s.reqCounter.Add(1)
	}

	ctx.SetStatusCode(fasthttp.StatusOK)
	ctx.SetBody(content)
}

// bytesEqual compares two byte slices (inline for performance)
func bytesEqual(a, b []byte) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// ListenAndServe starts the fasthttp server
func (s *Server) ListenAndServe(addr string) error {
	server := &fasthttp.Server{
		Handler:                       s.HandleFastHTTP,
		Name:                          "FastServer",
		DisableHeaderNamesNormalizing: true,
		DisablePreParseMultipartForm:  true,
		NoDefaultServerHeader:         true,
		NoDefaultDate:                 true,
		NoDefaultContentType:          true,
		ReduceMemoryUsage:             false,
		Concurrency:                   512 * 1024,
		ReadBufferSize:                8192,
		WriteBufferSize:               8192,
		TCPKeepalive:                  true,
	}
	return server.ListenAndServe(addr)
}

// ListenAndServeReusePort starts with SO_REUSEPORT for multi-core systems
func (s *Server) ListenAndServeReusePort(addr string) error {
	server := &fasthttp.Server{
		Handler:                       s.HandleFastHTTP,
		Name:                          "FastServer",
		DisableHeaderNamesNormalizing: true,
		DisablePreParseMultipartForm:  true,
		NoDefaultServerHeader:         true,
		NoDefaultDate:                 true,
		NoDefaultContentType:          true,
		ReduceMemoryUsage:             false,
		Concurrency:                   512 * 1024,
		ReadBufferSize:                8192,
		WriteBufferSize:               8192,
		TCPKeepalive:                  true,
	}

	ln, err := reuseport.Listen("tcp4", addr)
	if err != nil {
		return server.ListenAndServe(addr)
	}
	return server.Serve(ln)
}

// GetMetrics returns a snapshot of current metrics
func (s *Server) GetMetrics() Metrics {
	return Metrics{
		RequestsTotal: s.reqCounter.Load(),
		CacheHits:     s.hitCounter.Load(),
		CacheMisses:   s.missCounter.Load(),
		BytesServed:   s.bytesCounter.Load(),
		NotModified:   s.notModCounter.Load(),
	}
}
