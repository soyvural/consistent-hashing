package hasher

import "hash/fnv"

// FNVHasher uses FNV-1a (32-bit). Fast and well-distributed for non-crypto use.
// This is the default hasher for the ring.
type FNVHasher struct{}

var _ Hasher = (*FNVHasher)(nil)

func (f *FNVHasher) Hash(data []byte) uint32 {
	h := fnv.New32a()
	h.Write(data)
	return h.Sum32()
}

func (f *FNVHasher) Name() string {
	return "fnv-1a"
}
