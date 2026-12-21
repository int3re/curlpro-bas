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
	Name, Value                                                        string
	Op, Profile, Proxy, Method, URL, Headers, Body, Protocol, Encoding string
	Timeout                                                            int
	Redirects                                                          *bool
}

type result map[string]any

type thread struct {
	mu      sync.Mutex
	closed  bool
	session *cp.Session
}

func (t *thread) close() {
	if t.session != nil {
		t.session.Close()
		t.session = nil
	}
}

func (t *thread) configure(c command) error {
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
	o.MaxResponseSize = 16 << 20
	next, err := cp.NewSession(c.Profile, o)
	if err != nil {
		return err
	}
	t.close()
	t.session = next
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
	case "reset":
		t.close()
		return result{}, nil
	case "configure":
		return result{}, t.configure(c)
	case "request", "setheader", "clearheaders":
		if t.session == nil {
			if err := t.configure(command{}); err != nil {
				return nil, err
			}
		}
		switch c.Op {
		case "setheader":
			if !validHeader(c.Name, c.Value) {
				return nil, errors.New("invalid HTTP header")
			}
			t.session.SetHeader(c.Name, c.Value)
			return result{}, nil
		case "clearheaders":
			t.session.ResetHeaders()
			return result{}, nil
		}
		return t.request(ctx, c)
	}
	return nil, errors.New("unknown CurlPro action")
}

func validHeader(k, v string) bool {
	return httpguts.ValidHeaderFieldName(k) && httpguts.ValidHeaderFieldValue(v)
}

func (t *thread) request(ctx context.Context, c command) (result, error) {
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
	if strings.TrimSpace(c.Headers) != "" {
		var headers map[string]*string
		if err := json.Unmarshal([]byte(c.Headers), &headers); err != nil || headers == nil {
			return nil, errors.New("headers must be a JSON object with string values")
		}
		r.Headers = make(map[string]string, len(headers))
		for k, v := range headers {
			if v == nil || !validHeader(k, *v) {
				return nil, errors.New("invalid HTTP header")
			}
			r.Headers[k] = *v
		}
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
	resp, err := t.session.Do(&r)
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
