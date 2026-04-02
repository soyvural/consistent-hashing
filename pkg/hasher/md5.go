package hasher

import (
	"crypto/md5"
	"encoding/binary"
)

// MD5Hasher grabs the first 4 bytes of an MD5 digest.
// Slower than FNV but gives excellent uniformity — handy as a comparison baseline.
type MD5Hasher struct{}

var _ Hasher = (*MD5Hasher)(nil)

func (m *MD5Hasher) Hash(data []byte) uint32 {
	sum := md5.Sum(data)
	return binary.BigEndian.Uint32(sum[:4])
}

func (m *MD5Hasher) Name() string {
	return "md5"
}
