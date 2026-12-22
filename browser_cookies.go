package main

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	cp "github.com/curlpro/curlpro"
)

type browserCookieFields struct {
	AllCookies bool
	CookieMode string
}

type browserCookie struct {
	Name, Value, Domain, Path string
	Expires                   *float64
	Session, HostOnly         *bool
	Secure, HTTPOnly          bool
	SameSite                  string
	PartitionKey              json.RawMessage
	PartitionKeyOpaque        *bool
}

func browserPartition(raw json.RawMessage, opaque *bool) (*cp.CookiePartitionKey, error) {
	// CDP emits this optional field only for a non-serializable key.
	// false denotes a nonce-based partition with a non-opaque site;
	// true denotes an opaque site. Absence, not false, means ordinary.
	if opaque != nil && (*opaque || len(bytes.TrimSpace(raw)) == 0 || bytes.Equal(bytes.TrimSpace(raw), []byte("null"))) {
		// CDP does not export the nonce or identity of an opaque partition.
		// Give each record a fresh isolated identity; never merge unrelated
		// contexts using only the presence/value of the flag. The full record can be saved
		// and restored, but is not eligible for automatic request selection.
		var id [16]byte
		if _, err := rand.Read(id[:]); err != nil {
			return nil, errors.New("cannot allocate opaque cookie context")
		}
		return &cp.CookiePartitionKey{OpaqueID: "browser-" + hex.EncodeToString(id[:]), HasCrossSiteAncestor: true}, nil
	}
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || bytes.Equal(raw, []byte("null")) {
		return nil, nil
	}
	var site string
	cross := false
	if json.Unmarshal(raw, &site) != nil {
		var key struct {
			TopLevelSite         string
			HasCrossSiteAncestor bool
		}
		if json.Unmarshal(raw, &key) != nil || key.TopLevelSite == "" {
			return nil, errors.New("invalid cookie partition")
		}
		cross = key.HasCrossSiteAncestor
		site = key.TopLevelSite
	}
	if site == "" {
		return nil, nil
	}
	u, err := url.Parse(site)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return nil, errors.New("invalid cookie partition site")
	}
	return &cp.CookiePartitionKey{TopLevelSite: site, HasCrossSiteAncestor: cross}, nil
}

func parseBrowserCookies(data string) ([]cp.Cookie, int, error) {
	raw := bytes.TrimSpace([]byte(data))
	var items []browserCookie
	if len(raw) > 0 && raw[0] == '{' {
		var export struct{ Cookies json.RawMessage }
		if json.Unmarshal(raw, &export) != nil {
			return nil, 0, errors.New("invalid BAS cookie export")
		}
		raw = bytes.TrimSpace(export.Cookies)
	}
	if len(raw) == 0 || raw[0] != '[' || json.Unmarshal(raw, &items) != nil {
		return nil, 0, errors.New("expected a BAS cookie array or an object containing cookies")
	}
	cookies := make([]cp.Cookie, 0, len(items))
	expired := 0
	now := time.Now().Unix()
	for i, b := range items {
		invalid := func(reason string) ([]cp.Cookie, int, error) {
			return nil, 0, fmt.Errorf("browser cookie %d: %s", i+1, reason)
		}
		host := strings.TrimPrefix(b.Domain, ".")
		if b.Name == "" || host == "" || strings.ContainsAny(host, "/\\ \t\r\n@?#") {
			return invalid("invalid name or domain")
		}
		if b.Path == "" {
			b.Path = "/"
		}
		if !strings.HasPrefix(b.Path, "/") {
			return invalid("invalid path")
		}
		// Chromium can preserve the optional RFC 6265 quoting from Set-Cookie,
		// including value "" for an empty cookie. The core expects the value
		// without the surrounding wire-format quotes.
		if len(b.Value) >= 2 && b.Value[0] == '"' && b.Value[len(b.Value)-1] == '"' {
			b.Value = b.Value[1 : len(b.Value)-1]
		}
		h := http.Cookie{Name: b.Name, Value: b.Value, Domain: b.Domain, Path: b.Path}
		if h.Valid() != nil {
			return invalid("invalid cookie attributes")
		}
		site := strings.ToLower(b.SameSite)
		switch site {
		case "", "unspecified":
			b.SameSite = ""
		case "none", "no_restriction":
			b.SameSite = "None"
		case "lax":
			b.SameSite = "Lax"
		case "strict":
			b.SameSite = "Strict"
		default:
			return invalid("invalid SameSite")
		}
		partition, err := browserPartition(b.PartitionKey, b.PartitionKeyOpaque)
		if err != nil {
			return invalid(err.Error())
		}
		hostOnly := !strings.HasPrefix(b.Domain, ".")
		if b.HostOnly != nil {
			hostOnly = *b.HostOnly
		}
		if net.ParseIP(host) != nil {
			hostOnly = true
		}
		var expiry int64
		if b.Expires != nil && (b.Session == nil || !*b.Session) && *b.Expires >= 0 {
			if math.IsNaN(*b.Expires) || math.IsInf(*b.Expires, 0) || *b.Expires > 253402300799 {
				return invalid("invalid expiry")
			}
			expiry = int64(*b.Expires)
			if expiry <= now {
				expired++
				continue
			}
		}
		c := cp.Cookie{Name: b.Name, Value: b.Value, Domain: b.Domain, Path: b.Path,
			Expires: expiry, Secure: b.Secure, HTTPOnly: b.HTTPOnly, HostOnly: hostOnly, SameSite: b.SameSite, PartitionKey: partition}
		var legacy string
		if b.PartitionKeyOpaque == nil && partition != nil && json.Unmarshal(b.PartitionKey, &legacy) == nil {
			c.Partition, c.PartitionKey = partition.TopLevelSite, nil
		}
		cookies = append(cookies, c)
	}
	return cookies, expired, nil
}

func (v *client) importBrowserCookies(c command) (result, error) {
	if c.CookieMode != "" && c.CookieMode != "merge" && c.CookieMode != "replace" {
		return nil, errors.New("expected merge or replace for browser cookies")
	}
	// Parse the entire export before changing anything. Error text and the
	// result expose counts and attribute problems, never cookie values.
	cookies, expired, err := parseBrowserCookies(c.Page)
	if err != nil {
		return nil, err
	}
	if v.config.Cookies != nil && !*v.config.Cookies {
		return nil, errors.New("enable cookies in client Settings before importing")
	}
	if c.CookieMode == "replace" {
		if err = v.session.ClearCookies(); err != nil {
			return nil, errors.New("could not clear the client cookie jar")
		}
	}
	if err = v.session.SetCookies(cookies); err != nil {
		return nil, errors.New("could not import browser cookies")
	}
	partitioned, opaque := 0, 0
	for _, c := range cookies {
		if c.PartitionKey != nil || c.Partition != "" {
			partitioned++
			if c.PartitionKey != nil && c.PartitionKey.OpaqueID != "" {
				opaque++
			}
		}
	}
	return result{"count": len(cookies), "expired": expired, "partitioned": partitioned, "opaque": opaque}, nil
}
