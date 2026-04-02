package analysis

import (
	"fmt"
	"testing"

	"github.com/soyvural/consistent-hashing/pkg/hashring"
)

func generateKeys(n int) []string {
	keys := make([]string, n)
	for i := 0; i < n; i++ {
		keys[i] = fmt.Sprintf("key-%d", i)
	}
	return keys
}

func TestAnalyzerBasic(t *testing.T) {
	ring := hashring.New(hashring.WithNodes("node-A", "node-B", "node-C"))
	analyzer := NewAnalyzer(ring)

	keys := generateKeys(10_000)
	stats := analyzer.Analyze(keys)

	if stats.Total != 10_000 {
		t.Fatalf("expected total 10000, got %d", stats.Total)
	}

	if stats.Errors != 0 {
		t.Fatalf("expected 0 errors, got %d", stats.Errors)
	}

	// All keys must be accounted for across nodes.
	sum := 0
	for _, count := range stats.NodeCounts {
		sum += count
	}
	if sum != stats.Total {
		t.Fatalf("node counts sum to %d, want %d", sum, stats.Total)
	}

	if len(stats.NodeCounts) != 3 {
		t.Fatalf("expected 3 nodes in counts, got %d", len(stats.NodeCounts))
	}

	if stats.Min > stats.Max {
		t.Fatal("min > max")
	}

	if stats.StdDev < 0 {
		t.Fatal("negative stddev")
	}

	t.Logf("distribution: %v", stats.NodeCounts)
	t.Logf("mean=%.0f stddev=%.0f min=%d(%s) max=%d(%s)",
		stats.Mean, stats.StdDev, stats.Min, stats.MinNode, stats.Max, stats.MaxNode)
}

func TestAnalyzerEmptyRing(t *testing.T) {
	ring := hashring.New()
	analyzer := NewAnalyzer(ring)

	stats := analyzer.Analyze(generateKeys(100))
	if len(stats.NodeCounts) != 0 {
		t.Fatalf("expected empty counts on empty ring, got %v", stats.NodeCounts)
	}
	if stats.Errors != 100 {
		t.Fatalf("expected 100 errors on empty ring, got %d", stats.Errors)
	}
	if stats.Total != 0 {
		t.Fatalf("expected total 0 (no successfully routed keys), got %d", stats.Total)
	}
}

func TestAnalyzerEmptyKeys(t *testing.T) {
	ring := hashring.New(hashring.WithNodes("node-A"))
	analyzer := NewAnalyzer(ring)

	stats := analyzer.Analyze(nil)
	if stats.Total != 0 {
		t.Fatalf("expected total 0, got %d", stats.Total)
	}
}

func TestStdDevDecreasesWithMoreVnodes(t *testing.T) {
	nodes := []string{"node-A", "node-B", "node-C", "node-D", "node-E"}
	keys := generateKeys(50_000)

	vnodeCounts := []int{1, 50, 150, 500}
	var prevStdDev float64

	improvements := 0
	for _, vnodes := range vnodeCounts {
		ring := hashring.New(hashring.WithReplicas(vnodes), hashring.WithNodes(nodes...))
		analyzer := NewAnalyzer(ring)
		stats := analyzer.Analyze(keys)

		t.Logf("vnodes=%3d  stddev=%.0f", vnodes, stats.StdDev)

		if prevStdDev > 0 && stats.StdDev < prevStdDev {
			improvements++
		}
		prevStdDev = stats.StdDev
	}

	// StdDev should generally decrease. Allow 1 exception for noise.
	if improvements < len(vnodeCounts)-2 {
		t.Error("stddev did not generally decrease with more vnodes")
	}
}

func TestCompareStrategiesConsistentWins(t *testing.T) {
	keys := generateKeys(100_000)
	nodesBefore := []string{"node-A", "node-B", "node-C", "node-D", "node-E"}
	nodesAfter := []string{"node-A", "node-B", "node-C", "node-D", "node-E", "node-F"}

	result, err := CompareStrategies(keys, nodesBefore, nodesAfter, 150)
	if err != nil {
		t.Fatal(err)
	}

	t.Logf("modulo remapped:     %d (%.1f%%)", result.ModuloRemapped, result.ModuloPercent)
	t.Logf("consistent remapped: %d (%.1f%%)", result.ConsistentRemapped, result.ConsistentPercent)

	if result.ConsistentRemapped >= result.ModuloRemapped {
		t.Error("consistent hashing should remap fewer keys than modulo")
	}

	// Consistent hashing should remap roughly K/N keys (100000/6 ≈ 16667).
	// Allow up to 2.5x theoretical.
	theoretical := float64(len(keys)) / float64(len(nodesAfter))
	if float64(result.ConsistentRemapped) > theoretical*2.5 {
		t.Errorf("consistent remapped %d keys, exceeds 2.5x theoretical (%.0f)",
			result.ConsistentRemapped, theoretical)
	}

	// Modulo should remap a large majority.
	if result.ModuloPercent < 50 {
		t.Errorf("modulo should remap >50%% of keys, got %.1f%%", result.ModuloPercent)
	}
}

func TestCompareStrategiesEmptyInputs(t *testing.T) {
	keys := generateKeys(100)

	_, err := CompareStrategies(nil, []string{"a"}, []string{"a", "b"}, 150)
	if err == nil {
		t.Error("expected error for empty keys")
	}

	_, err = CompareStrategies(keys, nil, []string{"a"}, 150)
	if err == nil {
		t.Error("expected error for empty nodesBefore")
	}

	_, err = CompareStrategies(keys, []string{"a"}, nil, 150)
	if err == nil {
		t.Error("expected error for empty nodesAfter")
	}
}
