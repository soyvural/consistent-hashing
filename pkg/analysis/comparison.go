package analysis

import (
	"errors"
	"fmt"

	"github.com/soyvural/consistent-hashing/pkg/hasher"
	"github.com/soyvural/consistent-hashing/pkg/hashring"
)

// ComparisonResult captures how many keys each strategy remaps when the
// topology changes from nodesBefore to nodesAfter.
type ComparisonResult struct {
	ModuloRemapped     int
	ConsistentRemapped int
	TotalKeys          int
	ModuloPercent      float64
	ConsistentPercent  float64
}

// CompareStrategies runs the same key set through modulo and consistent hashing,
// before and after a topology change, and counts how many keys end up on a
// different node. This is the number that matters in practice — every remapped
// key is a cache miss.
func CompareStrategies(keys []string, nodesBefore, nodesAfter []string, replicas int) (ComparisonResult, error) {
	if len(keys) == 0 {
		return ComparisonResult{}, errors.New("keys must not be empty")
	}
	if len(nodesBefore) == 0 || len(nodesAfter) == 0 {
		return ComparisonResult{}, errors.New("nodesBefore and nodesAfter must be non-empty")
	}

	h := &hasher.FNVHasher{}
	totalKeys := len(keys)

	// Modulo: hash(key) % len(nodes)
	moduloBefore := make(map[string]string, totalKeys)
	for _, key := range keys {
		idx := h.Hash([]byte(key)) % uint32(len(nodesBefore))
		moduloBefore[key] = nodesBefore[idx]
	}

	moduloRemapped := 0
	for _, key := range keys {
		idx := h.Hash([]byte(key)) % uint32(len(nodesAfter))
		if nodesAfter[idx] != moduloBefore[key] {
			moduloRemapped++
		}
	}

	// Consistent hashing
	ringBefore := hashring.New(hashring.WithReplicas(replicas), hashring.WithNodes(nodesBefore...))
	ringAfter := hashring.New(hashring.WithReplicas(replicas), hashring.WithNodes(nodesAfter...))

	consistentRemapped := 0
	for _, key := range keys {
		before, err := ringBefore.GetNode(key)
		if err != nil {
			return ComparisonResult{}, fmt.Errorf("before-ring lookup failed for %q: %w", key, err)
		}
		after, err := ringAfter.GetNode(key)
		if err != nil {
			return ComparisonResult{}, fmt.Errorf("after-ring lookup failed for %q: %w", key, err)
		}
		if before != after {
			consistentRemapped++
		}
	}

	return ComparisonResult{
		ModuloRemapped:     moduloRemapped,
		ConsistentRemapped: consistentRemapped,
		TotalKeys:          totalKeys,
		ModuloPercent:      float64(moduloRemapped) / float64(totalKeys) * 100,
		ConsistentPercent:  float64(consistentRemapped) / float64(totalKeys) * 100,
	}, nil
}
