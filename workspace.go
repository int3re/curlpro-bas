package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// All editable values belong to a BAS thread. Only aggregate counters are shared.
type defaults struct {
	BaseAddress, CommonQuery string
	PerSecond, PerMinute     int
}
type toolFields struct {
	CaptureBodies bool
	defaults
	threadID                                                                                  uint64
	Scope, Target, Selection, ToolMode, ConfigName, Alias, Patch                              string
	QueryPairs, PathQuery, Schema, Document, Expected, Variables, QueryText, OperationName    string
	Items, JobList, PageKey, Pattern, RPCMethod, Message64                                    string
	PreviewOnly, DropEmpty, SortQuery, RawQuery, ResumeDownload, AutoReconnect                bool
	WaitSeconds, PageCount, FirstPage, MaxElapsed, EventCount, MaxRows, MemoryMiB, Reconnects int
}
type headerEdit struct {
	name, value string
	suppressed  bool
}
type clientTools struct {
	alias        string
	custom       map[string]headerEdit
	stack        []command
	once         *client
	meter        *metrics
	gate         *pace
	mock         *http.Server
	stopRPC      func()
	mockURL      string
	stream       *wsPump
	socketConfig command
}

var nextThread atomic.Uint64

type metrics struct {
	Thread                          uint64
	Client                          int
	Requests, Errors, Bytes, Millis atomic.Int64
	progress                        atomic.Pointer[progress]
}

var live sync.Map

func (m *metrics) view() result {
	if m == nil {
		return result{}
	}
	n := m.Requests.Load()
	return result{"thread": m.Thread, "client": m.Client, "requests": n, "errors": m.Errors.Load(), "bytes": m.Bytes.Load(), "averageMS": m.Millis.Load() / max(1, n), "transfer": m.progress.Load()}
}
func (m *metrics) note(start time.Time, status int, n int, err error) {
	if m == nil {
		return
	}
	m.Requests.Add(1)
	m.Bytes.Add(int64(n))
	m.Millis.Add(time.Since(start).Milliseconds())
	if err != nil || status >= 400 {
		m.Errors.Add(1)
	}
}
func (t *thread) slot(i int) *client {
	if t.id == 0 {
		t.id = nextThread.Add(1)
	}
	if t.clients[i] == nil {
		t.clients[i] = &client{}
	}
	v := t.clients[i]
	if v.meter == nil {
		v.meter = &metrics{Thread: t.id, Client: i}
		live.Store(v.meter, true)
	}
	return v
}
func (v *client) remember(k, val string, suppressed bool) {
	if v.custom == nil {
		v.custom = map[string]headerEdit{}
	}
	v.custom[strings.ToLower(k)] = headerEdit{k, val, suppressed}
}
func (v *client) stopServices() {
	if v.stopRPC != nil {
		v.stopRPC()
		v.stopRPC = nil
		v.mockURL = ""
	}
	if v.mock != nil {
		v.mock.Close()
		v.mock = nil
		v.mockURL = ""
	}
}
func (v *client) inspect(i int) result {
	x := result{"index": i, "alias": v.alias, "open": v.session != nil, "profile": v.config.Profile, "device": v.config.Device,
		"proxy": v.config.Proxy != "", "jobs": v.jobIDs(), "socket": v.socket != nil || v.stream != nil, "settings": profileOf(v.config),
		"base": safeAddress(v.config.BaseAddress), "perSecond": v.config.PerSecond, "perMinute": v.config.PerMinute,
		"stats": v.meter.view(), "scopes": len(v.stack), "next": v.once != nil, "error": v.message != "", "snapshots": len(v.snapshots)}
	if v.session != nil {
		x["headers"] = v.session.Headers()
		x["cookies"] = len(v.session.Cookies())
		x["cache"] = v.session.CacheStats()
	}
	return x
}
func (t *thread) manage(c command) (result, error) {
	i := t.index
	if c.Target != "" && c.Target != "current" && c.Target != "all" {
		n, e := strconv.Atoi(c.Target)
		if e != nil {
			n = -1
			for k, x := range t.clients {
				if x != nil && x.alias == c.Target {
					n = k
					break
				}
			}
		}
		if n < 0 || n >= len(t.clients) {
			return nil, errors.New("expected client index 0..15 or an existing alias")
		}
		i = n
	}
	v := t.slot(i)
	if c.Op == "reset" {
		var cleared []int
		for k, x := range t.clients {
			if x == nil || k != i && c.Target != "all" {
				continue
			}
			r, e := x.reset(c)
			if e != nil {
				return nil, e
			}
			if r["callbacks"] == true {
				cleared = append(cleared, k)
			}
		}
		return result{"index": i, "cleared": cleared}, nil
	}
	if c.Op == "preset" {
		name := strings.TrimSpace(c.ConfigName)
		if c.ToolMode != "list" && (name == "" || len(name) > 100) {
			return nil, errors.New("enter a configuration name")
		}
		switch c.ToolMode {
		case "save":
			if t.presets == nil {
				t.presets = map[string]command{}
			}
			if _, ok := t.presets[name]; !ok && len(t.presets) >= 64 {
				return nil, errors.New("maximum 64 configurations")
			}
			t.presets[name] = v.config
		case "load":
			p, ok := t.presets[name]
			if !ok {
				return nil, errors.New("unknown configuration")
			}
			if err := v.apply(p, c.Scope); err != nil {
				return nil, err
			}
		case "delete":
			delete(t.presets, name)
		case "list":
		default:
			return nil, errors.New("unknown preset operation")
		}
		names := []string{}
		for k := range t.presets {
			names = append(names, k)
		}
		slices.Sort(names)
		return result{"value": names}, nil
	}
	switch c.ToolMode {
	case "list":
		entries := []result{}
		for k, x := range t.clients {
			if x != nil {
				entries = append(entries, x.inspect(k))
			}
		}
		return result{"value": entries}, nil
	case "select":
		t.index = i
	case "rename":
		name := strings.TrimSpace(c.Alias)
		if _, err := strconv.Atoi(name); err == nil || name == "all" || name == "current" || len(name) > 80 {
			return nil, errors.New("invalid or reserved alias")
		}
		for k, x := range t.clients {
			if name != "" && k != i && x != nil && x.alias == name {
				return nil, errors.New("duplicate alias")
			}
		}
		v.alias = name
	case "inspect", "":
	default:
		return nil, errors.New("unknown client operation")
	}
	return result{"value": v.inspect(i)}, nil
}

// Build the replacement first. Do not lose the old client when validation fails.
// Headers are replayed only within this client. Named configurations never contain them.
func (v *client) replacement(cfg command) (*client, error) {
	x := &client{}
	x.meter = v.meter
	if err := x.configure(cfg); err != nil {
		return nil, err
	}
	if v.session != nil && (cfg.Cookies == nil || *cfg.Cookies) {
		if jar := v.session.Cookies(); len(jar) > 0 {
			if err := x.session.SetCookies(jar); err != nil {
				x.session.Close()
				return nil, err
			}
		}
	}
	for _, h := range v.custom {
		if h.suppressed {
			x.session.SuppressHeader(h.name)
		} else {
			x.session.SetHeader(h.name, h.value)
		}
	}
	return x, nil
}
func (d defaults) validate() error {
	if d.PerSecond < 0 || d.PerSecond > 1000 || d.PerMinute < 0 || d.PerMinute > 60000 {
		return errors.New("invalid rate limit")
	}
	if d.BaseAddress != "" {
		_, err := compose(d, command{URL: "/"})
		return err
	}
	_, err := queryLines(d.CommonQuery, command{})
	return err
}
func (v *client) apply(cfg command, scope string) error {
	return v.applySettings(cfg, scope, false)
}
func (v *client) applySettings(cfg command, scope string, force bool) error {
	if scope != "next" && scope != "push" && scope != "client" && scope != "" {
		return errors.New("unknown configuration scope")
	}
	if scope == "push" && len(v.stack) >= 16 {
		return errors.New("maximum 16 nested settings")
	}
	if err := cfg.defaults.validate(); err != nil {
		return err
	}
	if v.session == nil && (scope == "next" || scope == "push") {
		if err := v.configure(v.config); err != nil {
			return err
		}
	}
	// Composing a URL or changing the pace does not invalidate the transport.
	old := v.config
	old.defaults = cfg.defaults
	if !force && scope != "next" && v.session != nil && reflect.DeepEqual(old, cfg) {
		if scope == "push" {
			v.stack = append(v.stack, v.config)
		}
		if v.config.PerSecond != cfg.PerSecond || v.config.PerMinute != cfg.PerMinute {
			v.gate = &pace{}
		}
		v.config.defaults = cfg.defaults
		return nil
	}
	if scope != "next" && (len(v.jobs) > 0 || v.socket != nil || v.stream != nil) {
		return errors.New("finish background jobs and close WebSocket before changing transport settings")
	}
	x, err := v.replacement(cfg)
	if err != nil {
		return err
	}
	if scope == "next" {
		if v.once != nil {
			v.once.close()
		}
		v.once = x
		return nil
	}
	if scope == "push" {
		v.stack = append(v.stack, v.config)
	}
	if v.session != nil {
		v.session.Close()
	}
	v.session, v.config, v.gate = x.session, x.config, x.gate
	return nil
}
func (v *client) tune(c command) (result, error) {
	switch c.ToolMode {
	case "pop":
		n := len(v.stack)
		if n == 0 {
			return nil, errors.New("no saved settings scope")
		}
		if err := v.apply(v.stack[n-1], "client"); err != nil {
			return nil, err
		}
		v.stack = v.stack[:n-1]
	case "cancel":
		if v.once != nil {
			v.once.close()
			v.once = nil
		}
	case "patch", "":
		cfg := v.config
		if c.Patch != "" {
			if err := overlayPreset(&cfg, []byte(c.Patch)); err != nil {
				return nil, err
			}
		}
		for _, k := range optionList(c.Selection) {
			switch k {
			case "base":
				cfg.BaseAddress = c.BaseAddress
			case "query":
				cfg.CommonQuery = c.CommonQuery
			case "rate":
				cfg.PerSecond = c.PerSecond
				cfg.PerMinute = c.PerMinute
			case "timeout":
				cfg.Timeout = c.Timeout
			case "protocol":
				cfg.SessionProtocol = c.SessionProtocol
			case "profile":
				cfg.preset = nil
				cfg.Profile = c.Profile
				cfg.Device = ""
				cfg.Devices = ""
				cfg.randomProfile = false
			case "device":
				cfg.Device = c.Device
				cfg.Devices = ""
			case "proxy":
				cfg.Proxy = c.Proxy
				cfg.TrustEnv = false
			case "dns":
				cfg.PreferredDNS = c.PreferredDNS
				cfg.DNSOverHTTPS = c.DNSOverHTTPS
			case "retry":
				cfg.CoreRetries = c.CoreRetries
				cfg.RetryStatuses = c.RetryStatuses
				cfg.RespectRetryAfter = c.RespectRetryAfter
			case "limit":
				cfg.Limit = c.Limit
			case "redirects":
				cfg.MaxRedirects = c.MaxRedirects
			case "cache":
				cfg.CacheEnabled = c.CacheEnabled
				cfg.CacheMiB = c.CacheMiB
			default:
				return nil, fmt.Errorf("unknown option %q", k)
			}
		}
		if err := v.apply(cfg, c.Scope); err != nil {
			return nil, err
		}
	default:
		return nil, errors.New("unknown settings operation")
	}
	return result{"value": v.inspect(c.panelClient)}, nil
}
func (v *client) reset(c command) (result, error) {
	if c.ToolMode == "" || c.ToolMode == "legacy" || c.ToolMode == "full" {
		v.stopServices()
		v.close()
		v.config = command{}
		if c.ToolMode == "full" {
			v.snapshots = nil
			v.alias = ""
			v.resetStats()
		}
		return result{"callbacks": true}, nil
	}
	sets := map[string]string{"network": "connections websocket jobs", "state": "cookies headers response error cache", "settings": "settings", "custom": c.Selection,
		"cookies": "cookies", "headers": "headers", "response": "response", "error": "error", "connections": "connections"}
	keys := optionList(sets[c.ToolMode])
	if len(keys) == 0 {
		return nil, errors.New("select at least one item to reset")
	}
	flags := map[string]bool{}
	cfg := v.config
	rebuild := false
	for _, key := range keys {
		flags[key] = true
		switch key {
		case "cookies", "response", "headers", "error", "cache", "snapshots", "websocket", "jobs", "callbacks", "stats", "scopes", "mock":
			continue
		case "base":
			cfg.BaseAddress = ""
			cfg.CommonQuery = ""
		case "rate":
			cfg.PerSecond = 0
			cfg.PerMinute = 0
		case "proxy":
			cfg.Proxy = ""
			cfg.TrustEnv = false
		case "connections":
		case "profile":
			cfg.preset = nil
			cfg.Profile = ""
			cfg.Device = ""
			cfg.Devices = ""
			cfg.randomProfile = false
		case "device":
			cfg.Device = ""
			cfg.Devices = ""
		case "protocol":
			cfg.SessionProtocol = ""
		case "dns":
			cfg.PreferredDNS = ""
			cfg.DNSOverHTTPS = ""
			cfg.Resolve = ""
			cfg.IPVersion = ""
		case "timeouts":
			cfg.Timeout = 0
			cfg.ConnectTimeout = 0
			cfg.ResponseTimeout = 0
			cfg.IdleTimeout = 0
		case "limit":
			cfg.Limit = 0
		case "redirects":
			cfg.Redirects = nil
			cfg.MaxRedirects = 0
		case "retry":
			cfg.CoreRetries = 0
			cfg.Backoff = 0
			cfg.MaxBackoff = 0
			cfg.RetryStatuses = ""
			cfg.RetryMethods = ""
			cfg.RespectRetryAfter = false
		case "certificates":
			cfg.ClientCert = ""
			cfg.ClientKey = ""
			cfg.CACert = ""
		case "debug":
			cfg.DebugMode = false
			cfg.DebugFilePath = ""
			cfg.DebugOnlyErrors = false
			cfg.DebugCharLimit = 0
		case "settings":
			cfg = command{}
		default:
			return nil, fmt.Errorf("unknown reset item %q", key)
		}
		rebuild = true
	}
	transport := v.config
	transport.defaults = cfg.defaults
	if rebuild && (flags["connections"] || !reflect.DeepEqual(cfg, transport)) && ((len(v.jobs) > 0 && !flags["jobs"]) || ((v.socket != nil || v.stream != nil) && !flags["websocket"])) {
		return nil, errors.New("select active jobs and WebSocket to reset the transport")
	}
	if flags["jobs"] {
		v.stopRequests()
	}
	if flags["websocket"] {
		v.disconnect()
	}
	if rebuild {
		if err := v.applySettings(cfg, "client", flags["connections"]); err != nil {
			return nil, err
		}
	}
	if flags["cookies"] && v.session != nil {
		if err := v.session.ClearCookies(); err != nil {
			return nil, err
		}
	}
	if flags["headers"] {
		if v.session != nil {
			v.session.ResetHeaders()
		}
		v.custom = nil
	}
	if flags["cache"] && v.session != nil {
		v.session.ClearCache()
	}
	if flags["snapshots"] {
		v.snapshots = nil
	}
	if flags["response"] {
		v.last = nil
		v.lastRaw = nil
		v.lastBase64 = false
	}
	if flags["error"] {
		v.message = ""
	}
	if flags["stats"] {
		v.resetStats()
	}
	if flags["mock"] {
		v.stopServices()
	}
	if flags["scopes"] {
		v.stack = nil
	}
	if flags["scopes"] || flags["cookies"] || flags["headers"] || rebuild {
		if v.once != nil {
			v.once.close()
			v.once = nil
		}
	}
	return result{"callbacks": flags["callbacks"]}, nil
}
func (v *client) resetStats() {
	if m := v.meter; m != nil {
		m.Requests.Store(0)
		m.Errors.Store(0)
		m.Millis.Store(0)
		m.Bytes.Store(0)
		m.progress.Store(nil)
	}
}

type pace struct {
	mu   sync.Mutex
	next time.Time
}

func (p *pace) wait(ctx context.Context, d defaults) error {
	if p == nil || d.PerMinute == 0 && d.PerSecond == 0 {
		return ctx.Err()
	}
	var gap time.Duration
	if d.PerMinute > 0 {
		gap = time.Minute / time.Duration(d.PerMinute)
	}
	if d.PerSecond > 0 {
		gap = max(gap, time.Second/time.Duration(d.PerSecond))
	}
	p.mu.Lock()
	at := maxTime(p.next, time.Now())
	p.next = at.Add(gap)
	p.mu.Unlock()
	timer := time.NewTimer(time.Until(at))
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
func maxTime(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}
func isLongTool(op string) bool {
	return slices.Contains([]string{"batch", "jobs", "pages", "download", "diagnose", "events", "graphql", "grpc", "listen", "tune", "preset", "monitor", "mock"}, op)
}
func strictJSON(s string, dest any) error {
	if !json.Valid([]byte(s)) {
		return errors.New("invalid JSON")
	}
	decoder := json.NewDecoder(strings.NewReader(s))
	decoder.DisallowUnknownFields()
	return decoder.Decode(dest)
}
