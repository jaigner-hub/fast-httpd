package server

import (
	"bytes"
	"unsafe"

	"github.com/enum/fastserver/cmd/cache"
	"github.com/panjf2000/gnet/v2"
)

// GnetServer is an ultra-high-performance HTTP server using gnet
type GnetServer struct {
	gnet.BuiltinEventEngine
	cache         *cache.Cache
	eng           gnet.Engine
	enableMetrics bool
}

// NewGnetServer creates a new gnet-based server
func NewGnetServer(c *cache.Cache) *GnetServer {
	return &GnetServer{
		cache:         c,
		enableMetrics: false,
	}
}

// Pre-allocated HTTP response parts
var (
	http200       = []byte("HTTP/1.1 200 OK\r\n")
	http304       = []byte("HTTP/1.1 304 Not Modified\r\n")
	http404       = []byte("HTTP/1.1 404 Not Found\r\nContent-Length: 10\r\nConnection: keep-alive\r\n\r\nNot Found\n")
	headerConnKA  = []byte("Connection: keep-alive\r\n")
	headerCL      = []byte("Content-Length: ")
	headerCT      = []byte("Content-Type: ")
	headerETagH   = []byte("ETag: ")
	headerCacheH  = []byte("Cache-Control: public, max-age=31536000, immutable\r\n")
	headerGzipH   = []byte("Content-Encoding: gzip\r\nVary: Accept-Encoding\r\n")
	crlf          = []byte("\r\n")
	crlfcrlf      = []byte("\r\n\r\n")
)

// OnTraffic handles incoming data
func (s *GnetServer) OnTraffic(c gnet.Conn) gnet.Action {
	data, _ := c.Next(-1)
	if len(data) == 0 {
		return gnet.None
	}

	// Parse the request line to get the path
	path, acceptGzip, ifNoneMatch := parseRequest(data)
	if path == nil {
		c.Write(http404)
		return gnet.None
	}

	// Normalize "/" to "/index.html"
	if len(path) == 1 && path[0] == '/' {
		path = indexPath
	}

	// Cache lookup using zero-allocation
	entry, ok := s.cache.GetBytes(path)
	if !ok {
		c.Write(http404)
		return gnet.None
	}

	// Check If-None-Match
	if len(ifNoneMatch) > 0 && bytesEqual(ifNoneMatch, entry.ETagBytes) {
		// Build 304 response
		resp := make([]byte, 0, 128)
		resp = append(resp, http304...)
		resp = append(resp, headerETagH...)
		resp = append(resp, entry.ETagBytes...)
		resp = append(resp, crlf...)
		resp = append(resp, headerConnKA...)
		resp = append(resp, crlf...)
		c.Write(resp)
		return gnet.None
	}

	// Select content (gzip or original)
	var content []byte
	useGzip := acceptGzip && entry.Gzipped != nil
	if useGzip {
		content = entry.Gzipped
	} else {
		content = entry.Original
	}

	// Build response - pre-calculate size to minimize allocations
	respSize := len(http200) + len(headerCT) + len(entry.ContentTypeBytes) + 2 +
		len(headerETagH) + len(entry.ETagBytes) + 2 +
		len(headerCacheH) + len(headerConnKA) +
		len(headerCL) + 20 + 4 + len(content)
	if useGzip {
		respSize += len(headerGzipH)
	}

	resp := make([]byte, 0, respSize)
	resp = append(resp, http200...)
	resp = append(resp, headerCT...)
	resp = append(resp, entry.ContentTypeBytes...)
	resp = append(resp, crlf...)
	resp = append(resp, headerETagH...)
	resp = append(resp, entry.ETagBytes...)
	resp = append(resp, crlf...)
	resp = append(resp, headerCacheH...)
	resp = append(resp, headerConnKA...)
	if useGzip {
		resp = append(resp, headerGzipH...)
	}
	resp = append(resp, headerCL...)
	resp = appendInt(resp, len(content))
	resp = append(resp, crlfcrlf...)
	resp = append(resp, content...)

	c.Write(resp)
	return gnet.None
}

// OnOpen is called when a new connection is opened
func (s *GnetServer) OnOpen(c gnet.Conn) (out []byte, action gnet.Action) {
	return nil, gnet.None
}

// OnClose is called when a connection is closed
func (s *GnetServer) OnClose(c gnet.Conn, err error) (action gnet.Action) {
	return gnet.None
}

// ListenAndServe starts the gnet server
func (s *GnetServer) ListenAndServe(addr string) error {
	return gnet.Run(s, "tcp://"+addr,
		gnet.WithMulticore(true),
		gnet.WithReusePort(true),
		gnet.WithTCPKeepAlive(0),
		gnet.WithTCPNoDelay(gnet.TCPNoDelay),
		gnet.WithEdgeTriggeredIO(true),
	)
}

// parseRequest extracts path, accept-gzip, and if-none-match from HTTP request
func parseRequest(data []byte) (path []byte, acceptGzip bool, ifNoneMatch []byte) {
	// Find end of request line
	lineEnd := bytes.IndexByte(data, '\r')
	if lineEnd < 0 {
		lineEnd = bytes.IndexByte(data, '\n')
	}
	if lineEnd < 0 {
		return nil, false, nil
	}

	line := data[:lineEnd]

	// Parse: GET /path HTTP/1.1
	if len(line) < 14 { // minimum: "GET / HTTP/1.1"
		return nil, false, nil
	}

	// Find path start (after first space)
	pathStart := bytes.IndexByte(line, ' ')
	if pathStart < 0 {
		return nil, false, nil
	}
	pathStart++

	// Find path end (before HTTP version)
	pathEnd := bytes.IndexByte(line[pathStart:], ' ')
	if pathEnd < 0 {
		return nil, false, nil
	}
	pathEnd += pathStart

	path = line[pathStart:pathEnd]

	// Check for Accept-Encoding: gzip and If-None-Match in headers
	headers := data[lineEnd+2:] // skip \r\n

	// Look for Accept-Encoding
	if idx := bytes.Index(headers, []byte("Accept-Encoding:")); idx >= 0 {
		lineEnd := bytes.Index(headers[idx:], crlf)
		if lineEnd > 0 {
			headerValue := headers[idx : idx+lineEnd]
			if bytes.Contains(headerValue, []byte("gzip")) {
				acceptGzip = true
			}
		}
	}

	// Look for If-None-Match
	if idx := bytes.Index(headers, []byte("If-None-Match:")); idx >= 0 {
		valueStart := idx + 14 // len("If-None-Match:")
		// Skip whitespace
		for valueStart < len(headers) && headers[valueStart] == ' ' {
			valueStart++
		}
		lineEnd := bytes.Index(headers[valueStart:], crlf)
		if lineEnd > 0 {
			ifNoneMatch = headers[valueStart : valueStart+lineEnd]
		}
	}

	return path, acceptGzip, ifNoneMatch
}

// appendInt appends an integer to a byte slice (faster than strconv)
func appendInt(dst []byte, n int) []byte {
	if n == 0 {
		return append(dst, '0')
	}

	// Calculate number of digits
	var digits [20]byte
	i := len(digits)
	for n > 0 {
		i--
		digits[i] = byte('0' + n%10)
		n /= 10
	}
	return append(dst, digits[i:]...)
}

// bytesToStringUnsafe converts bytes to string without allocation
func bytesToStringUnsafe(b []byte) string {
	return unsafe.String(unsafe.SliceData(b), len(b))
}
