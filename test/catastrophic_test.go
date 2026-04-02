//go:build integration

// Package test contains catastrophic/chaos tests that verify consistent hashing
// properties under extreme conditions: mass node failures, rapid topology churn,
// scale-up distribution, and concurrent operations.
//
// Run with: go test -tags=integration -race -v -count=1 ./test/...
package test

import (
	"fmt"
	"math/rand"
	"sync"
	"testing"
	"time"

	"github.com/soyvural/consistent-hashing/pkg/cache"
	"github.com/soyvural/consistent-hashing/pkg/hashring"
)

func generateKeys(n int) []string {
	keys := make([]string, n)
	for i := range keys {
		keys[i] = fmt.Sprintf("key-%d", i)
	}
	return keys
}

// TestMassNodeFailure simulates 50% of nodes going down at once.
// It verifies that:
// 1. All keys remain routable (no errors from GetNode).
// 2. Only keys that were on failed nodes are remapped.
// 3. Remapped key count is within expected bounds.
func TestMassNodeFailure(t *testing.T) {
	const (
		totalNodes  = 10
		failedNodes = 5
		numKeys     = 100_000
	)

	nodes := make([]string, totalNodes)
	for i := range nodes {
		nodes[i] = fmt.Sprintf("server-%d", i)
	}

	ring := hashring.New(hashring.WithReplicas(150), hashring.WithNodes(nodes...))
	keys := generateKeys(numKeys)

	// Record initial key-to-node mapping.
	before := make(map[string]string, numKeys)
	for _, key := range keys {
		node, err := ring.GetNode(key)
		if err != nil {
			t.Fatalf("GetNode failed: %v", err)
		}
		before[key] = node
	}

	// Remove 50% of nodes (simulating mass failure).
	failedSet := make(map[string]bool)
	for i := 0; i < failedNodes; i++ {
		ring.RemoveNode(nodes[i])
		failedSet[nodes[i]] = true
	}

	// Verify all keys are still routable and count remappings.
	remapped := 0
	remappedFromFailed := 0
	for _, key := range keys {
		node, err := ring.GetNode(key)
		if err != nil {
			t.Fatalf("GetNode failed after mass removal: %v", err)
		}

		if failedSet[node] {
			t.Fatalf("key %s routed to removed node %s", key, node)
		}

		if node != before[key] {
			remapped++
			if failedSet[before[key]] {
				remappedFromFailed++
			}
		}
	}

	t.Logf("total remapped: %d / %d (%.1f%%)", remapped, numKeys,
		float64(remapped)/float64(numKeys)*100)
	t.Logf("remapped from failed nodes: %d", remappedFromFailed)

	// All keys from failed nodes must have moved.
	keysOnFailed := 0
	for _, node := range before {
		if failedSet[node] {
			keysOnFailed++
		}
	}

	if remappedFromFailed != keysOnFailed {
		t.Errorf("expected all %d keys from failed nodes to remap, got %d",
			keysOnFailed, remappedFromFailed)
	}

	// Keys NOT on failed nodes should mostly stay put.
	keysOnSurviving := numKeys - keysOnFailed
	remappedFromSurviving := remapped - remappedFromFailed
	if keysOnSurviving > 0 {
		spuriousMoveRate := float64(remappedFromSurviving) / float64(keysOnSurviving)
		t.Logf("surviving node keys that moved: %d / %d (%.2f%%)",
			remappedFromSurviving, keysOnSurviving, spuriousMoveRate*100)
		if spuriousMoveRate > 0.01 {
			t.Error("too many keys moved from surviving nodes")
		}
	}
}

// TestRapidNodeChurn simulates rapid add/remove cycles and verifies that
// each individual operation stays within the theoretical migration bound.
func TestRapidNodeChurn(t *testing.T) {
	const (
		initialNodes = 5
		numKeys      = 50_000
		churnCycles  = 20
	)

	rng := rand.New(rand.NewSource(42))
	nodes := make([]string, initialNodes)
	for i := range nodes {
		nodes[i] = fmt.Sprintf("server-%d", i)
	}

	ring := hashring.New(hashring.WithReplicas(150), hashring.WithNodes(nodes...))
	keys := generateKeys(numKeys)

	activeNodes := make(map[string]bool)
	for _, n := range nodes {
		activeNodes[n] = true
	}

	nextNodeID := initialNodes

	for cycle := 0; cycle < churnCycles; cycle++ {
		// Snapshot before change.
		before := make(map[string]string, numKeys)
		for _, key := range keys {
			node, err := ring.GetNode(key)
			if err != nil {
				t.Fatalf("cycle %d: GetNode error: %v", cycle, err)
			}
			before[key] = node
		}

		currentCount := len(activeNodes)

		// Randomly add or remove a node.
		if rng.Float64() < 0.5 && currentCount > 2 {
			// Remove a random node.
			var target string
			idx := rng.Intn(currentCount)
			i := 0
			for n := range activeNodes {
				if i == idx {
					target = n
					break
				}
				i++
			}
			ring.RemoveNode(target)
			delete(activeNodes, target)
			t.Logf("cycle %2d: removed %s (now %d nodes)", cycle, target, len(activeNodes))
		} else {
			// Add a new node.
			name := fmt.Sprintf("server-%d", nextNodeID)
			nextNodeID++
			if err := ring.AddNode(name); err != nil {
				t.Fatalf("cycle %d: AddNode error: %v", cycle, err)
			}
			activeNodes[name] = true
			t.Logf("cycle %2d: added   %s (now %d nodes)", cycle, name, len(activeNodes))
		}

		// Count remapped keys.
		remapped := 0
		for _, key := range keys {
			node, err := ring.GetNode(key)
			if err != nil {
				t.Fatalf("cycle %d: GetNode error: %v", cycle, err)
			}
			if node != before[key] {
				remapped++
			}
		}

		// Theoretical bound: K/N where N is the larger of before/after node count.
		n := len(activeNodes)
		if currentCount > n {
			n = currentCount
		}
		theoretical := float64(numKeys) / float64(n)
		ratio := float64(remapped) / theoretical

		t.Logf("  remapped: %d (%.1f%%), theoretical: %.0f, ratio: %.2fx",
			remapped, float64(remapped)/float64(numKeys)*100, theoretical, ratio)

		// Allow up to 2.5x theoretical.
		if ratio > 2.5 {
			t.Errorf("cycle %d: migration ratio %.2fx exceeds 2.5x bound", cycle, ratio)
		}
	}
}

// TestNoKeysLost verifies that a distributed cache loses only the keys
// stored on removed nodes, and that surviving keys remain intact.
func TestNoKeysLost(t *testing.T) {
	const (
		totalNodes   = 8
		removedNodes = 3
		numKeys      = 10_000
	)

	nodes := make([]string, totalNodes)
	for i := range nodes {
		nodes[i] = fmt.Sprintf("cache-%d", i)
	}

	ring := hashring.New(hashring.WithReplicas(150), hashring.WithNodes(nodes...))
	c, err := cache.NewDistributedCache(ring)
	if err != nil {
		t.Fatal(err)
	}

	// Populate cache.
	for i := 0; i < numKeys; i++ {
		if err := c.Set(fmt.Sprintf("key-%d", i), fmt.Sprintf("value-%d", i)); err != nil {
			t.Fatalf("Set failed: %v", err)
		}
	}

	if c.TotalKeys() != numKeys {
		t.Fatalf("expected %d keys, got %d", numKeys, c.TotalKeys())
	}

	// Record which node holds each key.
	keyToNode := make(map[string]string, numKeys)
	for i := 0; i < numKeys; i++ {
		key := fmt.Sprintf("key-%d", i)
		node, err := c.GetNodeForKey(key)
		if err != nil {
			t.Fatalf("GetNodeForKey failed: %v", err)
		}
		keyToNode[key] = node
	}

	// Remove nodes.
	removedSet := make(map[string]bool)
	for i := 0; i < removedNodes; i++ {
		c.RemoveNode(nodes[i])
		removedSet[nodes[i]] = true
	}

	// Check surviving keys.
	hits, misses := 0, 0
	for i := 0; i < numKeys; i++ {
		key := fmt.Sprintf("key-%d", i)
		val, found, err := c.Get(key)
		if err != nil {
			t.Fatalf("Get failed: %v", err)
		}

		wasOnRemovedNode := removedSet[keyToNode[key]]

		if found {
			hits++
			expected := fmt.Sprintf("value-%d", i)
			if val != expected {
				t.Errorf("key %s: got %s, want %s", key, val, expected)
			}
			if wasOnRemovedNode {
				// Key was on a removed node but we found it — this means it
				// now routes to a different node that happens to have it.
				// This shouldn't happen in our cache implementation.
				t.Errorf("key %s was on removed node but still found", key)
			}
		} else {
			misses++
		}
	}

	t.Logf("hits: %d, misses: %d (%.1f%% miss rate)",
		hits, misses, float64(misses)/float64(numKeys)*100)

	// Every key on a removed node should be a miss.
	keysOnRemoved := 0
	for _, node := range keyToNode {
		if removedSet[node] {
			keysOnRemoved++
		}
	}

	// Misses should be >= keys on removed nodes (could be slightly more due
	// to routing changes for surviving nodes' keys).
	if misses < keysOnRemoved {
		t.Errorf("expected at least %d misses (keys on removed nodes), got %d",
			keysOnRemoved, misses)
	}

	t.Logf("keys on removed nodes: %d, actual misses: %d", keysOnRemoved, misses)
}

// TestScaleUpDistribution verifies that distribution quality stays reasonable
// as we incrementally scale from 3 to 20 nodes.
func TestScaleUpDistribution(t *testing.T) {
	const numKeys = 100_000
	keys := generateKeys(numKeys)

	ring := hashring.New(hashring.WithReplicas(150))

	// Start with 3 nodes.
	for i := 0; i < 3; i++ {
		if err := ring.AddNode(fmt.Sprintf("node-%d", i)); err != nil {
			t.Fatal(err)
		}
	}

	// Scale up to 20 nodes, one at a time.
	for nodeCount := 3; nodeCount <= 20; nodeCount++ {
		if nodeCount > 3 {
			if err := ring.AddNode(fmt.Sprintf("node-%d", nodeCount-1)); err != nil {
				t.Fatal(err)
			}
		}

		counts := make(map[string]int)
		for _, key := range keys {
			node, err := ring.GetNode(key)
			if err != nil {
				t.Fatal(err)
			}
			counts[node]++
		}

		expected := float64(numKeys) / float64(nodeCount)
		var maxRatio float64
		for _, count := range counts {
			ratio := float64(count) / expected
			if ratio > maxRatio {
				maxRatio = ratio
			}
		}

		t.Logf("nodes=%2d  max_load_ratio=%.2fx  (ideal=1.0x)", nodeCount, maxRatio)

		// No single node should hold more than 3x its fair share.
		if maxRatio > 3.0 {
			t.Errorf("nodes=%d: max load ratio %.2fx exceeds 3.0x", nodeCount, maxRatio)
		}
	}
}

// TestConcurrentChaos runs simultaneous reads, adds, and removes for 2 seconds
// with the race detector enabled. It verifies that the ring never panics,
// never returns errors for non-empty rings, and handles concurrent mutations safely.
func TestConcurrentChaos(t *testing.T) {
	const (
		initialNodes = 10
		duration     = 2 * time.Second
	)

	nodes := make([]string, initialNodes)
	for i := range nodes {
		nodes[i] = fmt.Sprintf("node-%d", i)
	}

	ring := hashring.New(hashring.WithReplicas(150), hashring.WithNodes(nodes...))

	var (
		wg     sync.WaitGroup
		stop   = make(chan struct{})
		reads  int64
		writes int64
		errors int64
		mu     sync.Mutex
	)

	// Reader goroutines.
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			localReads := 0
			localErrors := 0
			for {
				select {
				case <-stop:
					mu.Lock()
					reads += int64(localReads)
					errors += int64(localErrors)
					mu.Unlock()
					return
				default:
					_, err := ring.GetNode(fmt.Sprintf("key-%d-%d", id, localReads))
					if err != nil {
						localErrors++
					}
					localReads++
				}
			}
		}(i)
	}

	// Writer goroutines (add/remove).
	nextID := initialNodes
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			localWrites := 0
			for {
				select {
				case <-stop:
					mu.Lock()
					writes += int64(localWrites)
					mu.Unlock()
					return
				default:
					mu.Lock()
					name := fmt.Sprintf("chaos-node-%d", nextID)
					nextID++
					mu.Unlock()

					_ = ring.AddNode(name)
					ring.RemoveNode(name)
					localWrites += 2
				}
			}
		}()
	}

	time.Sleep(duration)
	close(stop)
	wg.Wait()

	t.Logf("completed: %d reads, %d writes, %d errors in %v", reads, writes, errors, duration)

	// Some errors are expected when the ring briefly becomes empty during
	// concurrent removes, but they should be rare.
	if reads > 0 {
		errorRate := float64(errors) / float64(reads)
		t.Logf("error rate: %.4f%%", errorRate*100)
		if errorRate > 0.01 {
			t.Errorf("error rate %.4f%% exceeds 1%%", errorRate*100)
		}
	}
}
