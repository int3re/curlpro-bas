package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
)

func proxyAddress(c command) (string, error) {
	addr := strings.TrimSpace(c.Proxy)
	if addr == "" {
		if c.ProxyLogin != "" || c.ProxyPassword != "" {
			return "", errors.New("missing proxy URL")
		}
		return "", nil
	}
	if !strings.Contains(addr, "://") {
		scheme := c.ProxyType
		if scheme == "" || scheme == "auto" {
			scheme = "http"
		}
		addr = scheme + "://" + addr
	}
	u, err := url.Parse(addr)
	if err != nil || u.Hostname() == "" || (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" {
		return "", errors.New("invalid proxy URL")
	}
	if c.ProxyType != "" && c.ProxyType != "auto" {
		u.Scheme = c.ProxyType
	}
	switch u.Scheme {
	case "http", "https", "socks5":
	default:
		return "", errors.New("expected http, https or socks5 proxy")
	}
	if c.ProxyLogin != "" || c.ProxyPassword != "" {
		if c.ProxyLogin == "" {
			return "", errors.New("missing proxy login")
		}
		u.User = url.UserPassword(c.ProxyLogin, c.ProxyPassword)
	}
	return u.String(), nil
}

// Parse the whole list before mutating session headers.
func parseHeaders(text string) (map[string]string, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil, nil
	}
	fields := map[string]string{}
	invalid := errors.New("expected JSON with string values or one Name: Value per line")
	if strings.HasPrefix(text, "{") {
		var pairs map[string]*string
		if json.Unmarshal([]byte(text), &pairs) != nil || pairs == nil {
			return nil, invalid
		}
		for k, v := range pairs {
			if v == nil || !validHeader(k, *v) {
				return nil, invalid
			}
			name := http.CanonicalHeaderKey(k)
			if _, exists := fields[name]; exists {
				return nil, errors.New("duplicate header name")
			}
			fields[name] = *v
		}
	} else {
		for _, line := range strings.Split(text, "\n") {
			if strings.TrimSpace(line) == "" {
				continue
			}
			k, v, ok := strings.Cut(strings.TrimSuffix(line, "\r"), ":")
			k = strings.TrimSpace(k)
			v = strings.Trim(v, " \t")
			if !ok || !validHeader(k, v) {
				return nil, invalid
			}
			fields[http.CanonicalHeaderKey(k)] = v
		}
	}
	return fields, nil
}
