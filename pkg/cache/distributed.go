// Package cache simulates a distributed cache backed by a consistent hash ring.
// Each node holds its own slice of the key space. When a node goes down, its
// keys are gone — just like a real cache server dying. That's deliberate: it
// shows why production systems replicate data across multiple ring successors.
package cache

import (
	"errors"
	"fmt"
	"sync"

	"github.com/soyvural/consistent-hashing/pkg/hashring"
)

// DistributedCache routes key-value pairs to nodes via a consistent hash ring.
// Mutate the ring only through this cache's methods — going behind its back
// (e.g. calling ring.RemoveNode directly) skips the store cleanup.
type DistributedCache struct {
	mu    sync.RWMutex
	ring  hashring.Ring
	store map[string]map[string]string // node -> {key: value}
}

// NewDistributedCache wraps the given ring in a cache layer.
func NewDistributedCache(ring hashring.Ring) (*DistributedCache, error) {
	if ring == nil {
		return nil, errors.New("cache: ring must not be nil")
	}
	return &DistributedCache{
		ring:  ring,
		store: make(map[string]map[string]string),
	}, nil
}

// Set stores a value. Returns an error if the key can't be routed (e.g. no nodes).
func (c *DistributedCache) Set(key, value string) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	node, err := c.ring.GetNode(key)
	if err != nil {
		return fmt.Errorf("cannot route key %q: %w", key, err)
	}

	if c.store[node] == nil {
		c.store[node] = make(map[string]string)
	}
	c.store[node][key] = value
	return nil
}

// Get looks up a key. The three return values distinguish between a hit
// (val, true, nil), a miss (_, false, nil), and a routing error (_, false, err).
func (c *DistributedCache) Get(key string) (string, bool, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()

	node, err := c.ring.GetNode(key)
	if err != nil {
		return "", false, fmt.Errorf("cannot route key %q: %w", key, err)
	}

	nodeStore, exists := c.store[node]
	if !exists {
		return "", false, nil
	}
	val, found := nodeStore[key]
	return val, found, nil
}

// GetNodeForKey tells you which node currently owns a key.
func (c *DistributedCache) GetNodeForKey(key string) (string, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.ring.GetNode(key)
}

// AddNode introduces a new node. Keys that now hash to it will miss until
// they're re-populated (in prod you'd warm the cache or rely on replication).
func (c *DistributedCache) AddNode(node string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.ring.AddNode(node)
}

// RemoveNode drops a node and wipes its data. Keys that lived there are lost.
func (c *DistributedCache) RemoveNode(node string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.ring.RemoveNode(node)
	delete(c.store, node)
}

// Stats returns per-node key counts (snapshot).
func (c *DistributedCache) Stats() map[string]int {
	c.mu.RLock()
	defer c.mu.RUnlock()

	out := make(map[string]int, len(c.store))
	for node, kv := range c.store {
		out[node] = len(kv)
	}
	return out
}

// TotalKeys returns how many key-value pairs are cached across all nodes.
func (c *DistributedCache) TotalKeys() int {
	c.mu.RLock()
	defer c.mu.RUnlock()

	n := 0
	for _, kv := range c.store {
		n += len(kv)
	}
	return n
}
