// Package hasher provides pluggable hash functions for the consistent hash ring.
// Adding a new hash strategy is just a matter of implementing this interface —
// nothing else in the codebase needs to change.
package hasher

// Hasher converts arbitrary bytes into a uint32 ring position in [0, 2^32).
type Hasher interface {
	Hash(data []byte) uint32
	Name() string
}
