package main

import (
	"bytes"
	"crypto"
	"crypto/hmac"
	"crypto/rsa"
	"crypto/sha3"
	"crypto/sha512"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/pem"
	"hash"
	"strings"
	"testing"

	"golang.org/x/crypto/chacha20poly1305"
	"golang.org/x/crypto/scrypt"
)

func TestTransformNamedIDsAndRange(t *testing.T) {
	// DNS namespace examples from RFC 9562, appendices A.2 and A.4.
	for action, want := range map[string]string{
		"uuid-v3": "5df41881-3aed-3515-88a7-2f4a814cf09e",
		"uuid-v5": "2ed6657d-e927-568b-95e1-2665a8aea6a2",
	} {
		c := command{Action: action, Body: "www.example.com"}
		for _, ns := range []string{"dns", "6BA7B810-9DAD-11D1-80B4-00C04FD430C8"} {
			c.UUIDNamespace = ns
			if transformOK(t, c)["value"] != want {
				t.Fatal("named UUID mismatch")
			}
		}
		c.UUIDNamespace = "custom"
		if _, err := transformResult(c); err == nil {
			t.Fatal("invalid namespace accepted")
		}
	}
	c := command{Action: "random-int", Body: "invalid hex"}
	c.InputEncoding = "hex" // hidden input must not affect random generation
	c.RandomMin, c.RandomMax = -21, -21
	if transformOK(t, c)["value"] != int64(-21) {
		t.Fatal("single-value range")
	}
	c.RandomMax = 12
	for i := 0; i < 32; i++ {
		v := transformOK(t, c)["value"].(int64)
		if v < c.RandomMin || v > c.RandomMax {
			t.Fatal("random integer out of range")
		}
	}
	for _, bad := range [][2]int64{{42, 2}, {-1 << 53, -1}, {0, 1 << 53}} {
		c.RandomMin, c.RandomMax = bad[0], bad[1]
		if _, err := transformResult(c); err == nil {
			t.Fatal("invalid range accepted")
		}
	}
}

func TestTransformDigestFormats(t *testing.T) {
	const text = "Привет BAS"
	for name, h := range map[string]func() hash.Hash{
		"sha3-224":   func() hash.Hash { return sha3.New224() },
		"sha3-384":   func() hash.Hash { return sha3.New384() },
		"sha512-224": sha512.New512_224, "sha512-256": sha512.New512_256,
	} {
		c := command{Action: name, Body: text}
		d := h()
		d.Write([]byte(text))
		if transformOK(t, c)["value"] != hex.EncodeToString(d.Sum(nil)) {
			t.Fatalf("digest mismatch: %s", name)
		}
		c.Action, c.Key, c.KeyEncoding = "hmac-"+name, "test input", "utf8"
		d = hmac.New(h, []byte(c.Key))
		d.Write([]byte(text))
		if transformOK(t, c)["value"] != hex.EncodeToString(d.Sum(nil)) {
			t.Fatalf("HMAC mismatch: %s", name)
		}
	}
	for name, fn := range map[string]func([]byte, int) []byte{"shake128": sha3.SumSHAKE128, "shake256": sha3.SumSHAKE256} {
		c := command{Action: name, Body: text}
		c.DigestLength, c.OutputEncoding = 73, "base64url"
		if transformOK(t, c)["value"] != base64.RawURLEncoding.EncodeToString(fn([]byte(text), 73)) {
			t.Fatalf("XOF mismatch: %s", name)
		}
		c.DigestLength = 4097
		if _, err := transformResult(c); err == nil {
			t.Fatal("oversized digest accepted")
		}
	}
}

func TestTransformAuthenticatedCiphers(t *testing.T) {
	key := bytes.Repeat([]byte{0x78}, 32)
	for _, name := range []string{"chacha20-poly1305", "xchacha20-poly1305"} {
		t.Run(name, func(t *testing.T) {
			keyHex := hex.EncodeToString(key)
			checkBinaryCipher(t, name, keyHex, keyHex, "hex")
			constructor := chacha20poly1305.New
			if name == "xchacha20-poly1305" {
				constructor = chacha20poly1305.NewX
			}
			aead, err := constructor(key)
			if err != nil {
				t.Fatal(err)
			}
			c := command{Action: name + "-encrypt", Key: keyHex, Body: "данные", Info: "ff0102"}
			c.KeyEncoding, c.InfoEncoding = "hex", "hex"
			sealed := transformOK(t, c)["value"].(string)
			wire, err := base64.StdEncoding.DecodeString(sealed)
			n := aead.NonceSize()
			if err != nil || len(wire) != n+len(c.Body)+aead.Overhead() {
				t.Fatal("unexpected message layout")
			}
			msg, err := aead.Open(nil, wire[:n], wire[n:], []byte{255, 1, 2})
			if err != nil || string(msg) != c.Body {
				t.Fatal("library interoperability failed")
			}
			c.Action, c.Body, c.Info = name+"-decrypt", sealed, "ff0103"
			if _, err := transformResult(c); err == nil {
				t.Fatal("wrong context accepted")
			}
			c.Body = "YQ=="
			if _, err := transformResult(c); err == nil {
				t.Fatal("incomplete message accepted")
			}
		})
	}
}

func TestTransformScryptLimits(t *testing.T) {
	c := command{Action: "scrypt", Key: "test input", Salt: "0001020304050607", Body: "ignored"}
	c.KeyEncoding, c.SaltEncoding, c.InputEncoding = "utf8", "hex", "hex"
	c.ScryptN, c.ScryptR, c.ScryptP, c.ScryptMaxMemory, c.KeyLength = 1024, 8, 2, 8, 48
	ref, err := scrypt.Key([]byte(c.Key), []byte{0, 1, 2, 3, 4, 5, 6, 7}, 1024, 8, 2, 48)
	if err != nil || transformOK(t, c)["value"] != base64.StdEncoding.EncodeToString(ref) {
		t.Fatal("scrypt mismatch")
	}
	for _, p := range []struct{ n, r, p, limit int }{
		{1023, 8, 1, 8}, {1024, 8, 1, 1}, {1024, -1, 1, 8}, {1024, 8, 17, 8}, {1024, 8, 1, 257}, {131072, 8, 3, 256},
	} {
		c.ScryptN, c.ScryptR, c.ScryptP, c.ScryptMaxMemory = p.n, p.r, p.p, p.limit
		if _, err := transformResult(c); err == nil {
			t.Fatal("invalid scrypt parameters accepted")
		}
	}
	if scryptInUse.Load() != 0 {
		t.Fatal("scrypt buffers still reserved")
	}
}

func TestTransformPKCS1KeysAndSignatures(t *testing.T) {
	c := command{Action: "rsa-generate"}
	c.KeyFormat = "pkcs1"
	pair := transformOK(t, c)
	pubText, privText := pair["publickey"].(string), pair["privatekey"].(string)
	pubBlock, _ := pem.Decode([]byte(pubText))
	privBlock, _ := pem.Decode([]byte(privText))
	if pubBlock == nil || pubBlock.Type != "RSA PUBLIC KEY" || privBlock == nil || privBlock.Type != "RSA PRIVATE KEY" {
		t.Fatal("unexpected PEM labels")
	}
	pub, err := x509.ParsePKCS1PublicKey(pubBlock.Bytes)
	if err != nil {
		t.Fatal("invalid PKCS#1 public key")
	}
	checkBinaryCipher(t, "rsa-oaep", pubText, privText, "pem")
	c = command{Action: "rsa-pkcs1-sign", Key: base64.StdEncoding.EncodeToString(privBlock.Bytes), Body: "example"}
	c.KeyEncoding, c.SignatureEncoding, c.HashAlgorithm = "base64", "hex", "sha384"
	c.OutputEncoding = "base64url" // explicit signature encoding takes precedence
	c.Signature = transformOK(t, c)["value"].(string)
	sig, err := hex.DecodeString(c.Signature)
	digest := sha512.Sum384([]byte(c.Body))
	if err != nil || rsa.VerifyPKCS1v15(pub, crypto.SHA384, digest[:], sig) != nil {
		t.Fatal("RSA signature interoperability failed")
	}
	c.Action, c.KeyEncoding, c.Key = "rsa-pkcs1-verify", "hex", hex.EncodeToString(pubBlock.Bytes)
	if transformOK(t, c)["value"] != true {
		t.Fatal("valid signature rejected")
	}
	c.Body = "another example"
	if transformOK(t, c)["value"] != false {
		t.Fatal("wrong input accepted")
	}
	c.Action, c.KeyEncoding, c.Key = "rsa-oaep-encrypt", "auto", pubText
	c.HashAlgorithm = "sha512"
	sealed := transformOK(t, c)["value"].(string)
	c.Action, c.Key, c.Body = "rsa-oaep-decrypt", privText, sealed
	c.InputEncoding, c.OutputEncoding = "base64url", "auto"
	if transformOK(t, c)["value"] != "another example" {
		t.Fatal("RSA-OAEP SHA-512 round trip")
	}
	c.Action, c.Key, c.InputEncoding = "rsa-pss-sign", "sensitive-placeholder", "utf8"
	if _, err := transformResult(c); err == nil || strings.Contains(err.Error(), c.Key) {
		t.Fatal("invalid key error")
	}
}
