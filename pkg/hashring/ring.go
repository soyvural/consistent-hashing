// Package hashring implements a consistent hash ring with virtual nodes.
//
// The idea is simple: both keys and nodes live on the same ring [0, 2^32).
// To find which node owns a key, hash the key and walk clockwise until you
// hit a node. When a node joins or leaves, only ~K/N keys need to move
// (K = total keys, N = nodes) — way better than modulo hashing where
// almost everything shifts.
package hashring

import (
	"errors"
	"fmt"
	"sort"
	"sync"

	"github.com/soyvural/consistent-hashing/pkg/hasher"
)

// Ring is the full read-write interface for managing the hash ring.
type Ring interface {
	NodeLocator
	AddNode(node string) error
	RemoveNode(node string)
	GetNodes() []string
	Size() int
}

// NodeLocator is the read-only subset — use this when you only need lookups.
type NodeLocator interface {
	GetNode(key string) (string, error)
}

var (
	ErrEmptyRing     = errors.New("hash ring is empty")
	ErrEmptyNodeName = errors.New("node name must not be empty")
)

const defaultReplicas = 150

// HashRing is a consistent hash ring. Safe for concurrent use.
type HashRing struct {
	mu       sync.RWMutex
	hasher   hasher.Hasher
	replicas int

	positions      []uint32            // sorted ring positions
	positionToNode map[uint32]string   // position -> physical node
	nodes          map[string][]uint32 // physical node -> its vnode positions
}

// New builds a ring with the given options. Defaults to 150 vnodes and FNV-1a.
func New(opts ...Option) *HashRing {
	r := &HashRing{
		hasher:         &hasher.FNVHasher{},
		replicas:       defaultReplicas,
		positionToNode: make(map[uint32]string),
		nodes:          make(map[string][]uint32),
	}
	for _, opt := range opts {
		opt(r)
	}
	return r
}

// AddNode puts a node (and all its virtual replicas) on the ring.
func (r *HashRing) AddNode(node string) error {
	if node == "" {
		return ErrEmptyNodeName
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.addNodeLocked(node)
	return nil
}

// addNodeLocked does the actual insertion without grabbing the lock.
// Used by both AddNode and WithNodes (during construction).
func (r *HashRing) addNodeLocked(node string) {
	if node == "" {
		return
	}
	if _, exists := r.nodes[node]; exists {
		return
	}

	vnodes := make([]uint32, 0, r.replicas)
	for i := 0; i < r.replicas; i++ {
		pos := r.hasher.Hash([]byte(fmt.Sprintf("%s#%d", node, i)))

		// Skip if another node already sits at this exact position (hash collision).
		if owner, taken := r.positionToNode[pos]; taken && owner != node {
			continue
		}

		r.positions = append(r.positions, pos)
		r.positionToNode[pos] = node
		vnodes = append(vnodes, pos)
	}
	r.nodes[node] = vnodes

	sort.Slice(r.positions, func(i, j int) bool {
		return r.positions[i] < r.positions[j]
	})
}

// RemoveNode takes a node and all its vnodes off the ring.
func (r *HashRing) RemoveNode(node string) {
	r.mu.Lock()
	defer r.mu.Unlock()

	vnodes, exists := r.nodes[node]
	if !exists {
		return
	}

	toRemove := make(map[uint32]struct{}, len(vnodes))
	for _, pos := range vnodes {
		toRemove[pos] = struct{}{}
		delete(r.positionToNode, pos)
	}

	// Rebuild positions without the removed entries.
	filtered := make([]uint32, 0, len(r.positions)-len(toRemove))
	for _, pos := range r.positions {
		if _, gone := toRemove[pos]; !gone {
			filtered = append(filtered, pos)
		}
	}
	r.positions = filtered
	delete(r.nodes, node)
}

// GetNode finds the node responsible for a key by hashing it and walking
// clockwise to the nearest node on the ring.
func (r *HashRing) GetNode(key string) (string, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	if len(r.positions) == 0 {
		return "", ErrEmptyRing
	}

	h := r.hasher.Hash([]byte(key))

	// First position >= h; wraps to 0 if we go past the end.
	idx := sort.Search(len(r.positions), func(i int) bool {
		return r.positions[i] >= h
	})
	if idx >= len(r.positions) {
		idx = 0
	}

	return r.positionToNode[r.positions[idx]], nil
}

// GetNodes returns all physical node names currently on the ring.
func (r *HashRing) GetNodes() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()

	out := make([]string, 0, len(r.nodes))
	for node := range r.nodes {
		out = append(out, node)
	}
	return out
}

// Size returns how many physical nodes are on the ring.
func (r *HashRing) Size() int {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return len(r.nodes)
}
