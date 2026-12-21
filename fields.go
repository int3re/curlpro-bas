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

type requestFields struct {
	InputValidCodes, InputValidBody, InputValidHeaders           string
	NotContainsCode, NotContainsBodyText, NotContainsHeadersText bool
	ContentNotEmpty, ContentAsJson, GetAllRedirectHeaders        bool
	ContentLengthLimit                                           int
	DelayPow, LogRetryErrors                                     bool
	ActionName, PostMode                                         string
}

// Earlier projects used Encoding for both the request and its response.
// An explicit response character set takes precedence over that default.
func (c command) responseAsBase64() bool {
	label := strings.TrimSpace(c.Charset)
	return strings.EqualFold(label, "base64") || (label == "" && c.Encoding == "base64")
}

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
func originalBody(out result, raw []byte, encoded bool) (string, error) {
	if raw != nil {
		return string(raw), nil
	}
	body, _ := out["body"].(string)
	if encoded {
		raw, err := base64.StdEncoding.DecodeString(body)
		return string(raw), err
	}
	return body, nil
}

func (v *client) decodedContent(label string) (string, error) {
	if v.lastBase64 && strings.EqualFold(strings.TrimSpace(label), "base64") {
		body, _ := v.last["body"].(string)
		return body, nil
	}
	body, err := originalBody(v.last, v.lastRaw, v.lastBase64)
	if err != nil {
		return "", err
	}
	headers, _ := v.last["headers"].(map[string][]string)
	return decodeContent(body, headers, label)
}

func decodeContent(body string, headers map[string][]string, label string) (string, error) {
	label = strings.ToLower(strings.TrimSpace(label))
	if label == "" {
		return body, nil
	}
	if label == "base64" {
		return base64.StdEncoding.EncodeToString([]byte(body)), nil
	}
	if label == "auto" {
		label = "utf-8"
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
	c.ProxyType = strings.ToLower(strings.TrimSpace(c.ProxyType))
	if c.ProxyType == "socks5a" {
		c.ProxyType = "socks5h"
	}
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
	case "socks5a":
		u.Scheme = "socks5h"
	case "http", "https", "socks5", "socks5h":
	default:
		return "", errors.New("expected HTTP, HTTPS, SOCKS5 or SOCKS5A proxy")
	}
	if c.ProxyLogin != "" || c.ProxyPassword != "" {
		if c.ProxyLogin == "" {
			return "", errors.New("missing proxy login")
		}
		u.User = url.UserPassword(c.ProxyLogin, c.ProxyPassword)
	}
	return u.String(), nil
}

// In the line editor "Name:" suppresses a field and "Name;" sends an empty
// value. JSON keeps its original semantics, including empty strings.
func headerEdits(text string) (map[string]string, []string, error) {
	text = strings.TrimSpace(text)
	if text == "" || strings.HasPrefix(text, "{") {
		h, err := parseHeaders(text)
		return h, nil, err
	}
	fields := make(map[string]string)
	removed := make(map[string]bool)
	for line := range strings.SplitSeq(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		name, value, colon := strings.Cut(line, ":")
		if !colon {
			var semicolon bool
			name, semicolon = strings.CutSuffix(name, ";")
			if !semicolon {
				return nil, nil, errors.New("expected Name: value, Name: or Name;")
			}
		}
		name = http.CanonicalHeaderKey(strings.TrimSpace(name))
		value = strings.Trim(value, " \t")
		if !validHeader(name, value) {
			return nil, nil, errors.New("invalid HTTP header")
		}
		if colon && value == "" {
			delete(fields, name)
			removed[name] = true
		} else {
			delete(removed, name)
			fields[name] = value
		}
	}
	var suppress []string
	for name := range removed {
		suppress = append(suppress, name)
	}
	return fields, suppress, nil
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
		edits, _, err := headerEdits(text)
		return edits, err
	}
	return fields, nil
}
