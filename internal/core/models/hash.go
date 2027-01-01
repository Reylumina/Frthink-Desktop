package models

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
)

// SHA256Hex hashes text as UTF-8 bytes and returns lowercase hexadecimal.
func SHA256Hex(text string) string {
	digest := sha256.New()
	_, _ = io.WriteString(digest, text)
	var sum [sha256.Size]byte
	digest.Sum(sum[:0])
	var out [sha256.Size * 2]byte
	hex.Encode(out[:], sum[:])
	return string(out[:])
}
