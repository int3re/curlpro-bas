package main

import (
	"context"
	"embed"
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
	toolFields
	browserCookieFields
	randomProfile         bool
	Panel                 bool
	panelClient, panelJob int
	overrideFields
	requestFields
	settingsFields
	transformFields
	AsyncMode, WaitAsync                                               bool
	WaitID                                                             string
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
	id      uint64
	presets map[string]command
	mu      sync.Mutex
	closed  bool
	index   int
	clients [16]*client
}

type client struct {
	clientTools
	jobs       map[int]*requestJob
	nextJob    int
	lastRaw    []byte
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
			stopDashboard(v.meter)
			v.stopServices()
			if v.meter != nil {
				live.Delete(v.meter)
			}
			v.close()
		}
	}
}

func (v *client) close() {
	if v.once != nil {
		v.once.close()
	}
	v.stopRequests()
	v.disconnect()
	if v.session != nil {
		v.session.Close()
	}
	v.session = nil
	v.last = nil
	v.lastRaw = nil
	v.message = ""
	v.custom = nil
	v.lastBase64 = false
	v.once = nil
	v.stack = nil
}

func (v *client) configure(c command) error {
	if err := c.defaults.validate(); err != nil {
		return err
	}
	if err := prepareSettings(&c); err != nil {
		return err
	}
	if c.Profile == "" {
		c.Profile = defaultProfile
	}
	if err := resolveDevice(&c); err != nil {
		return err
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
	next, err := newConfiguredSession(c, o)
	if err != nil {
		return err
	}
	v.close()
	v.session = next
	c.ProfileFilePath = ""
	v.config = command{randomProfile: c.randomProfile, settingsFields: c.settingsFields, Profile: c.Profile, Timeout: c.Timeout, Redirects: c.Redirects, Proxy: c.Proxy, ResponseTimeout: c.ResponseTimeout,
		DefaultHeaders: c.DefaultHeaders, MaxRedirects: c.MaxRedirects, ConnectTimeout: c.ConnectTimeout, Limit: c.Limit}
	v.config.defaults = c.defaults
	v.gate = &pace{}
	return nil
}

func (t *thread) run(ctx context.Context, c command) (result, error) {
	c.panelClient = t.index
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
		return checkRelease(ctx, c.Panel)
	case "examples":
		return result{"link": "https://github.com/" + repo + "#примеры", "text": "GET https://example.com/ → [[SAVED_STATUS]], [[SAVED_CONTENT]]"}, nil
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
		return transformResult(c)
	}
	v := t.slot(t.index)
	c.threadID = t.id
	if c.Op == "manage" || c.Op == "preset" || c.Op == "reset" {
		return t.manage(c)
	}
	started := time.Now()
	out, err := v.execute(ctx, c)
	if err == nil && (c.Op == "settings" || c.Op == "configure") {
		out["index"] = t.index
	}
	if c.Op == "request" && !c.AsyncMode && !c.WaitAsync {
		if line := v.recordDebug(started, out, err, c); line != "" {
			if out == nil {
				out = result{}
			}
			out["debug"] = line
		}
	}
	if err != nil {
		v.message = err.Error()
	}
	return out, err
}

func (v *client) execute(ctx context.Context, c command) (result, error) {
	switch c.Op {
	case "reset":
		return v.reset(c)
	case "tune":
		return v.tune(c)
	case "compose":
		address, err := compose(v.config.defaults, c)
		return result{"value": address}, err
	case "document":
		return v.document(c)
	case "jobs":
		return v.jobsAction(ctx, c)
	case "monitor":
		return v.monitor(c)
	case "mock":
		return v.mockAction(c)
	case "configure", "settings":
		if err := v.configure(c); err != nil {
			return nil, err
		}
		return result{"profile": v.config.Profile, "device": v.config.Device, "random": v.config.randomProfile}, nil
	case "proxy":
		address, err := proxyAddress(c)
		if err != nil {
			return nil, err
		}
		// New requests and socket handshakes take a snapshot of this route.
		// Keep the current session, pending jobs and open WebSocket intact.
		v.config.Proxy = address
		v.config.TrustEnv = false // an explicit reset always selects a direct connection
		return result{}, nil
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
		headers, suppress, err := headerEdits(c.Headers)
		if err != nil {
			return nil, err
		}
		if c.Name != "" || len(headers)+len(suppress) == 0 {
			if !validHeader(c.Name, c.Value) {
				return nil, errors.New("invalid HTTP header")
			}
			v.session.SetHeader(c.Name, c.Value)
			v.remember(c.Name, c.Value, false)
		}
		for k, value := range headers {
			v.session.SetHeader(k, value)
			v.remember(k, value, false)
		}
		for _, k := range suppress {
			v.session.SuppressHeader(k)
			v.remember(k, "", true)
		}
	case "clearheaders":
		v.session.ResetHeaders()
		v.custom = nil
	case "batch", "pages", "download", "diagnose", "events", "graphql", "grpc", "listen":
		return v.extended(ctx, c)
	case "request":
		if c.PreviewOnly {
			if c.AsyncMode || c.WaitAsync {
				return nil, errors.New("preview cannot start or collect a background request")
			}
			return v.request(ctx, c)
		}
		if c.WaitAsync && c.AsyncMode {
			return nil, errors.New("choose start or wait, not both")
		}
		if c.AsyncMode {
			return v.startRequest(ctx, c)
		}
		v.message = ""
		if c.WaitAsync {
			return v.waitRequest(ctx, c)
		}
		v.last, v.lastRaw, v.lastBase64 = nil, nil, false
		out, err := v.request(ctx, c)
		if err == nil {
			v.last = out
			v.lastBase64 = c.responseAsBase64()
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
		if !c.ContentAsJson && (c.Charset == "" || v.last == nil) {
			return result{"body": v.last["body"]}, nil
		}
		body, err := v.decodedContent(c.Charset)
		if err == nil && c.ContentAsJson {
			err = validateJSONBody(body, c.responseAsBase64())
		}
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
	if t.once != nil {
		x := t.once
		if c.PreviewOnly {
			return x.request(ctx, c)
		}
		t.once = nil
		defer x.close()
		out, err := x.request(ctx, c)
		t.lastRaw = x.lastRaw
		return out, err
	}
	address, err := compose(t.config.defaults, c)
	if err != nil {
		return nil, err
	}
	c.URL = address
	if c.PreviewOnly {
		return t.preview(ctx, c)
	}
	r, err := t.prepareRequest(ctx, c)
	if err != nil {
		return nil, err
	}
	return t.sendRequest(*r, c)
}

func (t *client) prepareRequest(ctx context.Context, c command) (*cp.Request, error) {
	// A non-nil empty override also clears a proxy set at session creation.
	proxy := t.config.Proxy
	r := cp.Request{Method: strings.ToUpper(strings.TrimSpace(c.Method)), URL: c.URL, Ctx: ctx, Protocol: c.Protocol, Proxy: &proxy}
	if t.config.TrustEnv && proxy == "" {
		r.Proxy = nil
	}
	switch r.Method {
	case "GET", "HEAD", "POST", "PUT", "PATCH", "DELETE", "OPTIONS":
	default:
		return nil, errors.New("unsupported HTTP method")
	}
	if r.Protocol == "auto" || r.Protocol == "" {
		r.Protocol = t.config.SessionProtocol
		if r.Protocol == "auto" {
			r.Protocol = ""
		}
	}
	switch r.Protocol {
	case "", cp.ProtoHTTP1, cp.ProtoH2, cp.ProtoH3:
	default:
		return nil, errors.New("expected auto, http1, h2 or h3")
	}
	headers, suppress, err := headerEdits(c.Headers)
	if err != nil {
		return nil, err
	}
	r.Headers = headers
	r.SuppressHeaders = suppress
	t.config.applyHintPrivacy(&r)
	if err := applyRequestOptions(&r, c); err != nil {
		return nil, err
	}
	// BAS's default UseCookies means "use the client's jar if present".
	// The core treats an explicit true without a jar as a configuration error.
	if t.config.Cookies != nil && !*t.config.Cookies {
		r.Cookies = nil
	}
	if err := c.requestOverrides(&r); err != nil {
		return nil, err
	}
	// The BAS validation loop owns retries when explicitly enabled. Never
	// multiply its attempt count by the session's transport retry count.
	if c.Attempts > 1 && t.config.CoreRetries > 0 {
		r.Retry = &cp.RetryPolicy{}
	}
	return &r, nil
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
	return checkRelease(ctx, false)
}

func checkRelease(ctx context.Context, panel bool) (result, error) {
	const endpoint = "https://api.github.com/repos/" + repo + "/releases/latest"
	req, err := http.NewRequestWithContext(ctx, "GET", endpoint, nil)
	if err != nil {
		return nil, err
	}
	client := http.Client{Timeout: 15 * time.Second}
	started := time.Now()
	resp, err := client.Do(req)
	var body []byte
	if err == nil {
		const limit = 1 << 20
		body, err = io.ReadAll(io.LimitReader(resp.Body, limit+1))
		resp.Body.Close()
		if len(body) > limit {
			body = body[:limit]
			err = errors.New("GitHub release metadata exceeds 1 MiB")
		}
	}
	if panel {
		row := panelRow{Method: "GET", URL: endpoint, SentHeaders: "CurlPro BAS · GitHub Releases"}
		if resp != nil {
			row.Status = resp.StatusCode
			row.Mime = resp.Header.Get("Content-Type")
			row.ReceivedHeaders = resp.Proto + " " + resp.Status + "\n" + panelHeaders(nil, resp.Header)
			row.ReceivedData, row.ReceivedBytes = body, len(body)
			if err != nil {
				row.ReceivedHeaders += "\nIncomplete body · read interrupted or configured limit reached"
			}
		} else {
			row.ReceivedHeaders = "GitHub unavailable"
		}
		row.ReceivedHeaders += fmt.Sprintf("\nElapsed: %v", time.Since(started))
		studioReport(row)
	}
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("GitHub: %s", resp.Status)
	}
	var release struct {
		Tag string `json:"tag_name"`
	}
	if err := json.Unmarshal(body, &release); err != nil {
		return nil, err
	}
	available, err := newer(release.Tag, version)
	if err != nil {
		return nil, err
	}
	return result{"available": available, "latest": release.Tag, "link": "https://github.com/" + repo + "/releases/tag/" + release.Tag}, nil
}
