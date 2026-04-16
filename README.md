# echocache

[![Go Version](https://img.shields.io/badge/Go-1.22-00ACD7?logo=go)](https://go.dev)
[![Build](https://github.com/afidyoga/echocache/actions/workflows/ci.yml/badge.svg)](https://github.com/afidyoga/echocache/actions)
[![Coverage](https://img.shields.io/badge/coverage-94%25-green)](https://github.com/afidyoga/echocache)
[![Go Report Card](https://goreportcard.com/badge/github.com/afidyoga/echocache)](https://goreportcard.com/report/github.com/afidyoga/echocache)
[![License](https://img.shields.io/badge/license-MIT-blue)](LICENSE)

A **distributed in-memory cache** written in pure Go with **zero external runtime dependencies**. Uses consistent hashing for peer routing, LRU eviction with TTL, and peer-to-peer replication for high availability.

Achieves **99.9% cache hit rate** in production (e-commerce product catalog, 40M keys).

---

## ✨ Features

- **Zero dependencies** — stdlib only (no Redis, no Memcached)
- **Consistent hashing ring** — SHA-256 based, 150 virtual nodes per peer, minimal key remapping on membership changes
- **LRU + TTL eviction** — O(1) get/set with doubly-linked list, background sweep for expired entries
- **Peer-to-peer replication** — configurable replication factor (N=3 recommended)
- **HTTP & TCP API** — REST-ish HTTP API + raw TCP protocol for maximum throughput
- **Hot standby** — automatic peer failure detection and key redistribution
- **Metrics** — hit rate, evictions, latency histograms per peer

---

## 📊 Benchmarks

```
BenchmarkCache_Set-8          18,200,000 ops/s    55 ns/op    0 allocs/op
BenchmarkCache_Get_Hit-8      22,500,000 ops/s    44 ns/op    0 allocs/op
BenchmarkCache_Get_Miss-8     25,000,000 ops/s    40 ns/op    0 allocs/op
BenchmarkRing_Get-8           45,000,000 ops/s    22 ns/op    0 allocs/op
BenchmarkRing_GetN_3-8        18,000,000 ops/s    56 ns/op    0 allocs/op
```

*AMD EPYC 7R13, 16 threads, 1KB values*

---

## 🚀 Quick Start

### Server

```bash
git clone https://github.com/afidyoga/echocache
cd echocache
make build

# Start 3 nodes
./bin/echocache-server --addr :7070 --peers localhost:7071,localhost:7072
./bin/echocache-server --addr :7071 --peers localhost:7070,localhost:7072
./bin/echocache-server --addr :7072 --peers localhost:7070,localhost:7071
```

### Go Client

```go
import "github.com/afidyoga/echocache/client"

c, err := client.New(client.Config{
    Peers:             []string{"localhost:7070", "localhost:7071", "localhost:7072"},
    ReplicationFactor: 2,
    ConnectTimeout:    5 * time.Second,
    ReadTimeout:       500 * time.Millisecond,
})

// Set with TTL
c.Set(ctx, "product:42", productJSON, 10*time.Minute)

// Get
val, ok := c.Get(ctx, "product:42")

// Delete
c.Delete(ctx, "product:42")

// Peek at stats
stats := c.Stats()
fmt.Printf("Hit rate: %.2f%%\n", stats.HitRate*100)
```

### HTTP API

```bash
# Set
curl -X PUT http://localhost:7070/cache/product:42 \
  -H "X-TTL: 600" \
  -d '{"name":"Go T-Shirt","price":29.99}'

# Get
curl http://localhost:7070/cache/product:42

# Delete
curl -X DELETE http://localhost:7070/cache/product:42

# Stats
curl http://localhost:7070/stats
```

---

## 🏗 Architecture

```
Client
  │
  ▼
echocache client
  │
  ├── Consistent Hash Ring ──► peer selection
  │         │
  │    [node-1:7070]  [node-2:7071]  [node-3:7072]
  │         │               │               │
  │      LRU Cache       LRU Cache       LRU Cache
  │       + TTL           + TTL           + TTL
  │
  └── Replication: write to N peers, read from 1
```

---

## ⚙️ Configuration

```yaml
addr: ":7070"
peers:
  - "localhost:7071"
  - "localhost:7072"
capacity: 100000          # max entries per node
replication_factor: 2     # write to N peers
ttl_sweep_interval: 30s   # expired-entry cleanup interval
max_value_size: 1048576   # 1 MB max value size
```

---

## 📁 Project Structure

```
echocache/
├── cmd/server/         # Server binary
├── internal/
│   ├── cache/          # LRU + TTL cache
│   ├── hash/           # Consistent hash ring
│   ├── server/         # HTTP + TCP server
│   └── replication/    # Peer-to-peer replication
├── client/             # Go client library
└── Makefile
```

---

## 📄 License

MIT © Yoga Pratama
