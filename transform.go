package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/sha3"
	"crypto/sha512"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"hash"
	"strings"
	"unicode/utf8"
)

type transformFields struct {
	InputEncoding, OutputEncoding, KeyEncoding, Signature, Alphabet string
	RandomSize, KeyLength, Iterations                               int
	RandomMin, RandomMax                                            int64
	UUIDNamespace                                                   string
	DigestLength                                                    int
	HashAlgorithm, SignatureEncoding, KeyFormat                     string
	SaltEncoding, InfoEncoding                                      string
	ScryptN, ScryptR, ScryptP, ScryptMaxMemory                      int
}

func decodeField(s, format string) ([]byte, error) {
	switch format {
	case "", "utf8", "auto":
		return []byte(s), nil
	case "hex":
		return hex.DecodeString(s)
	case "base64":
		return base64.StdEncoding.DecodeString(s)
	case "base64url":
		if strings.Contains(s, "=") {
			return base64.URLEncoding.DecodeString(s)
		}
		return base64.RawURLEncoding.DecodeString(s)
	}
	return nil, errors.New("invalid input encoding")
}

func encodeField(b []byte, format, def string) (string, error) {
	if format == "" || format == "auto" {
		format = def
	}
	switch format {
	case "utf8":
		if !utf8.Valid(b) {
			return "", errors.New("expected UTF-8 data")
		}
		return string(b), nil
	case "hex":
		return hex.EncodeToString(b), nil
	case "base64":
		return base64.StdEncoding.EncodeToString(b), nil
	case "base64url":
		return base64.RawURLEncoding.EncodeToString(b), nil
	}
	return "", errors.New("invalid output encoding")
}

func (c command) encoded(b []byte, def string) (result, error) {
	text, err := encodeField(b, c.OutputEncoding, def)
	if err != nil {
		return nil, err
	}
	return result{"value": text}, nil
}

func (c command) secretBytes() ([]byte, error) {
	format := c.KeyEncoding
	if format == "" || format == "auto" {
		format = "base64"
	}
	key, err := decodeField(c.Key, format)
	if err != nil || len(key) == 0 {
		return nil, errors.New("key does not match the selected encoding")
	}
	return key, nil
}

var digests = map[string]func() hash.Hash{
	"sha224": sha256.New224, "sha256": sha256.New, "sha384": sha512.New384, "sha512": sha512.New,
	"sha512-224": sha512.New512_224, "sha512-256": sha512.New512_256,
	"sha3-224": func() hash.Hash { return sha3.New224() },
	"sha3-256": func() hash.Hash { return sha3.New256() },
	"sha3-384": func() hash.Hash { return sha3.New384() },
	"sha3-512": func() hash.Hash { return sha3.New512() },
}

func transformResult(c command) (result, error) {
	// These actions have no input payload. An inactive editor may still contain
	// data and an old encoding from an earlier operation in the same form.
	switch c.Action {
	case "rsa-generate", "ed25519-generate":
		return c.keyPair()
	case "random-32", "random-bytes", "random-string", "random-int", "uuid-v4":
		return c.randomValue()
	case "hkdf-sha256", "hkdf-sha512", "pbkdf2-sha256", "pbkdf2-sha512", "scrypt":
		return c.deriveKey()
	}
	in := c.InputEncoding
	decrypt := strings.HasSuffix(c.Action, "-decrypt")
	if (decrypt || c.Action == "base64-decode") && (in == "" || in == "auto") {
		in = "base64"
	}
	data, err := decodeField(c.Body, in)
	if err != nil {
		return nil, errors.New("input does not match the selected encoding")
	}
	switch c.Action {
	case "rsa-pss-sign", "rsa-pss-verify", "rsa-pkcs1-sign", "rsa-pkcs1-verify", "ed25519-sign", "ed25519-verify":
		return c.signature(data)
	case "convert", "base64-encode":
		return c.encoded(data, "base64")
	case "base64-decode":
		return c.encoded(data, "utf8")
	case "uuid-v3", "uuid-v5":
		return c.namedUUID(data)
	case "shake128", "shake256":
		n := c.DigestLength
		if n == 0 {
			n = 32
			if c.Action == "shake256" {
				n = 64
			}
		}
		if n < 1 || n > 4096 {
			return nil, errors.New("choose 1..4096 SHAKE output bytes")
		}
		if c.Action == "shake128" {
			return c.encoded(sha3.SumSHAKE128(data, n), "hex")
		}
		return c.encoded(sha3.SumSHAKE256(data, n), "hex")
	case "aes-gcm-encrypt", "aes-gcm-decrypt", "chacha20-poly1305-encrypt", "chacha20-poly1305-decrypt",
		"xchacha20-poly1305-encrypt", "xchacha20-poly1305-decrypt":
		return c.symmetric(data, decrypt)
	case "rsa-oaep-encrypt", "rsa-oaep-decrypt":
		return c.oaep(data, decrypt)
	}
	if h := digests[strings.TrimPrefix(c.Action, "hmac-")]; h != nil {
		var d hash.Hash
		if strings.HasPrefix(c.Action, "hmac-") {
			key, e := c.secretBytes()
			if e != nil {
				return nil, e
			}
			d = hmac.New(h, key)
		} else {
			d = h()
		}
		d.Write(data)
		return c.encoded(d.Sum(nil), "hex")
	}
	return nil, errors.New("unsupported operation")
}
