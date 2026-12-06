package store

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"fmt"
)

// cipherMagic is the file header of an encrypted payload, matching the iOS
// PayloadCipher magic.
var cipherMagic = []byte("FRTHENC1")

// ErrNotEncrypted is returned by Open when the data has no magic header.
var ErrNotEncrypted = errors.New("data is not encrypted")

// Cipher seals and opens local files with AES-256-GCM.
type Cipher struct {
	aead cipher.AEAD
}

// NewCipher builds a cipher from a 32-byte key.
func NewCipher(key []byte) (*Cipher, error) {
	if len(key) != 32 {
		return nil, fmt.Errorf("encryption key must be 32 bytes, got %d", len(key))
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &Cipher{aead: aead}, nil
}

// IsEncrypted reports whether data starts with the magic header.
func IsEncrypted(data []byte) bool {
	if len(data) < len(cipherMagic) {
		return false
	}
	for i := range cipherMagic {
		if data[i] != cipherMagic[i] {
			return false
		}
	}
	return true
}

// Seal returns magic + nonce + ciphertext + tag.
func (c *Cipher) Seal(plain []byte) ([]byte, error) {
	nonce := make([]byte, c.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	out := make([]byte, 0, len(cipherMagic)+len(nonce)+len(plain)+c.aead.Overhead())
	out = append(out, cipherMagic...)
	out = append(out, nonce...)
	out = c.aead.Seal(out, nonce, plain, nil)
	return out, nil
}

// Open decrypts data produced by Seal.
func (c *Cipher) Open(data []byte) ([]byte, error) {
	if !IsEncrypted(data) {
		return nil, ErrNotEncrypted
	}
	nonceSize := c.aead.NonceSize()
	if len(data) < len(cipherMagic)+nonceSize {
		return nil, errors.New("encrypted file is truncated")
	}
	nonce := data[len(cipherMagic) : len(cipherMagic)+nonceSize]
	sealed := data[len(cipherMagic)+nonceSize:]
	plain, err := c.aead.Open(nil, nonce, sealed, nil)
	if err != nil {
		return nil, errors.New("cannot decrypt file: wrong key or corrupted data")
	}
	return plain, nil
}
