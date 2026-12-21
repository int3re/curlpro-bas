package main

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/pbkdf2"
	"crypto/rand"
	"errors"
	"strings"
	"sync/atomic"

	"golang.org/x/crypto/chacha20poly1305"
	"golang.org/x/crypto/scrypt"
)

// Original text-only interface. The BAS bridge accepts typed results too.
func transform(c command) (string, error) {
	r, err := transformResult(c)
	if err != nil {
		return "", err
	}
	s, ok := r["value"].(string)
	if !ok {
		return "", errors.New("expected a text operation")
	}
	return s, nil
}

func (c command) symmetric(data []byte, decrypt bool) (result, error) {
	key, err := c.secretBytes()
	if err != nil {
		return nil, err
	}
	aad, err := decodeField(c.Info, c.InfoEncoding)
	if err != nil {
		return nil, errors.New("invalid additional data encoding")
	}
	var aead cipher.AEAD
	switch {
	case strings.HasPrefix(c.Action, "aes-gcm-"):
		block, err := aes.NewCipher(key)
		if err != nil {
			return nil, errors.New("AES-GCM expects a 16, 24 or 32 byte key")
		}
		// AES-GCM generates and prepends its own nonce. Preserve the 1.1 wire format.
		aead, err = cipher.NewGCMWithRandomNonce(block)
		if err != nil {
			return nil, err
		}
	case strings.HasPrefix(c.Action, "chacha20-poly1305-"):
		aead, err = chacha20poly1305.New(key)
	case strings.HasPrefix(c.Action, "xchacha20-poly1305-"):
		aead, err = chacha20poly1305.NewX(key)
	default:
		return nil, errors.New("unknown cipher")
	}
	if err != nil {
		return nil, errors.New("ChaCha20-Poly1305 expects a 32 byte key")
	}
	// All three formats are nonce || ciphertext || authentication tag.
	n := aead.NonceSize()
	if decrypt {
		if len(data) < n+aead.Overhead() {
			return nil, errors.New("incomplete encrypted message")
		}
		msg, err := aead.Open(nil, data[:n], data[n:], aad)
		if err != nil {
			return nil, errors.New("cannot authenticate encrypted message")
		}
		return c.encoded(msg, "utf8")
	}
	nonce := make([]byte, n)
	if n > 0 {
		if _, err := rand.Read(nonce); err != nil {
			return nil, err
		}
	}
	return c.encoded(aead.Seal(nonce, nonce, data, aad), "base64")
}

func (c command) deriveKey() (result, error) {
	key, err := c.secretBytes()
	if err != nil {
		return nil, err
	}
	salt, err := decodeField(c.Salt, c.SaltEncoding)
	if err != nil {
		return nil, errors.New("invalid salt encoding")
	}
	n := c.KeyLength
	if n == 0 {
		n = 32
	}
	if n < 1 || n > 4096 {
		return nil, errors.New("expected 1..4096 output bytes")
	}
	algo, h, _ := strings.Cut(c.Action, "-")
	var material []byte
	switch algo {
	case "hkdf":
		info, e := decodeField(c.Info, c.InfoEncoding)
		if e != nil {
			return nil, errors.New("invalid HKDF context encoding")
		}
		material, err = hkdf.Key(digests[h], key, salt, string(info), n)
	case "pbkdf2":
		if len(salt) < 8 || c.Iterations < 1 || c.Iterations > 2000000 || n > 128 {
			return nil, errors.New("PBKDF2 expects at least 8 salt bytes, 1..2000000 iterations and at most 128 output bytes")
		}
		material, err = pbkdf2.Key(digests[h], string(key), salt, c.Iterations, n)
	case "scrypt":
		material, err = c.scryptKey(key, salt, n)
	default:
		return nil, errors.New("unknown KDF")
	}
	if err != nil {
		return nil, err
	}
	return c.encoded(material, "base64")
}

// All BAS threads share a process. Limit scrypt's main working buffers both
// per call and across simultaneously active calls, including multiple projects.
var scryptInUse atomic.Int64

const scryptBudget = 256 << 20

func (c command) scryptKey(key, salt []byte, size int) ([]byte, error) {
	n, r, p, limit := c.ScryptN, c.ScryptR, c.ScryptP, c.ScryptMaxMemory
	if n == 0 {
		n = 32768
	}
	if r == 0 {
		r = 8
	}
	if p == 0 {
		p = 3
	}
	if limit == 0 {
		limit = 128
	}
	if len(salt) < 8 || size < 1 || size > 128 {
		return nil, errors.New("scrypt expects at least 8 salt bytes and 1..128 output bytes")
	}
	if n < 2 || n > 131072 || n&(n-1) != 0 || r < 1 || r > 32 || p < 1 || p > 16 || n*r*p > 1<<21 {
		return nil, errors.New("scrypt requires a power of two N=2..131072, r=1..32, p=1..16 and N*r*p <= 2097152")
	}
	// Size of the V, XY and B buffers allocated by x/crypto/scrypt.
	memory := int64(128*r) * (int64(n+p) + 2)
	if limit < 1 || limit > 256 || memory > int64(limit)<<20 {
		return nil, errors.New("scrypt exceeds the selected memory limit (1..256 MiB)")
	}
	total := scryptInUse.Add(memory)
	defer scryptInUse.Add(-memory)
	if total > scryptBudget {
		return nil, errors.New("scrypt memory in use, retry when other jobs finish")
	}
	return scrypt.Key(key, salt, n, r, p, size)
}
