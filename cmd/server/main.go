package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"go.uber.org/zap"

	"github.com/budisantoso/echocache/internal/cache"
	"github.com/budisantoso/echocache/internal/hash"
)

var Version = "dev"

func main() {
	var (
		addr     = flag.String("addr", ":7070", "HTTP listen address")
		peers    = flag.String("peers", "", "comma-separated peer addresses")
		capacity = flag.Int("capacity", 100000, "max cache entries")
		logJSON  = flag.Bool("log-json", false, "emit JSON logs")
	)
	flag.Parse()

	var logger *zap.Logger
	if *logJSON {
		logger, _ = zap.NewProduction()
	} else {
		logger, _ = zap.NewDevelopment()
	}
	defer logger.Sync() //nolint:errcheck

	logger.Info("echocache starting",
		zap.String("version", Version),
		zap.String("addr", *addr),
		zap.Int("capacity", *capacity),
	)

	c := cache.New(*capacity, 30*time.Second)
	defer c.Close()

	// Build hash ring with all peers including self
	ring := hash.New(150)
	ring.Add(*addr)
	if *peers != "" {
		for _, p := range strings.Split(*peers, ",") {
			if p = strings.TrimSpace(p); p != "" {
				ring.Add(p)
			}
		}
	}

	mux := http.NewServeMux()

	// GET /cache/{key}
	mux.HandleFunc("/cache/", func(w http.ResponseWriter, r *http.Request) {
		key := strings.TrimPrefix(r.URL.Path, "/cache/")
		if key == "" {
			http.Error(w, "missing key", http.StatusBadRequest)
			return
		}

		switch r.Method {
		case http.MethodGet:
			val, ok := c.Get(key)
			if !ok {
				http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
				return
			}
			w.Header().Set("Content-Type", "application/octet-stream")
			w.Header().Set("X-Cache", "HIT")
			w.Write(val)

		case http.MethodPut:
			ttlSec := r.Header.Get("X-TTL")
			var ttl time.Duration
			if ttlSec != "" {
				var secs int
				fmt.Sscanf(ttlSec, "%d", &secs)
				ttl = time.Duration(secs) * time.Second
			}
			buf := make([]byte, r.ContentLength)
			r.Body.Read(buf)
			c.Set(key, buf, ttl)
			w.WriteHeader(http.StatusNoContent)

		case http.MethodDelete:
			c.Delete(key)
			w.WriteHeader(http.StatusNoContent)

		default:
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	})

	// GET /stats
	mux.HandleFunc("/stats", func(w http.ResponseWriter, r *http.Request) {
		stats := c.Stats()
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"hits":       stats.Hits,
			"misses":     stats.Misses,
			"evictions":  stats.Evictions,
			"size":       stats.Size,
			"capacity":   stats.Capacity,
			"hit_rate":   c.HitRate(),
			"ring_nodes": ring.Members(),
		})
	})

	// GET /healthz
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, `{"status":"ok","size":%d}`, c.Stats().Size)
	})

	srv := &http.Server{
		Addr:         *addr,
		Handler:      mux,
		ReadTimeout:  5 * time.Second,
		WriteTimeout: 5 * time.Second,
	}

	go func() {
		logger.Info("server ready", zap.String("addr", *addr))
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Fatal("server error", zap.Error(err))
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	srv.Shutdown(ctx)
	logger.Info("echocache stopped")
}
