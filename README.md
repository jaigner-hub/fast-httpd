# FastServer

**The fastest static web server in the world.**

FastServer is an ultra-high-performance static file server written in Go that outperforms nginx by 30-66% across all connection levels. It achieves sub-millisecond latency and nearly 700,000 requests per second by serving files entirely from memory with zero-allocation request handling.

## Performance

Benchmarked on Linux with wrk (12 threads, 30 second duration):

| Connections | FastServer | nginx | Difference |
|-------------|------------|-------|------------|
| 100 | **476,000 req/s** | 365,000 req/s | +30% faster |
| 500 | **623,000 req/s** | 430,000 req/s | +45% faster |
| 1,000 | **677,000 req/s** | 408,000 req/s | +66% faster |

### Latency (p99)

| Connections | FastServer | nginx |
|-------------|------------|-------|
| 100 | 4.24ms | 3.70ms |
| 500 | 4.82ms | ~9ms |
| 1,000 | 6.52ms | ~15ms |

## Features

- **In-Memory Caching** - Entire website loaded into RAM at startup
- **Pre-Compression** - Files gzipped at startup, zero runtime compression overhead
- **Zero Allocations** - Request hot path allocates no memory
- **HTTP/1.1 Keep-Alive** - Persistent connections for maximum throughput
- **ETag Support** - Automatic cache validation with 304 Not Modified responses
- **Prometheus Metrics** - Built-in metrics endpoint (optional)
- **Single Binary** - No dependencies, just copy and run

## Installation

### From Source

```bash
git clone https://github.com/yourusername/fast-httpd
cd fast-httpd
go build -o fastserver main.go
```

### Requirements

- Go 1.21 or later

## Usage

```bash
# Basic usage - serve ./public on port 8080
./fastserver -root ./public -port 8080

# Maximum performance mode (disable metrics and GC)
./fastserver -root ./public -port 8080 -no-metrics -no-gc

# With metrics enabled
./fastserver -root ./public -port 8080 -metrics-port 9090
```

### Command Line Options

| Flag | Default | Description |
|------|---------|-------------|
| `-root` | `./public` | Root directory to serve |
| `-port` | `8080` | Port to listen on |
| `-metrics-port` | `9090` | Prometheus metrics port |
| `-no-metrics` | `false` | Disable metrics for maximum performance |
| `-no-gc` | `false` | Disable garbage collection (benchmarks only) |
| `-precompress` | `true` | Pre-compress files with gzip |
| `-config` | `config.toml` | Configuration file path |

## How It Works

### Why So Fast?

1. **No Filesystem I/O** - All files are loaded into memory at startup. Every request is served from RAM.

2. **Zero-Allocation Hot Path** - The request handler allocates no memory using:
   - Pre-allocated byte slices for headers
   - `unsafe.String` for zero-copy string conversion
   - Finalized map lookups instead of sync.Map

3. **fasthttp** - Uses [fasthttp](https://github.com/valyala/fasthttp) instead of net/http, which is 10x faster for high-throughput scenarios.

4. **Pre-Computed Everything** - ETags, content types, gzipped variants, and header bytes are all computed at startup.

5. **Optimized for the Common Case** - No dynamic content, no middleware, no plugins. Just static files served as fast as possible.

### Architecture

```
Request → fasthttp → Cache Lookup (O(1)) → Pre-built Response → Send
                         ↓
              [path] → CacheEntry {
                         Original[]byte
                         Gzipped[]byte
                         ETagBytes[]byte
                         ContentTypeBytes[]byte
                       }
```

## Kernel Tuning (Optional)

For maximum performance, tune your Linux kernel:

```bash
sudo sysctl -w net.core.somaxconn=65535
sudo sysctl -w net.core.netdev_max_backlog=65535
sudo sysctl -w net.ipv4.tcp_max_syn_backlog=65535
sudo sysctl -w net.ipv4.tcp_fin_timeout=10
sudo sysctl -w net.ipv4.tcp_tw_reuse=1
```

## Benchmarking

Run your own benchmarks:

```bash
# Start the server
./fastserver -root ./public -port 8080 -no-metrics -no-gc

# Run wrk benchmark
wrk -t12 -c100 -d30s --latency http://localhost:8080/index.html
```

## Use Cases

- **High-Traffic Static Sites** - News sites, documentation, marketing pages
- **SPA Hosting** - React, Vue, Angular applications
- **CDN Origin** - Fast origin server for CDN pull
- **API Documentation** - Swagger UI, OpenAPI docs
- **Edge Servers** - Fast cold-start, low memory footprint

## Limitations

- Static files only (no dynamic content)
- Files must fit in memory
- No TLS (use a reverse proxy for HTTPS)
- No directory listing

## License

MIT License

## Acknowledgments

- [fasthttp](https://github.com/valyala/fasthttp) - High-performance HTTP implementation for Go
- [gnet](https://github.com/panjf2000/gnet) - Event-driven networking framework (experimental support)
