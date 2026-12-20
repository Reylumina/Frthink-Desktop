package store

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"fmt"
	"sync"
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

const maxPooledSealBuffer = 4 << 20

var cipherSealPool = sync.Pool{
	New: func() any {
		buffer := make([]byte, 0, 4096)
		return &buffer
	},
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
	total := len(cipherMagic) + c.aead.NonceSize() + len(plain) + c.aead.Overhead()
	out := make([]byte, 0, total)
	return c.sealInto(&out, plain)
}

// SealInPlace encrypts and returns magic + nonce + ciphertext + tag while
// reserving the header and nonce prefix before sealing, so plaintext never has
// to be shifted right and copied inside the output buffer.
func (c *Cipher) SealInPlace(plain []byte) ([]byte, error) {
	return c.Seal(plain)
}

func (c *Cipher) sealInto(buffer *[]byte, plain []byte) ([]byte, error) {
	headerLen := len(cipherMagic) + c.aead.NonceSize()
	total := headerLen + len(plain) + c.aead.Overhead()
	buf := *buffer
	if cap(buf) < total {
		buf = make([]byte, total)
	} else {
		buf = buf[:total]
	}
	copy(buf[:len(cipherMagic)], cipherMagic)
	nonce := buf[len(cipherMagic):headerLen]
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	*buffer = buf
	return c.aead.Seal(buf[:headerLen], nonce, plain, nil), nil
}

func (c *Cipher) withSealed(plain []byte, fn func([]byte) error) error {
	slot := cipherSealPool.Get().(*[]byte)
	defer func() {
		if cap(*slot) <= maxPooledSealBuffer {
			*slot = (*slot)[:0]
			cipherSealPool.Put(slot)
		}
	}()
	sealed, err := c.sealInto(slot, plain)
	if err != nil {
		return err
	}
	return fn(sealed)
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
