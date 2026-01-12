package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"runtime"
	"runtime/debug"
	"syscall"
	"time"

	"github.com/enum/fastserver/cmd/cache"
	"github.com/enum/fastserver/cmd/config"
	"github.com/enum/fastserver/cmd/metrics"
	"github.com/enum/fastserver/cmd/server"
)

func main() {
	// Parse flags
	configPath := flag.String("config", "config.toml", "Config file path")
	rootPath := flag.String("root", "./public", "Root directory to serve")
	port := flag.String("port", "8080", "Port to listen on")
	metricsPort := flag.String("metrics-port", "9090", "Prometheus metrics port")
	precompress := flag.Bool("precompress", true, "Pre-compress files with gzip")
	disableMetrics := flag.Bool("no-metrics", false, "Disable metrics for max performance")
	useGnet := flag.Bool("gnet", false, "Use gnet for maximum performance")
	disableGC := flag.Bool("no-gc", false, "Disable GC for benchmarks (use with caution)")
	flag.Parse()

	// Performance tuning
	runtime.GOMAXPROCS(runtime.NumCPU())

	// Disable GC if requested (for benchmarks only)
	if *disableGC {
		debug.SetGCPercent(-1)
		fmt.Println("WARNING: GC disabled - for benchmarks only!")
	}

	// Load config
	cfg, err := config.Load(*configPath)
	if err != nil {
		log.Printf("Warning: Failed to load config from %s, using defaults: %v\n", *configPath, err)
		cfg = config.Default()
	}
	cfg.Server.Listen = ":" + *port

	// Print startup banner
	fmt.Println("┌──────────────────────────────────────────┐")
	fmt.Println("│           FastServer v0.2.0              │")
	fmt.Println("│   The fastest static web server          │")
	fmt.Println("└──────────────────────────────────────────┘")
	fmt.Printf("Root directory: %s\n", *rootPath)
	fmt.Printf("Port: %s\n", cfg.Server.Listen)
	fmt.Printf("Engine: %s\n", map[bool]string{true: "gnet (ultra-fast)", false: "fasthttp"}[*useGnet])
	fmt.Printf("CPUs: %d\n", runtime.GOMAXPROCS(0))
	fmt.Printf("Gzip: %v\n", *precompress)
	fmt.Println()

	// Create cache
	c := cache.New(512 * 1024 * 1024) // 512MB

	// Check if root directory exists
	if _, err := os.Stat(*rootPath); os.IsNotExist(err) {
		log.Printf("Warning: Root directory %s does not exist. Creating sample content...\n", *rootPath)
		if err := os.MkdirAll(*rootPath, 0755); err != nil {
			log.Printf("Warning: Failed to create root directory: %v\n", err)
		} else {
			indexHTML := []byte(`<!DOCTYPE html>
<html>
<head>
    <title>FastServer</title>
    <style>
        body { font-family: system-ui; max-width: 800px; margin: 50px auto; padding: 20px; }
        h1 { color: #333; }
        code { background: #f4f4f4; padding: 2px 6px; border-radius: 4px; }
    </style>
</head>
<body>
    <h1>Welcome to FastServer!</h1>
    <p>Your ultra-fast in-memory static file server is running.</p>
    <p>Place your static files in <code>./public</code> and they will be served automatically.</p>
</body>
</html>`)
			if err := os.WriteFile(*rootPath+"/index.html", indexHTML, 0644); err != nil {
				log.Printf("Warning: Failed to create sample index.html: %v\n", err)
			}
		}
	}

	// Load files into cache
	start := time.Now()
	gzipLevel := 6
	if cfg.Compression.GzipLevel > 0 {
		gzipLevel = cfg.Compression.GzipLevel
	}
	if err := c.LoadDir(*rootPath, *precompress, gzipLevel); err != nil {
		log.Printf("Warning: Failed to load directory: %v\n", err)
	}

	// Finalize cache for maximum read performance
	c.Finalize()

	// Print cache stats
	stats := c.GetStats()
	fmt.Printf("Cache loaded: %d files, %.2f MB used (%.2f ms)\n",
		stats.Entries,
		float64(stats.UsedBytes)/(1024*1024),
		float64(time.Since(start).Nanoseconds())/1e6)
	fmt.Println()

	// Handle graceful shutdown
	go func() {
		sigChan := make(chan os.Signal, 1)
		signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
		<-sigChan
		fmt.Println("\nShutting down gracefully...")
		os.Exit(0)
	}()

	// Start server based on engine choice
	if *useGnet {
		// Use gnet for maximum performance
		fmt.Printf("FastServer (gnet) listening on http://localhost%s\n", cfg.Server.Listen)
		fmt.Println("Press Ctrl+C to stop")
		gs := server.NewGnetServer(c)
		if err := gs.ListenAndServe(cfg.Server.Listen); err != nil {
			log.Fatalf("Server error: %v", err)
		}
	} else {
		// Use fasthttp
		s := server.New(c)

		// Create metrics collector (unless disabled for max performance)
		if !*disableMetrics {
			mc := metrics.New()
			mc.UpdateCacheStats(int64(stats.Entries), stats.UsedBytes, stats.MaxBytes)
			s.SetMetricsCollector(mc)

			go func() {
				metricsAddr := ":" + *metricsPort
				fmt.Printf("Metrics server listening on http://localhost%s/metrics\n", metricsAddr)
				if err := mc.ListenAndServe(metricsAddr); err != nil {
					log.Printf("Metrics server error: %v\n", err)
				}
			}()
		} else {
			fmt.Println("Metrics disabled for maximum performance")
		}

		fmt.Printf("FastServer (fasthttp) listening on http://localhost%s\n", cfg.Server.Listen)
		fmt.Println("Press Ctrl+C to stop")
		if err := s.ListenAndServe(cfg.Server.Listen); err != nil {
			log.Fatalf("Server error: %v", err)
		}
	}
}

func max(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}
