package main

import (
	"context"
	"embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	cp "github.com/curlpro/curlpro"
	"golang.org/x/net/http/httpguts"
)

//go:embed assets
var resources embed.FS

var version = "dev"

const defaultProfile = "chrome-158-windows"
const repo = "int3re/curlpro-bas"

var profiles = sync.OnceValues(func() ([]string, error) {
	names, err := cp.LoadProfilesFS(resources, "assets/profiles")
	if err == nil && !slices.Contains(names, defaultProfile) {
		err = errors.New("missing profiles: build with python scripts/build.py")
	}
	return names, err
})

type command struct {
	Op, Profile, Proxy, Method, URL, Headers, Body, Protocol, Encoding string
	ProxyType, ProxyLogin, ProxyPassword                               string
	DefaultHeaders                                                     *bool
	UseProxy, UseHeaders, UseCookies, Follow                           *bool
	ContentType, Charset                                               string
	FilePath, Match                                                    string
	Attempts, RetryDelay                                               int
	Rollback                                                           bool
	ResponseTimeout                                                    int
	ConnectTimeout, MaxRedirects, Limit                                int
	Name, Value, Text, Index, HeaderID, Snapshot, Mode                 string
	Action, Key, Salt, Info, Page, Origin                              string
	Timeout                                                            int
	Redirects                                                          *bool
}

type result map[string]any

type thread struct {
	mu      sync.Mutex
	closed  bool
	index   int
	clients [16]*client
}

type client struct {
	session    *cp.Session
	config     command
	last       result
	lastBase64 bool
	message    string
	socket     *cp.WebSocket
	snapshots  map[string][]cp.Cookie
}

func (t *thread) close() {
	for _, v := range t.clients {
		if v != nil {
			v.close()
		}
	}
}

func (v *client) close() {
	v.disconnect()
	if v.session != nil {
		v.session.Close()
	}
	v.session = nil
	v.last = nil
	v.message = ""
}

func (v *client) configure(c command) error {
	if c.Profile == "" {
		c.Profile = defaultProfile
	}
	if c.Timeout < 0 || c.Timeout > 3600 {
		return errors.New("timeout must be 0 (default) or 1..3600 seconds")
	}
	o := cp.DefaultOptions()
	if c.Timeout > 0 {
		o.Timeout = time.Duration(c.Timeout) * time.Second
	}
	if c.Redirects != nil {
		o.FollowRedirects = *c.Redirects
	}
	o.TrustEnv = false
	o.Proxy = c.Proxy
	if c.MaxRedirects < 0 || c.MaxRedirects > 100 || c.Limit < 0 || c.Limit > 64 || c.ConnectTimeout < 0 || c.ConnectTimeout > 3600 {
		return errors.New("invalid session limit")
	}
	if c.DefaultHeaders != nil {
		o.DefaultHeaders = *c.DefaultHeaders
	}
	if c.MaxRedirects != 0 {
		o.MaxRedirects = c.MaxRedirects
	}
	if c.ConnectTimeout != 0 {
		o.ConnectTimeout = time.Duration(c.ConnectTimeout) * time.Second
	}
	if c.Limit == 0 {
		c.Limit = 16
	}
	o.MaxResponseSize = int64(c.Limit) << 20
	next, err := cp.NewSession(c.Profile, o)
	if err != nil {
		return err
	}
	v.close()
	v.session = next
	v.config = command{Profile: c.Profile, Timeout: c.Timeout, Redirects: c.Redirects, Proxy: c.Proxy,
		DefaultHeaders: c.DefaultHeaders, MaxRedirects: c.MaxRedirects, ConnectTimeout: c.ConnectTimeout, Limit: c.Limit}
	return nil
}

func (t *thread) run(ctx context.Context, c command) (result, error) {
	names, err := profiles()
	if err != nil {
		return nil, err
	}
	switch c.Op {
	case "version":
		return result{"module": version, "core": cp.Version, "count": len(names)}, nil
	case "profiles":
		return result{"profiles": names}, nil
	case "updates":
		return checkUpdate(ctx)
	case "examples":
		return result{"link": "https://github.com/" + repo + "#примеры", "text": "GET https://example.com/ → [[CURLPRO_STATUS]], [[CURLPRO_CONTENT]]"}, nil
	case "client":
		if c.Index != "" {
			n, err := strconv.Atoi(c.Index)
			if err != nil || n < 0 || n >= len(t.clients) {
				return nil, errors.New("client index must be 0..15")
			}
			t.index = n
		}
		return result{"index": t.index}, nil
	case "crypt":
		s, e := transform(c)
		return result{"value": s}, e
	}
	if t.clients[t.index] == nil {
		t.clients[t.index] = &client{}
	}
	v := t.clients[t.index]
	out, err := v.execute(ctx, c)
	if err != nil {
		v.message = err.Error()
	}
	return out, err
}

func (v *client) execute(ctx context.Context, c command) (result, error) {
	switch c.Op {
	case "reset":
		v.close()
		v.config = command{}
		return result{}, nil
	case "configure", "settings":
		return result{}, v.configure(c)
	case "proxy":
		config := v.config
		address, err := proxyAddress(c)
		if err != nil {
			return nil, err
		}
		config.Proxy = address
		return result{}, v.configure(config)
	case "seterror":
		v.message = c.Text
		return result{}, nil
	case "error", "waserror":
		return result{"message": v.message, "failed": v.message != ""}, nil
	case "url", "content", "getheaders", "getstatus", "getheader":
		return v.readResponse(c)
	}
	if v.session == nil {
		if err := v.configure(v.config); err != nil {
			return nil, err
		}
	}
	switch c.Op {
	case "setheader":
		headers, err := parseHeaders(c.Headers)
		if err != nil {
			return nil, err
		}
		if c.Name != "" || len(headers) == 0 {
			if !validHeader(c.Name, c.Value) {
				return nil, errors.New("invalid HTTP header")
			}
			v.session.SetHeader(c.Name, c.Value)
		}
		for k, value := range headers {
			v.session.SetHeader(k, value)
		}
	case "clearheaders":
		v.session.ResetHeaders()
	case "request":
		v.last = nil
		v.message = ""
		out, err := v.request(ctx, c)
		if err == nil {
			v.last = out
			v.lastBase64 = c.Encoding == "base64"
		}
		return out, err
	case "savecookies", "restorecookies", "frombrowser", "tobrowser":
		return v.cookies(c)
	case "wsopen", "wssend", "wsrecv", "wsclose":
		v.message = ""
		return v.websocket(ctx, c)
	default:
		return nil, errors.New("unknown CurlPro action")
	}
	return result{}, nil
}

func (v *client) readResponse(c command) (result, error) {
	switch c.Op {
	case "getstatus":
		return result{"status": v.last["status"]}, nil
	case "url":
		return result{"url": v.last["url"]}, nil
	case "content":
		if c.Charset == "" || v.last == nil {
			return result{"body": v.last["body"]}, nil
		}
		body, err := v.decodedContent(c.Charset)
		return result{"body": body}, err
	case "getheaders":
		return result{"headers": v.last["headers"]}, nil
	}
	index := 0
	if c.HeaderID != "" {
		n, err := strconv.Atoi(c.HeaderID)
		if err != nil || n < -1 {
			return nil, errors.New("invalid header index")
		}
		index = n
	}
	headers, _ := v.last["headers"].(map[string][]string)
	for k, values := range headers {
		if strings.EqualFold(k, c.Name) && index == -1 {
			return result{"value": strings.Join(values, "\r\n")}, nil
		}
		if strings.EqualFold(k, c.Name) && index < len(values) {
			return result{"value": values[index]}, nil
		}
	}
	return result{"value": ""}, nil
}

func validHeader(k, v string) bool {
	return httpguts.ValidHeaderFieldName(k) && httpguts.ValidHeaderFieldValue(v)
}

func (t *client) request(ctx context.Context, c command) (result, error) {
	r := cp.Request{Method: strings.ToUpper(strings.TrimSpace(c.Method)), URL: c.URL, Ctx: ctx, Protocol: c.Protocol}
	switch r.Method {
	case "GET", "HEAD", "POST", "PUT", "PATCH", "DELETE", "OPTIONS":
	default:
		return nil, errors.New("unsupported HTTP method")
	}
	if r.Protocol == "auto" {
		r.Protocol = ""
	}
	switch r.Protocol {
	case "", cp.ProtoHTTP1, cp.ProtoH2, cp.ProtoH3:
	default:
		return nil, errors.New("expected auto, http1, h2 or h3")
	}
	headers, err := parseHeaders(c.Headers)
	if err != nil {
		return nil, err
	}
	r.Headers = headers
	if err := applyRequestOptions(&r, c); err != nil {
		return nil, err
	}
	switch c.Encoding {
	case "", "utf8":
		if c.Body != "" {
			r.Body = []byte(c.Body)
		}
	case "base64":
		data, err := base64.StdEncoding.DecodeString(c.Body)
		if err != nil {
			return nil, err
		}
		if len(data) > 0 {
			r.Body = data
		}
	default:
		return nil, errors.New("expected utf8 or base64")
	}
	resp, err := t.doRequest(r, c)
	if err != nil {
		return nil, err
	}
	var body string
	if c.Encoding == "base64" {
		body = base64.StdEncoding.EncodeToString(resp.Body)
	} else {
		body = string(resp.Body)
	}
	return result{"status": resp.Status, "url": resp.URL, "body": body, "headers": resp.Headers, "protocol": resp.Proto}, nil
}

var releasePattern = regexp.MustCompile(`^v([0-9]+)\.([0-9]+)\.0$`)

func newer(tag, installed string) (bool, error) {
	a, b := releasePattern.FindStringSubmatch(tag), releasePattern.FindStringSubmatch("v"+installed+".0")
	if a == nil || b == nil {
		return false, errors.New("invalid module version")
	}
	for i := 1; i < 3; i++ {
		x, err := strconv.Atoi(a[i])
		if err != nil {
			return false, err
		}
		y, err := strconv.Atoi(b[i])
		if err != nil {
			return false, err
		}
		if x != y {
			return x > y, nil
		}
	}
	return false, nil
}

// Only the explicit update action contacts GitHub. Never send BAS request headers or cookies.
func checkUpdate(ctx context.Context) (result, error) {
	const endpoint = "https://api.github.com/repos/" + repo + "/releases/latest"
	req, err := http.NewRequestWithContext(ctx, "GET", endpoint, nil)
	if err != nil {
		return nil, err
	}
	client := http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("GitHub: %s", resp.Status)
	}
	var release struct {
		Tag string `json:"tag_name"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&release); err != nil {
		return nil, err
	}
	available, err := newer(release.Tag, version)
	if err != nil {
		return nil, err
	}
	return result{"available": available, "latest": release.Tag, "link": "https://github.com/" + repo + "/releases/tag/" + release.Tag}, nil
}
