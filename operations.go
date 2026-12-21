package main

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/sha512"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"unicode/utf8"
)

// Keys are action inputs, never persisted in the BAS client state.
func transform(c command) (string, error) {
	b64 := base64.StdEncoding
	data := []byte(c.Body)
	switch c.Action {
	case "sha256":
		digest := sha256.Sum256(data)
		return hex.EncodeToString(digest[:]), nil
	case "sha512":
		digest := sha512.Sum512(data)
		return hex.EncodeToString(digest[:]), nil
	case "base64-encode":
		return b64.EncodeToString(data), nil
	case "base64-decode":
		return asText(b64.DecodeString(c.Body))
	case "random-32":
		buf := make([]byte, 32)
		if _, err := rand.Read(buf); err != nil {
			return "", err
		}
		return b64.EncodeToString(buf), nil
	case "rsa-oaep-encrypt", "rsa-oaep-decrypt":
		return rsaText(c)
	}
	key, err := b64.DecodeString(c.Key)
	if err != nil || len(key) == 0 {
		return "", errors.New("expected a Base64 key")
	}
	switch c.Action {
	case "hmac-sha256":
		mac := hmac.New(sha256.New, key)
		mac.Write(data)
		return hex.EncodeToString(mac.Sum(nil)), nil
	case "hkdf-sha256":
		material, err := hkdf.Key(sha256.New, key, []byte(c.Salt), c.Info, 32)
		if err != nil {
			return "", err
		}
		return b64.EncodeToString(material), nil
	case "aes-gcm-encrypt", "aes-gcm-decrypt":
		block, err := aes.NewCipher(key)
		if err != nil {
			return "", err
		}
		aead, err := cipher.NewGCMWithRandomNonce(block)
		if err != nil {
			return "", err
		}
		if c.Action == "aes-gcm-encrypt" {
			return b64.EncodeToString(aead.Seal(nil, nil, data, []byte(c.Info))), nil
		}
		msg, err := b64.DecodeString(c.Body)
		if err != nil {
			return "", err
		}
		return c.plaintext(aead.Open(nil, nil, msg, []byte(c.Info)))
	}
	return "", errors.New("unsupported operation")
}

func asText(data []byte, err error) (string, error) {
	if err != nil {
		return "", err
	}
	if !utf8.Valid(data) {
		return "", errors.New("expected UTF-8 data")
	}
	return string(data), nil
}

// transformResult encodes binary plaintext for the requested output format.
// The original text interface still rejects invalid UTF-8 before JSON encoding.
func (c command) plaintext(data []byte, err error) (string, error) {
	if err != nil {
		return "", err
	}
	switch c.OutputEncoding {
	case "hex", "base64", "base64url":
		return string(data), nil
	default:
		return asText(data, nil)
	}
}

func rsaText(c command) (string, error) {
	b, _ := pem.Decode([]byte(c.Key))
	if b == nil {
		return "", errors.New("expected a PEM key")
	}
	if c.Action == "rsa-oaep-encrypt" {
		pub, err := x509.ParsePKIXPublicKey(b.Bytes)
		if err != nil {
			return "", errors.New("expected a public key in SPKI format")
		}
		key, ok := pub.(*rsa.PublicKey)
		if !ok || key.Size() < 256 {
			return "", errors.New("expected an RSA public key of at least 2048 bits")
		}
		msg, err := rsa.EncryptOAEP(sha256.New(), rand.Reader, key, []byte(c.Body), nil)
		if err != nil {
			return "", err
		}
		return base64.StdEncoding.EncodeToString(msg), nil
	}
	pk, err := x509.ParsePKCS8PrivateKey(b.Bytes)
	if err != nil {
		return "", errors.New("expected a private key in PKCS#8 format")
	}
	key, ok := pk.(*rsa.PrivateKey)
	if !ok || key.Size() < 256 {
		return "", errors.New("expected an RSA private key of at least 2048 bits")
	}
	msg, err := base64.StdEncoding.DecodeString(c.Body)
	if err != nil {
		return "", err
	}
	return c.plaintext(rsa.DecryptOAEP(sha256.New(), nil, key, msg, nil))
}
