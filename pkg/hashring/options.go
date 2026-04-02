package hashring

import "github.com/soyvural/consistent-hashing/pkg/hasher"

// Option tweaks ring behavior at construction time (functional options pattern).
type Option func(*HashRing)

// WithReplicas sets how many virtual nodes each physical node gets.
// More replicas = smoother distribution but uses more memory.
// Defaults to 150. Values <= 0 are ignored.
func WithReplicas(n int) Option {
	return func(r *HashRing) {
		if n > 0 {
			r.replicas = n
		}
	}
}

// WithHasher swaps in a different hash function. Nil is ignored (keeps default FNV-1a).
func WithHasher(h hasher.Hasher) Option {
	return func(r *HashRing) {
		if h != nil {
			r.hasher = h
		}
	}
}

// WithNodes seeds the ring with an initial set of nodes.
func WithNodes(nodes ...string) Option {
	return func(r *HashRing) {
		for _, node := range nodes {
			r.addNodeLocked(node)
		}
	}
}
