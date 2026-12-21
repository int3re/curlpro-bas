package main

import (
	"crypto"
	"crypto/ed25519"
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/sha3"
	"crypto/sha512"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"hash"
	"math/big"
	"strings"
)

type transformFields struct {
	InputEncoding, OutputEncoding, KeyEncoding, Signature, Alphabet string
	RandomSize, KeyLength, Iterations                               int
}

func decodeField(s, format string) ([]byte, error) {
	switch format {
	case "", "utf8", "auto", "pem":
		return []byte(s), nil
	case "hex":
		return hex.DecodeString(s)
	case "base64":
		return base64.StdEncoding.DecodeString(s)
	case "base64url":
		return base64.RawURLEncoding.DecodeString(strings.TrimRight(s, "="))
	}
	return nil, errors.New("invalid input encoding")
}
func encodeField(b []byte, format, def string) (string, error) {
	if format == "" || format == "auto" {
		format = def
	}
	switch format {
	case "utf8":
		return asText(b, nil)
	case "hex":
		return hex.EncodeToString(b), nil
	case "base64":
		return base64.StdEncoding.EncodeToString(b), nil
	case "base64url":
		return base64.RawURLEncoding.EncodeToString(b), nil
	}
	return "", errors.New("invalid output encoding")
}

func keyPair(action string, bits int) (result, error) {
	var pub, priv any
	var err error
	if action == "ed25519-generate" {
		pub, priv, err = ed25519.GenerateKey(rand.Reader)
	} else {
		if bits == 0 {
			bits = 2048
		}
		if bits != 2048 && bits != 3072 && bits != 4096 {
			return nil, errors.New("choose 2048, 3072 or 4096 RSA bits")
		}
		var key *rsa.PrivateKey
		key, err = rsa.GenerateKey(rand.Reader, bits)
		if err == nil {
			pub, priv = &key.PublicKey, key
		}
	}
	if err != nil {
		return nil, err
	}
	public, err := x509.MarshalPKIXPublicKey(pub)
	if err != nil {
		return nil, err
	}
	private, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		return nil, err
	}
	return result{"value": true,
		"publickey":  string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: public})),
		"privatekey": string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: private}))}, nil
}

func signature(c command, data []byte) (result, error) {
	block, _ := pem.Decode([]byte(c.Key))
	if block == nil {
		return nil, errors.New("expected a PEM key")
	}
	digest := sha256.Sum256(data)
	if strings.HasSuffix(c.Action, "-sign") {
		key, err := x509.ParsePKCS8PrivateKey(block.Bytes)
		if err != nil {
			return nil, errors.New("expected a private key in PKCS#8 format")
		}
		var sig []byte
		if k, ok := key.(*rsa.PrivateKey); ok && k.Size() >= 256 && c.Action == "rsa-pss-sign" {
			sig, err = rsa.SignPSS(rand.Reader, k, crypto.SHA256, digest[:], nil)
		} else if k, ok := key.(ed25519.PrivateKey); ok && c.Action == "ed25519-sign" {
			sig = ed25519.Sign(k, data)
		} else {
			return nil, errors.New("wrong signing key type or size")
		}
		if err != nil {
			return nil, err
		}
		text, err := encodeField(sig, c.OutputEncoding, "base64")
		return result{"value": text}, err
	}
	pub, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return nil, errors.New("expected a public key in SPKI format")
	}
	format := c.OutputEncoding
	if format == "" || format == "auto" {
		format = "base64"
	}
	sig, err := decodeField(c.Signature, format)
	if err != nil {
		return nil, err
	}
	if k, ok := pub.(*rsa.PublicKey); ok && k.Size() >= 256 && c.Action == "rsa-pss-verify" {
		return result{"value": rsa.VerifyPSS(k, crypto.SHA256, digest[:], sig, nil) == nil}, nil
	}
	if k, ok := pub.(ed25519.PublicKey); ok && c.Action == "ed25519-verify" {
		return result{"value": ed25519.Verify(k, data, sig)}, nil
	}
	return nil, errors.New("wrong verification key type or size")
}
func transformResult(c command) (result, error) {
	if c.Action == "rsa-generate" || c.Action == "ed25519-generate" {
		return keyPair(c.Action, c.KeyLength)
	}
	in := c.InputEncoding
	decrypt := strings.HasSuffix(c.Action, "-decrypt") || c.Action == "base64-decode"
	if decrypt && (in == "" || in == "auto") {
		in = "base64"
	}
	data, err := decodeField(c.Body, in)
	if err != nil {
		return nil, err
	}
	finish := func(b []byte, def string) (result, error) {
		s, err := encodeField(b, c.OutputEncoding, def)
		return result{"value": s}, err
	}
	switch c.Action {
	case "rsa-pss-sign", "rsa-pss-verify", "ed25519-sign", "ed25519-verify":
		return signature(c, data)
	case "convert", "base64-encode":
		return finish(data, "base64")
	case "base64-decode":
		return finish(data, "utf8")
	case "uuid-v4":
		buf := make([]byte, 16)
		if _, err := rand.Read(buf); err != nil {
			return nil, err
		}
		buf[6] = buf[6]&15 | 64
		buf[8] = buf[8]&63 | 128
		return result{"value": fmt.Sprintf("%x-%x-%x-%x-%x", buf[:4], buf[4:6], buf[6:8], buf[8:10], buf[10:])}, nil
	case "random-32", "random-bytes", "random-string":
		n := c.RandomSize
		if c.Action == "random-32" || n == 0 {
			n = 32
		}
		if n < 1 || n > 4096 {
			return nil, errors.New("choose a size between 1 and 4096")
		}
		if c.Action == "random-string" {
			if c.Alphabet == "" {
				c.Alphabet = "0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ"
			}
			abc := []rune(c.Alphabet)
			if len(abc) < 2 || len(abc) > 4096 {
				return nil, errors.New("invalid alphabet length")
			}
			limit := big.NewInt(int64(len(abc)))
			var buf strings.Builder
			for i := 0; i < n; i++ {
				index, e := rand.Int(rand.Reader, limit)
				if e != nil {
					return nil, e
				}
				buf.WriteRune(abc[index.Int64()])
			}
			return finish([]byte(buf.String()), "utf8")
		}
		buf := make([]byte, n)
		if _, err := rand.Read(buf); err != nil {
			return nil, err
		}
		return finish(buf, "base64")
	}
	keyFormat := c.KeyEncoding
	if keyFormat == "" || keyFormat == "auto" {
		keyFormat = "base64"
	}
	key := func() ([]byte, error) {
		b, e := decodeField(c.Key, keyFormat)
		if e != nil || len(b) == 0 {
			return nil, errors.New("key does not match the selected encoding")
		}
		return b, nil
	}
	digests := map[string]func() hash.Hash{"sha256": sha256.New, "sha224": sha256.New224, "sha384": sha512.New384, "sha512": sha512.New,
		"sha3-256": func() hash.Hash { return sha3.New256() }, "sha3-512": func() hash.Hash { return sha3.New512() }}
	if h := digests[strings.TrimPrefix(c.Action, "hmac-")]; h != nil {
		d := h()
		if strings.HasPrefix(c.Action, "hmac-") {
			b, e := key()
			if e != nil {
				return nil, e
			}
			d = hmac.New(h, b)
		}
		d.Write(data)
		return finish(d.Sum(nil), "hex")
	}
	switch c.Action {
	case "hkdf-sha256", "hkdf-sha512", "pbkdf2-sha256", "pbkdf2-sha512":
		b, e := key()
		if e != nil {
			return nil, e
		}
		n := c.KeyLength
		if n == 0 {
			n = 32
		}
		if n < 1 || n > 4096 {
			return nil, errors.New("expected 1..4096 output bytes")
		}
		var out []byte
		algo, h, _ := strings.Cut(c.Action, "-")
		if algo == "hkdf" {
			out, e = hkdf.Key(digests[h], b, []byte(c.Salt), c.Info, n)
		} else {
			if len(c.Salt) < 8 || c.Iterations < 1 || c.Iterations > 2000000 || n > 128 {
				return nil, errors.New("PBKDF2 expects at least 8 salt bytes, 1..2000000 iterations and at most 128 output bytes")
			}
			out, e = pbkdf2.Key(digests[h], string(b), []byte(c.Salt), c.Iterations, n)
		}
		if e != nil {
			return nil, e
		}
		return finish(out, "base64")
	case "aes-gcm-encrypt", "aes-gcm-decrypt", "rsa-oaep-encrypt", "rsa-oaep-decrypt":
		if strings.HasPrefix(c.Action, "aes-") {
			k, e := key()
			if e != nil {
				return nil, e
			}
			c.Key = base64.StdEncoding.EncodeToString(k)
		}
		c.Body = string(data)
		if decrypt {
			c.Body = base64.StdEncoding.EncodeToString(data)
		}
		raw, e := transform(c)
		if e != nil {
			return nil, e
		}
		if decrypt {
			return finish([]byte(raw), "utf8")
		}
		buf, e := base64.StdEncoding.DecodeString(raw)
		if e != nil {
			return nil, e
		}
		return finish(buf, "base64")
	}
	return nil, errors.New("unsupported operation")
}
