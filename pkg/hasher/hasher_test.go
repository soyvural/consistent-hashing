package hasher

import (
	"fmt"
	"testing"
)

// allHashers returns every Hasher implementation for table-driven tests.
func allHashers() []Hasher {
	return []Hasher{
		&FNVHasher{},
		&MD5Hasher{},
		&CRC32Hasher{},
	}
}

func TestDeterminism(t *testing.T) {
	for _, h := range allHashers() {
		t.Run(h.Name(), func(t *testing.T) {
			input := []byte("consistent-hashing-test-key")
			first := h.Hash(input)
			for i := 0; i < 100; i++ {
				got := h.Hash(input)
				if got != first {
					t.Fatalf("non-deterministic: iteration %d got %d, want %d", i, got, first)
				}
			}
		})
	}
}

func TestDifferentInputsDifferentOutputs(t *testing.T) {
	for _, h := range allHashers() {
		t.Run(h.Name(), func(t *testing.T) {
			a := h.Hash([]byte("key-alpha"))
			b := h.Hash([]byte("key-bravo"))
			if a == b {
				t.Fatalf("collision on trivially different inputs: %d", a)
			}
		})
	}
}

func TestDistributionSpread(t *testing.T) {
	// Hash 10,000 keys into 10 buckets. Each bucket should get roughly 1,000.
	// We allow a generous 40% deviation to avoid flaky tests while still
	// catching catastrophically skewed hash functions.
	const (
		numKeys   = 10_000
		numBucket = 10
		expected  = numKeys / numBucket
		tolerance = 0.40
	)

	for _, h := range allHashers() {
		t.Run(h.Name(), func(t *testing.T) {
			buckets := make([]int, numBucket)
			for i := 0; i < numKeys; i++ {
				key := fmt.Sprintf("key-%d", i)
				hash := h.Hash([]byte(key))
				buckets[hash%numBucket]++
			}

			lo := int(float64(expected) * (1 - tolerance))
			hi := int(float64(expected) * (1 + tolerance))

			for i, count := range buckets {
				if count < lo || count > hi {
					t.Errorf("bucket %d: got %d keys, want between %d and %d", i, count, lo, hi)
				}
			}
		})
	}
}

func TestNameNotEmpty(t *testing.T) {
	for _, h := range allHashers() {
		if h.Name() == "" {
			t.Error("Name() returned empty string")
		}
	}
}
