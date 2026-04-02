// Package analysis measures how well a hash ring distributes keys and
// compares consistent hashing against naive modulo hashing.
package analysis

import (
	"math"

	"github.com/soyvural/consistent-hashing/pkg/hashring"
)

// DistributionStats is a snapshot of key distribution across the ring.
// Treat NodeCounts as read-only — modifying it will make the other fields stale.
type DistributionStats struct {
	NodeCounts map[string]int
	Total      int // successfully routed keys
	Errors     int // keys that couldn't be routed
	Mean       float64
	StdDev     float64
	Min        int
	MinNode    string
	Max        int
	MaxNode    string
}

// Analyzer tallies key distribution for a hash ring.
type Analyzer struct {
	ring hashring.NodeLocator
}

// NewAnalyzer takes a NodeLocator (not the full Ring) because all it needs
// is the ability to look up keys.
func NewAnalyzer(ring hashring.NodeLocator) *Analyzer {
	return &Analyzer{ring: ring}
}

// Analyze routes every key through the ring and computes distribution stats.
// Unroutable keys (e.g. empty ring) bump the Errors counter instead of
// polluting the distribution numbers.
func (a *Analyzer) Analyze(keys []string) DistributionStats {
	counts := make(map[string]int)
	routingErrors := 0
	for _, key := range keys {
		node, err := a.ring.GetNode(key)
		if err != nil {
			routingErrors++
			continue
		}
		counts[node]++
	}

	routed := len(keys) - routingErrors
	numNodes := len(counts)
	if numNodes == 0 {
		return DistributionStats{
			NodeCounts: counts,
			Total:      routed,
			Errors:     routingErrors,
		}
	}

	mean := float64(routed) / float64(numNodes)

	var variance float64
	minCount := routed + 1
	maxCount := -1
	var minNode, maxNode string

	for node, count := range counts {
		diff := float64(count) - mean
		variance += diff * diff

		if count < minCount {
			minCount = count
			minNode = node
		}
		if count > maxCount {
			maxCount = count
			maxNode = node
		}
	}
	variance /= float64(numNodes)

	return DistributionStats{
		NodeCounts: counts,
		Total:      routed,
		Errors:     routingErrors,
		Mean:       mean,
		StdDev:     math.Sqrt(variance),
		Min:        minCount,
		MinNode:    minNode,
		Max:        maxCount,
		MaxNode:    maxNode,
	}
}
