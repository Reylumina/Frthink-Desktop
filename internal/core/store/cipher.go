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

// SealInPlace encrypts and returns magic + nonce + ciphertext + tag while
// reusing plain's backing array when it has the spare capacity. The caller
// must not use plain afterwards. SavePayload passes its fresh json.Marshal
// buffer here so a large payload is not held twice during encryption.
func (c *Cipher) SealInPlace(plain []byte) ([]byte, error) {
	nonce := make([]byte, c.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	headerLen := len(cipherMagic) + len(nonce)
	total := headerLen + len(plain) + c.aead.Overhead()
	var buf []byte
	if cap(plain) >= total {
		buf = plain[:total]
		copy(buf[headerLen:], buf[:len(plain)])
	} else {
		buf = make([]byte, total)
		copy(buf[headerLen:], plain)
	}
	plainStart := headerLen
	plainEnd := headerLen + len(plain)
	sealed := c.aead.Seal(buf[plainStart:plainStart], nonce, buf[plainStart:plainEnd], nil)
	copy(buf[:len(cipherMagic)], cipherMagic)
	copy(buf[len(cipherMagic):headerLen], nonce)
	return buf[:plainStart+len(sealed)], nil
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

// OpenInPlace decrypts data produced by Seal while reusing data's buffer for
// the plaintext. The caller must not use data after this call except as the
// returned plaintext, and must keep the returned slice alive long enough for
// its readers. Store file reads use it so opening a large payload does not
// hold both ciphertext and plaintext at the same time.
func (c *Cipher) OpenInPlace(data []byte) ([]byte, error) {
	if !IsEncrypted(data) {
		return nil, ErrNotEncrypted
	}
	nonceSize := c.aead.NonceSize()
	if len(data) < len(cipherMagic)+nonceSize {
		return nil, errors.New("encrypted file is truncated")
	}
	nonce := data[len(cipherMagic) : len(cipherMagic)+nonceSize]
	sealed := data[len(cipherMagic)+nonceSize:]
	plain, err := c.aead.Open(sealed[:0], nonce, sealed, nil)
	if err != nil {
		return nil, errors.New("cannot decrypt file: wrong key or corrupted data")
	}
	return plain, nil
}
