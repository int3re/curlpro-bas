package main

import (
	"bytes"
	"crypto"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"strings"
)

func (c command) keyPair() (result, error) {
	var pub, priv any
	var err error
	if c.Action == "ed25519-generate" {
		pub, priv, err = ed25519.GenerateKey(rand.Reader)
	} else {
		bits := c.KeyLength
		if bits == 0 {
			bits = 2048
		}
		if bits != 2048 && bits != 3072 && bits != 4096 {
			return nil, errors.New("choose 2048, 3072 or 4096 RSA bits")
		}
		if c.KeyFormat != "" && c.KeyFormat != "auto" && c.KeyFormat != "pkcs8" && c.KeyFormat != "pkcs1" {
			return nil, errors.New("expected pkcs8 or pkcs1")
		}
		key, e := rsa.GenerateKey(rand.Reader, bits)
		if e != nil {
			return nil, e
		}
		if c.KeyFormat == "pkcs1" {
			return pemPair("RSA ", x509.MarshalPKCS1PublicKey(&key.PublicKey), x509.MarshalPKCS1PrivateKey(key)), nil
		}
		pub, priv = &key.PublicKey, key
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
	return pemPair("", public, private), nil
}

func pemPair(prefix string, public, private []byte) result {
	return result{"value": true,
		"publickey":  string(pem.EncodeToMemory(&pem.Block{Type: prefix + "PUBLIC KEY", Bytes: public})),
		"privatekey": string(pem.EncodeToMemory(&pem.Block{Type: prefix + "PRIVATE KEY", Bytes: private}))}
}

// Accept a single PEM block, or DER bytes in the selected transport encoding.
// Never return parser errors containing the original key or untrusted text.
func (c command) keyDER() ([]byte, error) {
	switch c.KeyEncoding {
	case "", "auto", "pem", "utf8":
		block, rest := pem.Decode([]byte(c.Key))
		if block == nil || len(bytes.TrimSpace(rest)) != 0 || len(block.Headers) != 0 {
			return nil, errors.New("expected a single unencrypted PEM key")
		}
		return block.Bytes, nil
	default:
		return c.secretBytes()
	}
}

func (c command) privateKey() (any, error) {
	der, err := c.keyDER()
	if err != nil {
		return nil, err
	}
	pk, err := x509.ParsePKCS8PrivateKey(der)
	if err != nil {
		pk, err = x509.ParsePKCS1PrivateKey(der)
		if err != nil {
			return nil, errors.New("expected a PKCS#8 private key or PKCS#1 RSA private key")
		}
	}
	switch k := pk.(type) {
	case *rsa.PrivateKey:
		if strings.HasPrefix(c.Action, "rsa-") && k.N.BitLen() >= 2048 {
			return k, nil
		}
	case ed25519.PrivateKey:
		if strings.HasPrefix(c.Action, "ed25519-") {
			return k, nil
		}
	}
	return nil, errors.New("wrong private key type or RSA key smaller than 2048 bits")
}

func (c command) publicKey() (any, error) {
	der, err := c.keyDER()
	if err != nil {
		return nil, err
	}
	pub, err := x509.ParsePKIXPublicKey(der)
	if err != nil {
		pub, err = x509.ParsePKCS1PublicKey(der)
		if err != nil {
			return nil, errors.New("expected an SPKI public key or PKCS#1 RSA public key")
		}
	}
	switch k := pub.(type) {
	case *rsa.PublicKey:
		if strings.HasPrefix(c.Action, "rsa-") && k.N.BitLen() >= 2048 {
			return k, nil
		}
	case ed25519.PublicKey:
		if strings.HasPrefix(c.Action, "ed25519-") {
			return k, nil
		}
	}
	return nil, errors.New("wrong public key type or RSA key smaller than 2048 bits")
}

func (c command) rsaHash() (crypto.Hash, error) {
	switch c.HashAlgorithm {
	case "", "auto", "sha256":
		return crypto.SHA256, nil
	case "sha384":
		return crypto.SHA384, nil
	case "sha512":
		return crypto.SHA512, nil
	}
	return 0, errors.New("RSA expects sha256, sha384 or sha512")
}

func (c command) oaep(data []byte, decrypt bool) (result, error) {
	h, err := c.rsaHash()
	if err != nil {
		return nil, err
	}
	if decrypt {
		key, e := c.privateKey()
		if e != nil {
			return nil, e
		}
		plaintext, e := rsa.DecryptOAEP(h.New(), nil, key.(*rsa.PrivateKey), data, nil)
		if e != nil {
			return nil, errors.New("cannot decrypt RSA-OAEP message")
		}
		return c.encoded(plaintext, "utf8")
	}
	pub, e := c.publicKey()
	if e != nil {
		return nil, e
	}
	ciphertext, e := rsa.EncryptOAEP(h.New(), rand.Reader, pub.(*rsa.PublicKey), data, nil)
	if e != nil {
		return nil, e
	}
	return c.encoded(ciphertext, "base64")
}

func (c command) signature(data []byte) (result, error) {
	format := c.SignatureEncoding
	if format == "" || format == "auto" {
		format = c.OutputEncoding
	}
	if format == "" || format == "auto" {
		format = "base64"
	}
	if format != "hex" && format != "base64" && format != "base64url" {
		return nil, errors.New("signatures use hex, base64 or base64url")
	}
	var h crypto.Hash
	var digest []byte
	var err error
	if strings.HasPrefix(c.Action, "rsa-") {
		h, err = c.rsaHash()
		if err != nil {
			return nil, err
		}
		d := h.New()
		d.Write(data)
		digest = d.Sum(nil)
	}
	if strings.HasSuffix(c.Action, "-sign") {
		pk, err := c.privateKey()
		if err != nil {
			return nil, err
		}
		var sig []byte
		switch k := pk.(type) {
		case ed25519.PrivateKey:
			sig = ed25519.Sign(k, data)
		case *rsa.PrivateKey:
			if c.Action == "rsa-pkcs1-sign" {
				sig, err = rsa.SignPKCS1v15(rand.Reader, k, h, digest)
			} else {
				sig, err = rsa.SignPSS(rand.Reader, k, h, digest, nil)
			}
		}
		if err != nil {
			return nil, err
		}
		text, err := encodeField(sig, format, "base64")
		if err != nil {
			return nil, err
		}
		return result{"value": text}, nil
	}
	pub, err := c.publicKey()
	if err != nil {
		return nil, err
	}
	sig, err := decodeField(c.Signature, format)
	if err != nil {
		return nil, errors.New("invalid signature encoding")
	}
	var verified bool
	switch k := pub.(type) {
	case ed25519.PublicKey:
		verified = ed25519.Verify(k, data, sig)
	case *rsa.PublicKey:
		if c.Action == "rsa-pkcs1-verify" {
			verified = rsa.VerifyPKCS1v15(k, h, digest, sig) == nil
		} else {
			verified = rsa.VerifyPSS(k, h, digest, sig, nil) == nil
		}
	}
	return result{"value": verified}, nil
}
