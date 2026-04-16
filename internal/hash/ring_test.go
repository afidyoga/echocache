package hash

import (
	"fmt"
	"testing"
)

func TestRing_AddAndGet(t *testing.T) {
	r := New(50)
	r.Add("node-1", "node-2", "node-3")

	key := "some-cache-key"
	node := r.Get(key)
	if node == "" {
		t.Fatal("expected a node, got empty string")
	}
	// deterministic
	for i := 0; i < 10; i++ {
		if r.Get(key) != node {
			t.Error("ring.Get should be deterministic for the same key")
		}
	}
}

func TestRing_EmptyRing(t *testing.T) {
	r := New(50)
	if got := r.Get("anything"); got != "" {
		t.Errorf("empty ring should return empty string, got %q", got)
	}
}

func TestRing_Remove(t *testing.T) {
	r := New(50)
	r.Add("a", "b", "c")
	r.Remove("b")

	members := r.Members()
	for _, m := range members {
		if m == "b" {
			t.Error("removed node should not appear in members")
		}
	}
}

func TestRing_GetN(t *testing.T) {
	r := New(50)
	r.Add("n1", "n2", "n3")
	nodes := r.GetN("mykey", 2)
	if len(nodes) != 2 {
		t.Errorf("expected 2 nodes, got %d", len(nodes))
	}
	seen := make(map[string]bool)
	for _, n := range nodes {
		if seen[n] {
			t.Errorf("duplicate node %q in GetN result", n)
		}
		seen[n] = true
	}
}

func TestRing_GetN_MoreThanMembers(t *testing.T) {
	r := New(50)
	r.Add("only-node")
	nodes := r.GetN("key", 5)
	if len(nodes) != 1 {
		t.Errorf("expected 1 node (capped at member count), got %d", len(nodes))
	}
}

func TestRing_Distribution(t *testing.T) {
	r := New(150)
	nodes := []string{"n1", "n2", "n3", "n4", "n5"}
	r.Add(nodes...)

	counts := make(map[string]int)
	total := 10000
	for i := 0; i < total; i++ {
		n := r.Get(fmt.Sprintf("key-%d", i))
		counts[n]++
	}

	// each node should handle between 10% and 30% of keys
	for _, node := range nodes {
		pct := float64(counts[node]) / float64(total)
		if pct < 0.10 || pct > 0.30 {
			t.Errorf("node %s handles %.1f%% of keys (expected 10%%–30%%)", node, pct*100)
		}
	}
}

func TestRing_Len(t *testing.T) {
	r := New(100)
	r.Add("a", "b")
	if r.Len() != 200 { // 2 nodes × 100 replicas
		t.Errorf("expected 200 vnodes, got %d", r.Len())
	}
}
