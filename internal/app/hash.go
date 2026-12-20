package app

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
)

const (
	fnvOffset64 = 14695981039346656037
	fnvPrime64  = 1099511628211
)

func hashAddString(h uint64, v string) uint64 {
	for i := 0; i < len(v); i++ {
		h ^= uint64(v[i])
		h *= fnvPrime64
	}
	h ^= 0xff
	h *= fnvPrime64
	return h
}

func hashAddInt(h uint64, v int) uint64 {
	h ^= uint64(v)
	h *= fnvPrime64
	return h
}

// sha256Hex hashes text without copying it into a byte slice first.
func sha256Hex(text string) string {
	digest := sha256.New()
	_, _ = io.WriteString(digest, text)
	var sum [sha256.Size]byte
	digest.Sum(sum[:0])
	var out [sha256.Size * 2]byte
	hex.Encode(out[:], sum[:])
	return string(out[:])
}
