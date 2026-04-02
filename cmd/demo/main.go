// Command demo runs an educational walkthrough of consistent hashing,
// demonstrating key routing, minimal disruption, distribution analysis,
// and the comparison against modulo hashing.
//
// Run: go run cmd/demo/main.go
package main

import (
	"fmt"
	"log"
	"math"
	"strings"

	"github.com/soyvural/consistent-hashing/pkg/analysis"
	"github.com/soyvural/consistent-hashing/pkg/cache"
	"github.com/soyvural/consistent-hashing/pkg/hashring"
)

func main() {
	section1BasicOperations()
	section2AddNodeDisruption()
	section3RemoveNodeDisruption()
	section4VnodeDistribution()
	section5ModuloVsConsistent()
	section6CacheSimulation()
}

func printHeader(title string) {
	line := strings.Repeat("═", 60)
	fmt.Printf("\n%s\n  %s\n%s\n\n", line, title, line)
}

func generateKeys(n int) []string {
	keys := make([]string, n)
	for i := range keys {
		keys[i] = fmt.Sprintf("key-%d", i)
	}
	return keys
}

// mustGetNode wraps GetNode and exits on error.
func mustGetNode(ring hashring.NodeLocator, key string) string {
	node, err := ring.GetNode(key)
	if err != nil {
		log.Fatalf("GetNode(%q) failed: %v", key, err)
	}
	return node
}

// section1BasicOperations shows basic key-to-node routing.
func section1BasicOperations() {
	printHeader("1. BASIC HASH RING OPERATIONS")

	ring := hashring.New(hashring.WithNodes("cache-server-A", "cache-server-B", "cache-server-C"))

	fmt.Println("Ring has 3 nodes: cache-server-A, cache-server-B, cache-server-C")
	fmt.Println("Each node has 150 virtual nodes (default) on the ring.")
	fmt.Println()

	sampleKeys := []string{
		"user:1001", "user:1002", "user:1003",
		"session:abc", "session:def",
		"product:42", "product:99",
	}

	fmt.Println("Key Routing:")
	fmt.Println(strings.Repeat("-", 50))
	for _, key := range sampleKeys {
		node := mustGetNode(ring, key)
		fmt.Printf("  %-20s → %s\n", key, node)
	}

	fmt.Println()
	fmt.Println("The same key ALWAYS routes to the same node (deterministic).")
	fmt.Println("No coordination between clients needed — they all agree.")
}

// section2AddNodeDisruption shows what happens when a node is added.
func section2AddNodeDisruption() {
	printHeader("2. ADDING A NODE — MINIMAL DISRUPTION")

	nodes := []string{"server-A", "server-B", "server-C", "server-D"}
	ring := hashring.New(hashring.WithNodes(nodes...))

	const numKeys = 10_000
	keys := generateKeys(numKeys)

	before := make(map[string]string, numKeys)
	for _, key := range keys {
		before[key] = mustGetNode(ring, key)
	}

	if err := ring.AddNode("server-E"); err != nil {
		log.Fatal(err)
	}

	moved := 0
	for _, key := range keys {
		if mustGetNode(ring, key) != before[key] {
			moved++
		}
	}

	theoretical := float64(numKeys) / float64(5)
	fmt.Printf("Nodes: 4 → 5 (added server-E)\n")
	fmt.Printf("Total keys:        %d\n", numKeys)
	fmt.Printf("Keys remapped:     %d (%.1f%%)\n", moved, float64(moved)/float64(numKeys)*100)
	fmt.Printf("Theoretical (K/N): %.0f (%.1f%%)\n", theoretical, theoretical/float64(numKeys)*100)
	fmt.Println()
	fmt.Println("Only ~20% of keys moved — the rest stayed on their original nodes.")
	fmt.Println("With modulo hashing (hash%N), ~80% would have moved!")
}

// section3RemoveNodeDisruption shows what happens when a node goes down.
func section3RemoveNodeDisruption() {
	printHeader("3. REMOVING A NODE — GRACEFUL DEGRADATION")

	nodes := []string{"server-A", "server-B", "server-C", "server-D", "server-E"}
	ring := hashring.New(hashring.WithNodes(nodes...))

	const numKeys = 10_000
	keys := generateKeys(numKeys)

	before := make(map[string]string, numKeys)
	for _, key := range keys {
		before[key] = mustGetNode(ring, key)
	}

	ring.RemoveNode("server-C")

	moved := 0
	movedFromC := 0
	for _, key := range keys {
		node := mustGetNode(ring, key)
		if node != before[key] {
			moved++
			if before[key] == "server-C" {
				movedFromC++
			}
		}
	}

	fmt.Printf("Nodes: 5 → 4 (removed server-C)\n")
	fmt.Printf("Total keys:            %d\n", numKeys)
	fmt.Printf("Keys remapped:         %d (%.1f%%)\n", moved, float64(moved)/float64(numKeys)*100)
	fmt.Printf("  from server-C:       %d (all of server-C's keys)\n", movedFromC)
	fmt.Printf("  from other servers:  %d (should be 0)\n", moved-movedFromC)
	fmt.Println()
	fmt.Println("Only server-C's keys were redistributed. All other keys stayed put.")
	fmt.Println("This is why consistent hashing is used in distributed caches —")
	fmt.Println("a single server failure doesn't cause a cache stampede.")
}

// section4VnodeDistribution shows how virtual node count affects evenness.
func section4VnodeDistribution() {
	printHeader("4. VIRTUAL NODES & DISTRIBUTION QUALITY")

	nodes := []string{"node-A", "node-B", "node-C", "node-D", "node-E"}
	keys := generateKeys(50_000)
	vnodeCounts := []int{1, 10, 50, 150, 500}

	fmt.Printf("%-10s %-10s %-10s %-10s %s\n",
		"VNodes", "StdDev", "Min", "Max", "Max/Mean")
	fmt.Println(strings.Repeat("-", 55))

	for _, v := range vnodeCounts {
		ring := hashring.New(hashring.WithReplicas(v), hashring.WithNodes(nodes...))
		analyzer := analysis.NewAnalyzer(ring)
		stats := analyzer.Analyze(keys)

		maxRatio := float64(stats.Max) / stats.Mean
		fmt.Printf("%-10d %-10.0f %-10d %-10d %.2fx\n",
			v, stats.StdDev, stats.Min, stats.Max, maxRatio)
	}

	fmt.Println()
	fmt.Println("More virtual nodes → lower standard deviation → more even distribution.")
	fmt.Println("150 vnodes is a good default (used by many production systems).")
	fmt.Println("Tradeoff: more vnodes = more memory and slightly slower add/remove.")
}

// section5ModuloVsConsistent is the educational centerpiece.
func section5ModuloVsConsistent() {
	printHeader("5. MODULO vs CONSISTENT HASHING — THE KEY COMPARISON")

	keys := generateKeys(100_000)

	scenarios := []struct {
		name   string
		before []string
		after  []string
	}{
		{
			"5 → 6 nodes (scale up)",
			[]string{"s-1", "s-2", "s-3", "s-4", "s-5"},
			[]string{"s-1", "s-2", "s-3", "s-4", "s-5", "s-6"},
		},
		{
			"6 → 5 nodes (node failure)",
			[]string{"s-1", "s-2", "s-3", "s-4", "s-5", "s-6"},
			[]string{"s-1", "s-2", "s-3", "s-4", "s-5"},
		},
		{
			"10 → 11 nodes",
			[]string{"s-1", "s-2", "s-3", "s-4", "s-5", "s-6", "s-7", "s-8", "s-9", "s-10"},
			[]string{"s-1", "s-2", "s-3", "s-4", "s-5", "s-6", "s-7", "s-8", "s-9", "s-10", "s-11"},
		},
	}

	fmt.Printf("%-25s │ %-22s │ %-22s\n", "Scenario", "Modulo (hash%N)", "Consistent Hashing")
	fmt.Printf("%-25s │ %-22s │ %-22s\n", "", "Keys Remapped", "Keys Remapped")
	fmt.Println(strings.Repeat("─", 75))

	for _, s := range scenarios {
		result, err := analysis.CompareStrategies(keys, s.before, s.after, 150)
		if err != nil {
			log.Fatal(err)
		}
		fmt.Printf("%-25s │ %6d (%5.1f%%)        │ %6d (%5.1f%%)\n",
			s.name,
			result.ModuloRemapped, result.ModuloPercent,
			result.ConsistentRemapped, result.ConsistentPercent)
	}

	fmt.Println()
	fmt.Println("Modulo hashing remaps 80%+ of keys on ANY topology change.")
	fmt.Println("Consistent hashing remaps only ~K/N keys (theoretically optimal).")
	fmt.Println()
	fmt.Println("In a distributed cache with 100K keys:")
	fmt.Println("  Modulo:     ~80,000 cache misses → database gets hammered")
	fmt.Println("  Consistent: ~17,000 cache misses → database barely notices")
}

// section6CacheSimulation demonstrates a practical distributed cache.
func section6CacheSimulation() {
	printHeader("6. DISTRIBUTED CACHE SIMULATION")

	nodes := []string{"redis-1", "redis-2", "redis-3", "redis-4", "redis-5"}
	ring := hashring.New(hashring.WithReplicas(150), hashring.WithNodes(nodes...))
	c, err := cache.NewDistributedCache(ring)
	if err != nil {
		log.Fatal(err)
	}

	const numKeys = 10_000
	for i := 0; i < numKeys; i++ {
		if err := c.Set(fmt.Sprintf("user:%d", i), fmt.Sprintf(`{"id":%d,"name":"user_%d"}`, i, i)); err != nil {
			log.Fatal(err)
		}
	}

	fmt.Println("Populated cache with 10,000 user records across 5 Redis nodes:")
	fmt.Println()
	stats := c.Stats()
	for _, node := range nodes {
		count := stats[node]
		bar := strings.Repeat("█", count/50)
		fmt.Printf("  %-10s %5d keys  %s\n", node, count, bar)
	}

	// Simulate node failure.
	fmt.Println()
	fmt.Println("redis-3 goes down!")
	fmt.Println()

	keysOnRedis3 := stats["redis-3"]
	c.RemoveNode("redis-3")

	misses := 0
	for i := 0; i < numKeys; i++ {
		_, found, err := c.Get(fmt.Sprintf("user:%d", i))
		if err != nil {
			log.Fatal(err)
		}
		if !found {
			misses++
		}
	}

	hitRate := float64(numKeys-misses) / float64(numKeys) * 100
	fmt.Printf("  Cache hit rate: %.1f%%\n", hitRate)
	fmt.Printf("  Cache misses:   %d (keys that were on redis-3: %d)\n", misses, keysOnRedis3)
	fmt.Println()

	fmt.Println("Remaining node distribution:")
	stats = c.Stats()
	for _, node := range []string{"redis-1", "redis-2", "redis-4", "redis-5"} {
		count := stats[node]
		bar := strings.Repeat("█", int(math.Max(float64(count/50), 1)))
		fmt.Printf("  %-10s %5d keys  %s\n", node, count, bar)
	}

	fmt.Println()
	fmt.Println("Only redis-3's keys were lost. All other keys are still cached.")
	fmt.Println("In production, you'd replicate keys to N successor nodes on the ring")
	fmt.Println("so that a single node failure causes zero data loss.")
}
