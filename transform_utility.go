package main

import (
	"crypto/md5"
	"crypto/rand"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"math/big"
	"strings"
)

// RFC 9562 §6.6. Named UUIDs are identifiers only. The legacy hashes
// required for the v3/v5 formats are not exposed as digest or HMAC choices.
var uuidNamespaces = map[string]string{
	"dns":  "6ba7b810-9dad-11d1-80b4-00c04fd430c8",
	"url":  "6ba7b811-9dad-11d1-80b4-00c04fd430c8",
	"oid":  "6ba7b812-9dad-11d1-80b4-00c04fd430c8",
	"x500": "6ba7b814-9dad-11d1-80b4-00c04fd430c8",
}

func uuidString(buf []byte, version byte) string {
	buf[6] = buf[6]&15 | version<<4
	buf[8] = buf[8]&63 | 128
	return fmt.Sprintf("%x-%x-%x-%x-%x", buf[:4], buf[4:6], buf[6:8], buf[8:10], buf[10:16])
}

func (c command) namedUUID(data []byte) (result, error) {
	ns := strings.ToLower(strings.TrimSpace(c.UUIDNamespace))
	if ns == "" {
		ns = "dns"
	}
	if known := uuidNamespaces[ns]; known != "" {
		ns = known
	}
	invalid := errors.New("expected a namespace UUID or dns, url, oid, x500")
	if len(ns) != 36 || ns[8] != '-' || ns[13] != '-' || ns[18] != '-' || ns[23] != '-' {
		return nil, invalid
	}
	id, err := hex.DecodeString(strings.ReplaceAll(ns, "-", ""))
	if err != nil || len(id) != 16 {
		return nil, invalid
	}
	var d hash.Hash
	var version byte
	if c.Action == "uuid-v3" {
		d, version = md5.New(), 3
	} else {
		d, version = sha1.New(), 5
	}
	if _, err := d.Write(id); err != nil {
		return nil, err
	}
	if _, err := d.Write(data); err != nil {
		return nil, err
	}
	return result{"value": uuidString(d.Sum(nil), version)}, nil
}

func (c command) randomValue() (result, error) {
	switch c.Action {
	case "random-int":
		// BAS stores numbers as JavaScript doubles. Neither endpoint may
		// exceed its exact integer range. The inclusive difference fits int64.
		const maxExact = 1<<53 - 1
		if c.RandomMin < -maxExact || c.RandomMax > maxExact || c.RandomMin > c.RandomMax {
			return nil, errors.New("expected an ordered range of exact BAS integers")
		}
		n, e := rand.Int(rand.Reader, big.NewInt(c.RandomMax-c.RandomMin+1))
		if e != nil {
			return nil, e
		}
		return result{"value": n.Int64() + c.RandomMin}, nil
	case "uuid-v4":
		buf := make([]byte, 16)
		if _, err := rand.Read(buf); err != nil {
			return nil, err
		}
		return result{"value": uuidString(buf, 4)}, nil
	}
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
		return c.encoded([]byte(buf.String()), "utf8")
	}
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return nil, err
	}
	return c.encoded(buf, "base64")
}
