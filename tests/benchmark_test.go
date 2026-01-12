package tests

import (
	"net/http/httptest"
	"testing"

	"github.com/enum/fastserver/cmd/cache"
	"github.com/enum/fastserver/cmd/server"
)

func BenchmarkCacheGet(b *testing.B) {
	c := cache.New(1024 * 1024)
	entry := &cache.CacheEntry{
		Path:     "/test.html",
		Original: []byte("hello"),
	}
	c.Set("/test.html", entry)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		c.Get("/test.html")
	}
}

func BenchmarkCacheGetMiss(b *testing.B) {
	c := cache.New(1024 * 1024)
	entry := &cache.CacheEntry{
		Path:     "/test.html",
		Original: []byte("hello"),
	}
	c.Set("/test.html", entry)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		c.Get("/nonexistent.html")
	}
}

func BenchmarkCacheSet(b *testing.B) {
	c := cache.New(1024 * 1024 * 1024) // 1GB to avoid full cache

	entry := &cache.CacheEntry{
		Path:     "/test.html",
		Original: []byte("hello world content"),
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		c.Set("/test.html", entry)
	}
}

func BenchmarkETagGeneration(b *testing.B) {
	content := []byte("test content for etag generation")

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		cache.GenerateETag(content)
	}
}

func BenchmarkServeHTTP(b *testing.B) {
	c := cache.New(1024 * 1024)
	entry := &cache.CacheEntry{
		Path:        "/test.html",
		Original:    []byte("hello"),
		ETag:        "\"test\"",
		ContentType: "text/html",
	}
	c.Set("/test.html", entry)

	s := server.New(c)
	req := httptest.NewRequest("GET", "/test.html", nil)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		w := httptest.NewRecorder()
		s.ServeHTTP(w, req)
	}
}

func BenchmarkServeHTTP404(b *testing.B) {
	c := cache.New(1024 * 1024)
	s := server.New(c)
	req := httptest.NewRequest("GET", "/nonexistent", nil)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		w := httptest.NewRecorder()
		s.ServeHTTP(w, req)
	}
}

func BenchmarkServeHTTP304(b *testing.B) {
	c := cache.New(1024 * 1024)
	entry := &cache.CacheEntry{
		Path:        "/test.html",
		Original:    []byte("hello"),
		ETag:        "\"test\"",
		ContentType: "text/html",
	}
	c.Set("/test.html", entry)

	s := server.New(c)
	req := httptest.NewRequest("GET", "/test.html", nil)
	req.Header.Set("If-None-Match", "\"test\"")

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		w := httptest.NewRecorder()
		s.ServeHTTP(w, req)
	}
}

func BenchmarkServeHTTPWithGzip(b *testing.B) {
	c := cache.New(1024 * 1024)
	entry := &cache.CacheEntry{
		Path:        "/test.html",
		Original:    []byte("hello world with some content"),
		Gzipped:     []byte{0x1f, 0x8b, 0x08, 0x00}, // Mock gzip
		ETag:        "\"test\"",
		ContentType: "text/html",
	}
	c.Set("/test.html", entry)

	s := server.New(c)
	req := httptest.NewRequest("GET", "/test.html", nil)
	req.Header.Set("Accept-Encoding", "gzip")

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		w := httptest.NewRecorder()
		s.ServeHTTP(w, req)
	}
}

// Parallel benchmarks
func BenchmarkServeHTTPParallel(b *testing.B) {
	c := cache.New(1024 * 1024)
	entry := &cache.CacheEntry{
		Path:        "/test.html",
		Original:    []byte("hello"),
		ETag:        "\"test\"",
		ContentType: "text/html",
	}
	c.Set("/test.html", entry)

	s := server.New(c)

	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		req := httptest.NewRequest("GET", "/test.html", nil)
		for pb.Next() {
			w := httptest.NewRecorder()
			s.ServeHTTP(w, req)
		}
	})
}

func BenchmarkCacheGetParallel(b *testing.B) {
	c := cache.New(1024 * 1024)
	entry := &cache.CacheEntry{
		Path:     "/test.html",
		Original: []byte("hello"),
	}
	c.Set("/test.html", entry)

	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			c.Get("/test.html")
		}
	})
}
