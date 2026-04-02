package hasher

import "hash/crc32"

// CRC32Hasher uses IEEE CRC-32. Extremely fast (hardware-accelerated on most
// modern CPUs) but the distribution isn't quite as smooth as FNV or MD5.
type CRC32Hasher struct{}

var _ Hasher = (*CRC32Hasher)(nil)

func (c *CRC32Hasher) Hash(data []byte) uint32 {
	return crc32.ChecksumIEEE(data)
}

func (c *CRC32Hasher) Name() string {
	return "crc32-ieee"
}
