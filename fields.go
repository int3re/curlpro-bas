package main

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"mime"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	cp "github.com/curlpro/curlpro"
	"golang.org/x/net/html/charset"
)

func applyRequestOptions(r *cp.Request, c command) error {
	if c.ConnectTimeout < 0 || c.ConnectTimeout > 3600 || c.ResponseTimeout < 0 || c.ResponseTimeout > 3600 {
		return errors.New("request timeouts must be 0 (inherit) or 1..3600 seconds")
	}
	if c.ConnectTimeout > 0 {
		d := time.Duration(c.ConnectTimeout) * time.Second
		r.ConnectTimeout = &d
	}
	if c.ResponseTimeout > 0 {
		d := time.Duration(c.ResponseTimeout) * time.Second
		r.ResponseTimeout = &d
	}
	if c.UseProxy != nil && !*c.UseProxy {
		direct := ""
		r.Proxy = &direct
	}
	r.Cookies = c.UseCookies
	r.SessionHeaders = c.UseHeaders
	r.FollowRedirects = c.Follow
	if c.ContentType != "" {
		if !validHeader("Content-Type", c.ContentType) {
			return errors.New("invalid Content-Type")
		}
		if r.Headers == nil {
			r.Headers = make(map[string]string)
		}
		// parseHeaders canonicalizes names. The user's explicit header wins
		// over a default suggested by the POST form.
		if _, exists := r.Headers["Content-Type"]; !exists {
			r.Headers["Content-Type"] = c.ContentType
		}
	}
	return nil
}

// Keep the bytes of a response in its existing Go string, even when the JSON
// returned to BAS had to replace invalid UTF-8. Repeated reads are independent.
func (v *client) decodedContent(label string) (string, error) {
	body, _ := v.last["body"].(string)
	label = strings.ToLower(strings.TrimSpace(label))
	if label == "base64" {
		if v.lastBase64 {
			return body, nil
		}
		return base64.StdEncoding.EncodeToString([]byte(body)), nil
	}
	if v.lastBase64 {
		raw, err := base64.StdEncoding.DecodeString(body)
		if err != nil {
			return "", err
		}
		body = string(raw)
	}
	if label == "auto" {
		label = "utf-8"
		headers, _ := v.last["headers"].(map[string][]string)
		for name, values := range headers {
			if strings.EqualFold(name, "Content-Type") && len(values) > 0 {
				if _, params, err := mime.ParseMediaType(values[0]); err == nil && params["charset"] != "" {
					label = strings.ToLower(params["charset"])
				}
				break
			}
		}
	}
	if label == "utf-8" || label == "utf8" {
		if !utf8.ValidString(body) {
			return "", errors.New("response is not UTF-8, choose its character set or Base64")
		}
		return strings.TrimPrefix(body, "\ufeff"), nil
	}
	encoding, _ := charset.Lookup(label)
	if encoding == nil {
		return "", errors.New("unknown response encoding")
	}
	return encoding.NewDecoder().String(body)
}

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
