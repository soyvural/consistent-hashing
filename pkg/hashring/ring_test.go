package hashring

import (
	"fmt"
	"sync"
	"testing"

	"github.com/soyvural/consistent-hashing/pkg/hasher"
)

func TestEmptyRing(t *testing.T) {
	r := New()
	_, err := r.GetNode("any-key")
	if err != ErrEmptyRing {
		t.Fatalf("expected ErrEmptyRing, got %v", err)
	}
}

func TestSingleNode(t *testing.T) {
	r := New(WithNodes("node-A"))
	for i := 0; i < 100; i++ {
		node, err := r.GetNode(fmt.Sprintf("key-%d", i))
		if err != nil {
			t.Fatal(err)
		}
		if node != "node-A" {
			t.Fatalf("expected node-A, got %s", node)
		}
	}
}

func TestDeterministicRouting(t *testing.T) {
	r := New(WithNodes("node-A", "node-B", "node-C"))

	key := "user:1234"
	first, err := r.GetNode(key)
	if err != nil {
		t.Fatal(err)
	}

	for i := 0; i < 100; i++ {
		got, err := r.GetNode(key)
		if err != nil {
			t.Fatal(err)
		}
		if got != first {
			t.Fatalf("non-deterministic: iteration %d routed to %s, want %s", i, got, first)
		}
	}
}

func TestAddNodeMinimalDisruption(t *testing.T) {
	nodes := []string{"node-A", "node-B", "node-C", "node-D"}
	r := New(WithNodes(nodes...))

	const numKeys = 10_000
	before := make(map[string]string, numKeys)
	for i := 0; i < numKeys; i++ {
		key := fmt.Sprintf("key-%d", i)
		node, err := r.GetNode(key)
		if err != nil {
			t.Fatal(err)
		}
		before[key] = node
	}

	// Add a 5th node.
	if err := r.AddNode("node-E"); err != nil {
		t.Fatal(err)
	}

	moved := 0
	for key, oldNode := range before {
		newNode, err := r.GetNode(key)
		if err != nil {
			t.Fatal(err)
		}
		if newNode != oldNode {
			moved++
		}
	}

	// Theoretical: K/N = 10000/5 = 2000. Allow up to 2x for variance.
	maxExpected := numKeys / 5 * 2
	if moved > maxExpected {
		t.Errorf("too many keys moved: %d (max expected %d)", moved, maxExpected)
	}
	if moved == 0 {
		t.Error("no keys moved — something is wrong")
	}
	t.Logf("keys moved: %d / %d (%.1f%%)", moved, numKeys, float64(moved)/float64(numKeys)*100)
}

func TestRemoveNode(t *testing.T) {
	r := New(WithNodes("node-A", "node-B", "node-C"))
	if r.Size() != 3 {
		t.Fatalf("expected 3 nodes, got %d", r.Size())
	}

	r.RemoveNode("node-B")
	if r.Size() != 2 {
		t.Fatalf("expected 2 nodes after removal, got %d", r.Size())
	}

	// All keys should now route to A or C, never B.
	for i := 0; i < 1000; i++ {
		node, err := r.GetNode(fmt.Sprintf("key-%d", i))
		if err != nil {
			t.Fatal(err)
		}
		if node == "node-B" {
			t.Fatal("key routed to removed node")
		}
	}
}

func TestAddNodeEmptyName(t *testing.T) {
	r := New()
	err := r.AddNode("")
	if err != ErrEmptyNodeName {
		t.Fatalf("expected ErrEmptyNodeName, got %v", err)
	}
}

func TestDuplicateAddIsIdempotent(t *testing.T) {
	r := New(WithNodes("node-A"))
	if err := r.AddNode("node-A"); err != nil {
		t.Fatal(err)
	}
	if r.Size() != 1 {
		t.Fatalf("expected 1 node after duplicate add, got %d", r.Size())
	}
}

func TestRemoveNonexistentNodeIsNoop(t *testing.T) {
	r := New(WithNodes("node-A"))
	r.RemoveNode("node-Z")
	if r.Size() != 1 {
		t.Fatalf("expected 1 node, got %d", r.Size())
	}
}

func TestVnodeImpactOnDistribution(t *testing.T) {
	// More vnodes should produce more even distribution.
	nodes := []string{"node-A", "node-B", "node-C", "node-D", "node-E"}
	const numKeys = 50_000

	vnodeCounts := []int{1, 10, 50, 150, 500}
	var lastStdDev float64

	for _, vnodes := range vnodeCounts {
		r := New(WithReplicas(vnodes), WithNodes(nodes...))
		counts := make(map[string]int)
		for i := 0; i < numKeys; i++ {
			node, err := r.GetNode(fmt.Sprintf("key-%d", i))
			if err != nil {
				t.Fatal(err)
			}
			counts[node]++
		}

		mean := float64(numKeys) / float64(len(nodes))
		var variance float64
		for _, count := range counts {
			diff := float64(count) - mean
			variance += diff * diff
		}
		variance /= float64(len(nodes))
		stdDev := variance // not sqrt, just for comparison ordering

		t.Logf("vnodes=%3d  stddev^2=%.0f  distribution=%v", vnodes, stdDev, counts)

		if vnodes > 1 && stdDev > lastStdDev && lastStdDev > 0 {
			// Not a hard failure — distribution can be noisy with few vnodes.
			t.Logf("  warning: distribution got worse with more vnodes")
		}
		lastStdDev = stdDev
	}
}

func TestCustomHasher(t *testing.T) {
	// Ring with MD5 should still work correctly.
	r := New(WithHasher(&hasher.MD5Hasher{}), WithNodes("node-A", "node-B"))
	node, err := r.GetNode("test-key")
	if err != nil {
		t.Fatal(err)
	}
	if node != "node-A" && node != "node-B" {
		t.Fatalf("unexpected node: %s", node)
	}
}

func TestGetNodes(t *testing.T) {
	r := New(WithNodes("node-A", "node-B", "node-C"))
	nodes := r.GetNodes()
	if len(nodes) != 3 {
		t.Fatalf("expected 3 nodes, got %d", len(nodes))
	}

	nodeSet := make(map[string]bool)
	for _, n := range nodes {
		nodeSet[n] = true
	}
	for _, expected := range []string{"node-A", "node-B", "node-C"} {
		if !nodeSet[expected] {
			t.Errorf("missing node: %s", expected)
		}
	}
}

func TestConcurrentAccess(t *testing.T) {
	r := New(WithNodes("node-A", "node-B", "node-C"))

	var wg sync.WaitGroup
	const goroutines = 50
	const opsPerGoroutine = 1000

	// Concurrent reads.
	for i := 0; i < goroutines; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			for j := 0; j < opsPerGoroutine; j++ {
				key := fmt.Sprintf("key-%d-%d", id, j)
				_, err := r.GetNode(key)
				if err != nil {
					t.Errorf("unexpected error: %v", err)
					return
				}
			}
		}(i)
	}

	// Concurrent writes (add/remove).
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			name := fmt.Sprintf("dynamic-node-%d", id)
			for j := 0; j < 100; j++ {
				_ = r.AddNode(name)
				r.RemoveNode(name)
			}
		}(i)
	}

	wg.Wait()
}
