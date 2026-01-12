package cache

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"mime"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"
)

// CacheEntry represents a cached file
type CacheEntry struct {
	Path            string
	Original        []byte
	Gzipped         []byte
	Size            int64
	GzipSize        int64
	ETag            string
	ETagBytes       []byte // Pre-allocated for zero-copy
	ContentType     string
	ContentTypeBytes []byte // Pre-allocated for zero-copy
	Modified        int64
}

// Cache is the in-memory file cache using sync.Map for lock-free reads
type Cache struct {
	entries  sync.Map           // map[string]*CacheEntry - lock-free for reads
	fastMap  map[string]*CacheEntry // Fast map for after loading is complete
	maxSize  int64
	used     int64 // atomic
	finalized bool
}

// New creates a new cache with max size in bytes
func New(maxSize int64) *Cache {
	return &Cache{
		maxSize: maxSize,
		fastMap: make(map[string]*CacheEntry),
	}
}

// bytesToString converts bytes to string without allocation (safe for map lookups)
func bytesToString(b []byte) string {
	return unsafe.String(unsafe.SliceData(b), len(b))
}

// Get retrieves an entry from cache (lock-free)
func (c *Cache) Get(path string) (*CacheEntry, bool) {
	// Use fast map after finalization
	if c.finalized {
		entry, ok := c.fastMap[path]
		return entry, ok
	}
	if entry, ok := c.entries.Load(path); ok {
		return entry.(*CacheEntry), true
	}
	return nil, false
}

// GetBytes retrieves an entry using byte slice without allocation
func (c *Cache) GetBytes(path []byte) (*CacheEntry, bool) {
	key := bytesToString(path)
	if c.finalized {
		entry, ok := c.fastMap[key]
		return entry, ok
	}
	if entry, ok := c.entries.Load(key); ok {
		return entry.(*CacheEntry), true
	}
	return nil, false
}

// Finalize converts sync.Map to regular map for faster lookups
func (c *Cache) Finalize() {
	c.entries.Range(func(key, value interface{}) bool {
		c.fastMap[key.(string)] = value.(*CacheEntry)
		return true
	})
	c.finalized = true
}

// Set stores an entry in cache
func (c *Cache) Set(path string, entry *CacheEntry) error {
	entrySize := int64(len(entry.Original))
	if entry.Gzipped != nil {
		entrySize += int64(len(entry.Gzipped))
	}

	// Check if we need to evict entries (simple eviction for now)
	currentUsed := atomic.LoadInt64(&c.used)
	if currentUsed+entrySize > c.maxSize {
		return fmt.Errorf("cache full: %d + %d > %d", currentUsed, entrySize, c.maxSize)
	}

	c.entries.Store(path, entry)
	atomic.AddInt64(&c.used, entrySize)
	return nil
}

// Size returns the number of entries in the cache
func (c *Cache) Size() int {
	count := 0
	c.entries.Range(func(_, _ interface{}) bool {
		count++
		return true
	})
	return count
}

// Used returns the amount of memory used in bytes
func (c *Cache) Used() int64 {
	return atomic.LoadInt64(&c.used)
}

// LoadDir loads all files from a directory into cache
func (c *Cache) LoadDir(rootPath string, gzipEnabled bool, gzipLevel int) error {
	return filepath.Walk(rootPath, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		// Skip directories
		if info.IsDir() {
			return nil
		}

		// Get relative path for URL mapping
		relPath, err := filepath.Rel(rootPath, path)
		if err != nil {
			return err
		}

		// Normalize path separators and add leading slash
		urlPath := "/" + strings.ReplaceAll(relPath, string(filepath.Separator), "/")

		// Read file content
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}

		// Generate ETag
		etag := GenerateETag(content)

		// Determine content type
		contentType := GuessContentType(path)

		entry := &CacheEntry{
			Path:             urlPath,
			Original:         content,
			Size:             info.Size(),
			ETag:             etag,
			ETagBytes:        []byte(etag),
			ContentType:      contentType,
			ContentTypeBytes: []byte(contentType),
			Modified:         info.ModTime().Unix(),
		}

		// Pre-compress with gzip if enabled and file is compressible
		if gzipEnabled && isCompressible(contentType) && len(content) > 256 {
			gzipped, err := gzipContent(content, gzipLevel)
			if err == nil && len(gzipped) < len(content) {
				entry.Gzipped = gzipped
				entry.GzipSize = int64(len(gzipped))
			}
		}

		return c.Set(urlPath, entry)
	})
}

// GenerateETag creates a hash-based ETag
func GenerateETag(content []byte) string {
	hash := sha256.Sum256(content)
	return fmt.Sprintf("\"%x\"", hash[:8]) // Use first 8 bytes for shorter ETag
}

// GuessContentType determines MIME type from file extension
func GuessContentType(path string) string {
	ext := filepath.Ext(path)
	if ext == "" {
		return "application/octet-stream"
	}

	ct := mime.TypeByExtension(ext)
	if ct == "" {
		// Common fallbacks
		switch ext {
		case ".js":
			return "application/javascript"
		case ".css":
			return "text/css"
		case ".html", ".htm":
			return "text/html"
		case ".json":
			return "application/json"
		case ".svg":
			return "image/svg+xml"
		case ".woff":
			return "font/woff"
		case ".woff2":
			return "font/woff2"
		default:
			return "application/octet-stream"
		}
	}
	return ct
}

// isCompressible returns true if the content type benefits from compression
func isCompressible(contentType string) bool {
	// Text-based content types that compress well
	compressible := []string{
		"text/",
		"application/javascript",
		"application/json",
		"application/xml",
		"application/xhtml+xml",
		"image/svg+xml",
	}

	for _, prefix := range compressible {
		if strings.HasPrefix(contentType, prefix) {
			return true
		}
	}
	return false
}

// gzipContent compresses content using gzip
func gzipContent(content []byte, level int) ([]byte, error) {
	var buf bytes.Buffer
	buf.Grow(len(content) / 2) // Pre-allocate estimated size
	writer, err := gzip.NewWriterLevel(&buf, level)
	if err != nil {
		return nil, err
	}

	_, err = writer.Write(content)
	if err != nil {
		writer.Close()
		return nil, err
	}

	if err := writer.Close(); err != nil {
		return nil, err
	}

	return buf.Bytes(), nil
}

// Stats returns cache statistics
type Stats struct {
	Entries   int
	UsedBytes int64
	MaxBytes  int64
	LoadTime  time.Duration
}

// GetStats returns current cache statistics
func (c *Cache) GetStats() Stats {
	return Stats{
		Entries:   c.Size(),
		UsedBytes: atomic.LoadInt64(&c.used),
		MaxBytes:  c.maxSize,
	}
}
