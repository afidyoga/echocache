// Package hash implements a consistent hashing ring for distributing cache keys
// across a dynamic set of nodes with minimal key remapping on membership changes.
//
// Uses virtual nodes (vnodes) to achieve more uniform distribution.
// A node with weight W contributes W×ReplicationFactor vnodes to the ring.
package hash

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"sort"
	"sync"
)

const defaultReplicas = 150

// Ring is a consistent hash ring.
type Ring struct {
	mu       sync.RWMutex
	replicas int
	keys     []uint64            // sorted virtual node hashes
	nodes    map[uint64]string   // vnode hash → node name
	members  map[string]struct{} // current member names
}

// New creates a consistent hash ring with the specified number of virtual nodes
// per physical node. If replicas is 0, defaultReplicas is used.
func New(replicas int) *Ring {
	if replicas <= 0 {
		replicas = defaultReplicas
	}
	return &Ring{
		replicas: replicas,
		nodes:    make(map[uint64]string),
		members:  make(map[string]struct{}),
	}
}

// Add inserts one or more nodes into the ring.
func (r *Ring) Add(nodes ...string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, n := range nodes {
		if _, exists := r.members[n]; exists {
			continue
		}
		r.members[n] = struct{}{}
		for i := 0; i < r.replicas; i++ {
			h := r.hashKey(fmt.Sprintf("%s#%d", n, i))
			r.keys = append(r.keys, h)
			r.nodes[h] = n
		}
	}
	sort.Slice(r.keys, func(i, j int) bool { return r.keys[i] < r.keys[j] })
}

// Remove removes a node and its virtual nodes from the ring.
func (r *Ring) Remove(node string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.members[node]; !exists {
		return
	}
	delete(r.members, node)

	for i := 0; i < r.replicas; i++ {
		h := r.hashKey(fmt.Sprintf("%s#%d", node, i))
		delete(r.nodes, h)
	}

	r.rebuildKeys()
}

// Get returns the node responsible for the given key.
// Returns an empty string if the ring is empty.
func (r *Ring) Get(key string) string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if len(r.keys) == 0 {
		return ""
	}
	h := r.hashKey(key)
	idx := r.search(h)
	return r.nodes[r.keys[idx]]
}

// GetN returns up to n distinct nodes for the given key, starting from
// the primary and walking clockwise. Useful for replication.
func (r *Ring) GetN(key string, n int) []string {
	r.mu.RLock()
	defer r.mu.RUnlock()

	if len(r.members) == 0 {
		return nil
	}
	if n > len(r.members) {
		n = len(r.members)
	}

	h := r.hashKey(key)
	start := r.search(h)
	seen := make(map[string]struct{})
	out := make([]string, 0, n)

	for i := 0; len(out) < n; i++ {
		idx := (start + i) % len(r.keys)
		node := r.nodes[r.keys[idx]]
		if _, dup := seen[node]; !dup {
			seen[node] = struct{}{}
			out = append(out, node)
		}
		if i >= len(r.keys) {
			break
		}
	}
	return out
}

// Members returns all nodes currently in the ring.
func (r *Ring) Members() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]string, 0, len(r.members))
	for n := range r.members {
		out = append(out, n)
	}
	return out
}

// Len returns the number of virtual nodes in the ring.
func (r *Ring) Len() int {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return len(r.keys)
}

func (r *Ring) search(h uint64) int {
	idx := sort.Search(len(r.keys), func(i int) bool {
		return r.keys[i] >= h
	})
	if idx >= len(r.keys) {
		idx = 0
	}
	return idx
}

func (r *Ring) rebuildKeys() {
	r.keys = r.keys[:0]
	for h := range r.nodes {
		r.keys = append(r.keys, h)
	}
	sort.Slice(r.keys, func(i, j int) bool { return r.keys[i] < r.keys[j] })
}

func (r *Ring) hashKey(key string) uint64 {
	h := sha256.Sum256([]byte(key))
	return binary.BigEndian.Uint64(h[:8])
}
