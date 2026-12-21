package main

import (
	"crypto/hkdf"
	"crypto/pbkdf2"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"encoding/hex"
	"hash"
	"regexp"
	"strings"
	"testing"
	"unicode/utf8"
)

func transformOK(t *testing.T, c command) result {
	t.Helper()
	r, err := transformResult(c)
	if err != nil {
		t.Fatalf("%s failed: %v", c.Action, err)
	}
	return r
}

func TestTransformSignatures(t *testing.T) {
	for _, family := range []string{"ed25519", "rsa"} {
		t.Run(family, func(t *testing.T) {
			pair := transformOK(t, command{Action: family + "-generate"})
			pub, priv := pair["publickey"].(string), pair["privatekey"].(string)
			if pair["value"] != true || !strings.HasPrefix(pub, "-----BEGIN PUBLIC KEY-----") || !strings.HasPrefix(priv, "-----BEGIN PRIVATE KEY-----") {
				t.Fatal("expected a PEM key pair")
			}
			algorithm := family
			if family == "rsa" {
				algorithm = "rsa-pss"
			}
			for _, format := range []string{"auto", "hex", "base64url"} {
				c := command{Action: algorithm + "-sign", Body: "Пример BAS", Key: priv}
				c.OutputEncoding = format
				c.Signature = transformOK(t, c)["value"].(string)
				c.Action, c.Key = algorithm+"-verify", pub
				if transformOK(t, c)["value"] != true {
					t.Fatal("valid signature rejected")
				}
				c.Body = "Другое сообщение"
				if transformOK(t, c)["value"] != false {
					t.Fatal("message mismatch accepted")
				}
			}
			if family == "rsa" {
				checkBinaryCipher(t, "rsa-oaep", pub, priv, "pem")
			}
		})
	}
}

func checkBinaryCipher(t *testing.T, algorithm, encryptKey, decryptKey, keyEncoding string) {
	t.Helper()
	const binary = "00ff804201"
	encrypt := command{Action: algorithm + "-encrypt", Key: encryptKey, Body: binary}
	encrypt.KeyEncoding, encrypt.InputEncoding, encrypt.OutputEncoding = keyEncoding, "hex", "base64url"
	decrypt := command{Action: algorithm + "-decrypt", Key: decryptKey, Body: transformOK(t, encrypt)["value"].(string)}
	decrypt.KeyEncoding, decrypt.InputEncoding, decrypt.OutputEncoding = keyEncoding, "base64url", "hex"
	if transformOK(t, decrypt)["value"] != binary {
		t.Fatal("binary data changed")
	}
	decrypt.OutputEncoding = "base64"
	if transformOK(t, decrypt)["value"] != base64.StdEncoding.EncodeToString([]byte{0, 255, 128, 66, 1}) {
		t.Fatal("invalid Base64 output")
	}
	decrypt.OutputEncoding = "auto"
	if _, err := transformResult(decrypt); err == nil {
		t.Fatal("binary data accepted as text")
	}
}

func TestTransformEncodings(t *testing.T) {
	key := strings.Repeat("3a", 32)
	checkBinaryCipher(t, "aes-gcm", key, key, "hex")
	c := command{Action: "convert", Body: "fbff"}
	c.InputEncoding, c.OutputEncoding = "hex", "base64url"
	if transformOK(t, c)["value"] != "-_8" {
		t.Fatal("expected unpadded URL-safe encoding")
	}
	c.Body, c.InputEncoding, c.OutputEncoding = "-_8=", "base64url", "hex"
	if transformOK(t, c)["value"] != "fbff" {
		t.Fatal("URL-safe decoding failed")
	}
	c.Body = "**"
	if _, err := transformResult(c); err == nil {
		t.Fatal("invalid Base64 accepted")
	}
}

func TestTransformKDF(t *testing.T) {
	for name, h := range map[string]func() hash.Hash{"sha256": sha256.New, "sha512": sha512.New} {
		secret := []byte("example key")
		c := command{Action: "hkdf-" + name, Key: hex.EncodeToString(secret), Info: "test context", Salt: "local test salt"}
		c.KeyLength, c.Iterations, c.KeyEncoding, c.OutputEncoding = 48, 2048, "hex", "base64url"
		expected, err := hkdf.Key(h, secret, []byte(c.Salt), c.Info, c.KeyLength)
		if err != nil || transformOK(t, c)["value"] != base64.RawURLEncoding.EncodeToString(expected) {
			t.Fatalf("HKDF %s mismatch", name)
		}
		c.Action = "pbkdf2-" + name
		c.Key, c.KeyEncoding, c.OutputEncoding = string(secret), "utf8", "hex"
		expected, err = pbkdf2.Key(h, c.Key, []byte(c.Salt), c.Iterations, c.KeyLength)
		if err != nil || transformOK(t, c)["value"] != hex.EncodeToString(expected) {
			t.Fatalf("PBKDF2 %s mismatch", name)
		}
		c.Iterations = 0
		if _, err := transformResult(c); err == nil {
			t.Fatal("missing iteration count accepted")
		}
	}
}

func TestTransformRandomFormats(t *testing.T) {
	c := command{Action: "random-string"}
	c.Alphabet, c.RandomSize = "аБв🙂", 64
	value := transformOK(t, c)["value"].(string)
	if utf8.RuneCountInString(value) != c.RandomSize || strings.Trim(value, c.Alphabet) != "" {
		t.Fatal("expected requested character count and alphabet")
	}
	c.Action = "random-bytes"
	b, err := base64.StdEncoding.DecodeString(transformOK(t, c)["value"].(string))
	if err != nil || len(b) != c.RandomSize {
		t.Fatal("invalid random byte count")
	}
	c.RandomSize = 4097
	if _, err := transformResult(c); err == nil {
		t.Fatal("oversized request accepted")
	}
	uuid := transformOK(t, command{Action: "uuid-v4"})["value"].(string)
	if !regexp.MustCompile("^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$").MatchString(uuid) {
		t.Fatal("invalid UUID version or variant")
	}
}
