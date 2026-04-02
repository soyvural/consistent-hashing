package cache

import (
	"fmt"
	"testing"

	"github.com/soyvural/consistent-hashing/pkg/hashring"
)

func newTestCache(nodes ...string) (*DistributedCache, error) {
	ring := hashring.New(hashring.WithNodes(nodes...))
	return NewDistributedCache(ring)
}

func TestSetAndGet(t *testing.T) {
	c, err := newTestCache("node-A", "node-B", "node-C")
	if err != nil {
		t.Fatal(err)
	}

	if err := c.Set("user:1", "alice"); err != nil {
		t.Fatal(err)
	}
	if err := c.Set("user:2", "bob"); err != nil {
		t.Fatal(err)
	}
	if err := c.Set("user:3", "charlie"); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		key  string
		want string
	}{
		{"user:1", "alice"},
		{"user:2", "bob"},
		{"user:3", "charlie"},
	}

	for _, tt := range tests {
		got, found, err := c.Get(tt.key)
		if err != nil {
			t.Fatalf("key %s: %v", tt.key, err)
		}
		if !found {
			t.Errorf("key %s: not found", tt.key)
			continue
		}
		if got != tt.want {
			t.Errorf("key %s: got %s, want %s", tt.key, got, tt.want)
		}
	}
}

func TestGetMiss(t *testing.T) {
	c, err := newTestCache("node-A")
	if err != nil {
		t.Fatal(err)
	}
	_, found, err := c.Get("nonexistent")
	if err != nil {
		t.Fatal(err)
	}
	if found {
		t.Error("expected miss for nonexistent key")
	}
}

func TestSetOnEmptyRingReturnsError(t *testing.T) {
	ring := hashring.New()
	c, err := NewDistributedCache(ring)
	if err != nil {
		t.Fatal(err)
	}
	err = c.Set("key", "value")
	if err == nil {
		t.Error("expected error when setting on empty ring")
	}
}

func TestGetOnEmptyRingReturnsError(t *testing.T) {
	ring := hashring.New()
	c, err := NewDistributedCache(ring)
	if err != nil {
		t.Fatal(err)
	}
	_, _, err = c.Get("key")
	if err == nil {
		t.Error("expected error when getting from empty ring")
	}
}

func TestNewDistributedCacheNilRingPanics(t *testing.T) {
	_, err := NewDistributedCache(nil)
	if err == nil {
		t.Error("expected error when creating cache with nil ring")
	}
}

func TestRemoveNodeLosesData(t *testing.T) {
	c, err := newTestCache("node-A", "node-B", "node-C")
	if err != nil {
		t.Fatal(err)
	}

	const numKeys = 1000
	for i := 0; i < numKeys; i++ {
		if err := c.Set(fmt.Sprintf("key-%d", i), fmt.Sprintf("val-%d", i)); err != nil {
			t.Fatal(err)
		}
	}

	statsBefore := c.Stats()
	t.Logf("before removal: %v (total: %d)", statsBefore, c.TotalKeys())

	// Remove one node — its keys are lost.
	c.RemoveNode("node-B")

	// Count misses.
	misses := 0
	for i := 0; i < numKeys; i++ {
		_, found, err := c.Get(fmt.Sprintf("key-%d", i))
		if err != nil {
			t.Fatal(err)
		}
		if !found {
			misses++
		}
	}

	t.Logf("after removing node-B: %d misses out of %d keys", misses, numKeys)

	if misses == 0 {
		t.Error("expected some cache misses after node removal")
	}
	if misses == numKeys {
		t.Error("all keys missed — node-B shouldn't have held everything")
	}

	// Misses should roughly equal the number of keys node-B had.
	nodeBKeys := statsBefore["node-B"]
	t.Logf("node-B had %d keys, got %d misses", nodeBKeys, misses)
}

func TestAddNodeCausesMisses(t *testing.T) {
	c, err := newTestCache("node-A", "node-B", "node-C")
	if err != nil {
		t.Fatal(err)
	}

	const numKeys = 5000
	for i := 0; i < numKeys; i++ {
		if err := c.Set(fmt.Sprintf("key-%d", i), fmt.Sprintf("val-%d", i)); err != nil {
			t.Fatal(err)
		}
	}

	// Add a new node — some keys now route there but the data is on old nodes.
	if err := c.AddNode("node-D"); err != nil {
		t.Fatal(err)
	}

	misses := 0
	for i := 0; i < numKeys; i++ {
		_, found, err := c.Get(fmt.Sprintf("key-%d", i))
		if err != nil {
			t.Fatal(err)
		}
		if !found {
			misses++
		}
	}

	t.Logf("after adding node-D: %d misses out of %d keys (%.1f%%)",
		misses, numKeys, float64(misses)/float64(numKeys)*100)

	// Misses should be roughly K/N = 5000/4 = 1250. Allow 2x.
	maxExpected := numKeys / 4 * 2
	if misses > maxExpected {
		t.Errorf("too many misses: %d (max expected %d)", misses, maxExpected)
	}
}

func TestGetNodeForKey(t *testing.T) {
	c, err := newTestCache("node-A", "node-B")
	if err != nil {
		t.Fatal(err)
	}
	node, err := c.GetNodeForKey("test-key")
	if err != nil {
		t.Fatal(err)
	}
	if node != "node-A" && node != "node-B" {
		t.Fatalf("unexpected node: %s", node)
	}
}

func TestStats(t *testing.T) {
	c, err := newTestCache("node-A", "node-B")
	if err != nil {
		t.Fatal(err)
	}

	for i := 0; i < 100; i++ {
		if err := c.Set(fmt.Sprintf("key-%d", i), "val"); err != nil {
			t.Fatal(err)
		}
	}

	stats := c.Stats()
	total := 0
	for _, count := range stats {
		total += count
	}

	if total != 100 {
		t.Fatalf("stats sum to %d, want 100", total)
	}

	if c.TotalKeys() != 100 {
		t.Fatalf("TotalKeys() = %d, want 100", c.TotalKeys())
	}
}
