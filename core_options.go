package main

import (
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/netip"
	"os"
	"strconv"
	"strings"
	"time"

	cp "github.com/curlpro/curlpro"
)

// Only ordinary tuning values are portable. Reading a preset must never
// change routes, select a directory, or turn off certificate checks.
type tuningFields struct {
	SessionProtocol                                                   string
	MaxIdleConns, IdleConnTimeout, IdleTimeout, ExpectContinueTimeout int
	DisableAltSvc, DisableDecompression                               bool
	HeaderOrder, RequestMode                                          string
	CacheEnabled                                                      bool
	CacheMiB                                                          int
}

type coreFields struct {
	CookiePartitionMode, CookiePartitionSite, CookiePartitionOpaque string
	tuningFields
	Resume, Cookies                                                 *bool
	DisableSameSite, DisablePreflight, TrustEnv, InsecureSkipVerify bool
	LocalAddress, Resolve, ResolveViaProxy, CacheDir, TicketCache   string
	Device, Devices, PageURL, TopLevel, Credentials, PostQuantum    string
	CoreRetries, Backoff, MaxBackoff                                int
	RetryStatuses, RetryMethods                                     string
	RespectRetryAfter                                               bool
}

type overrideFields struct {
	InheritLimits, NewConnection          bool
	TotalTimeout, RedirectLimit           int
	ProfileHeaders, Decompress, Preflight string
	Resource, CrossOrigin, CacheMode      string
	WsHeaders, Subprotocols, WsProxy      string
	MaxMessageSize                        int
	WsDirect                              bool
}

func optionList(value string) []string {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	return strings.FieldsFunc(value, func(r rune) bool {
		return r == ',' || r == ' ' || r == '\n' || r == '\r' || r == '\t'
	})
}

func addressRules(input string) (map[string]string, error) {
	if strings.TrimSpace(input) == "" {
		return nil, nil
	}
	invalid := errors.New("expected unique host[:port]=IP[:port] entries, one per line")
	out := map[string]string{}
	for _, line := range strings.Split(input, "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		key, value = strings.ToLower(strings.TrimSpace(key)), strings.TrimSpace(value)
		if !ok || key == "" || strings.ContainsAny(key, " \t\r/?#@") || out[key] != "" {
			return nil, invalid
		}
		if strings.Contains(key, ":") {
			host, port, err := net.SplitHostPort(key)
			n, e := strconv.ParseUint(port, 10, 16)
			if err != nil || host == "" || e != nil || n == 0 {
				return nil, invalid
			}
		}
		if _, err := netip.ParseAddr(value); err != nil {
			ipport, err := netip.ParseAddrPort(value)
			if err != nil || ipport.Port() == 0 {
				return nil, invalid
			}
		}
		out[key] = value
	}
	return out, nil
}

func (c command) retryPolicy() (*cp.RetryPolicy, error) {
	if c.CoreRetries == 0 {
		return nil, nil
	}
	if c.CoreRetries < 0 || c.CoreRetries > 9 || c.Backoff < 0 || c.Backoff > 60000 || c.MaxBackoff < 0 || c.MaxBackoff > 60000 {
		return nil, errors.New("expected 0..9 retries and backoff in 0..60000 ms")
	}
	p := &cp.RetryPolicy{Attempts: c.CoreRetries, Backoff: time.Duration(c.Backoff) * time.Millisecond,
		MaxBackoff: time.Duration(c.MaxBackoff) * time.Millisecond, RespectRetryAfter: c.RespectRetryAfter}
	for _, v := range optionList(c.RetryStatuses) {
		n, err := strconv.Atoi(v)
		if err != nil || n < 100 || n > 599 {
			return nil, errors.New("expected comma-separated HTTP status codes")
		}
		p.Statuses = append(p.Statuses, n)
	}
	for _, m := range optionList(strings.ToUpper(c.RetryMethods)) {
		switch m {
		case "GET", "HEAD", "OPTIONS", "PUT", "DELETE", "POST", "PATCH":
			p.Methods = append(p.Methods, m)
		default:
			return nil, errors.New("unknown retry method")
		}
	}
	return p, nil
}

func (c command) applyCore(o *cp.Options) error {
	if c.MaxIdleConns < 0 || c.MaxIdleConns > 65535 || c.IdleConnTimeout < 0 || c.IdleConnTimeout > 86400 ||
		c.ResponseTimeout < 0 || c.ResponseTimeout > 3600 || c.IdleTimeout < 0 || c.IdleTimeout > 3600 ||
		c.ExpectContinueTimeout < -1 || c.ExpectContinueTimeout > 60000 {
		return errors.New("invalid pool size, response, idle or Expect timeout")
	}
	switch c.SessionProtocol {
	case "", "auto", cp.ProtoH2: // h2 is enforced per request by request().
	case cp.ProtoHTTP1:
		o.ForceHTTP1 = true
	case cp.ProtoH3:
		o.HTTP3 = true
	default:
		return errors.New("expected auto, http1, h2 or h3 for the client")
	}
	switch c.PostQuantum {
	case "", "profile":
	case "classic":
		o.DisablePostQuantum = true
	case "mlkem":
		o.ForceMLKEM = true
	default:
		return errors.New("unknown TLS key exchange setting")
	}
	o.MaxIdleConns = c.MaxIdleConns
	o.IdleConnTimeout = time.Duration(c.IdleConnTimeout) * time.Second
	o.IdleTimeout = time.Duration(c.IdleTimeout) * time.Second
	o.ResponseTimeout = time.Duration(c.ResponseTimeout) * time.Second
	o.ExpectContinueTimeout = time.Duration(c.ExpectContinueTimeout) * time.Millisecond
	o.DisableAltSvc, o.DisableDecompression = c.DisableAltSvc, c.DisableDecompression
	o.InsecureSkipVerify, o.TrustEnv = c.InsecureSkipVerify, c.TrustEnv
	if c.Resume != nil {
		o.Resume = *c.Resume
	}
	if c.Cookies != nil {
		o.Cookies = *c.Cookies
	}
	o.TicketCache = c.TicketCache
	partition, partitionErr := c.cookiePartition()
	if partitionErr != nil {
		return partitionErr
	}
	o.CookiePartition = partition
	o.Mode, o.Page, o.TopLevel, o.Credentials = c.RequestMode, c.PageURL, c.TopLevel, c.Credentials
	o.DisableSameSite, o.DisablePreflight = c.DisableSameSite, c.DisablePreflight
	o.HeaderOrder = optionList(c.HeaderOrder)
	o.LocalAddress, o.ResolveViaProxy = strings.TrimSpace(c.LocalAddress), c.ResolveViaProxy
	var err error
	if o.Resolve, err = addressRules(c.Resolve); err != nil {
		return err
	}
	if o.Retry, err = c.retryPolicy(); err != nil {
		return err
	}
	o.Device = c.Device
	if strings.TrimSpace(c.Devices) != "" {
		d := json.NewDecoder(strings.NewReader(c.Devices))
		d.DisallowUnknownFields()
		if d.Decode(&o.Devices) != nil || d.Decode(new(any)) != io.EOF || len(o.Devices) == 0 {
			return errors.New("expected an array of curlPro devices")
		}
		seen := map[string]bool{}
		for _, device := range o.Devices {
			if strings.TrimSpace(device.Name) == "" || seen[device.Name] {
				return errors.New("expected unique non-empty device names")
			}
			seen[device.Name] = true
		}
	}
	if c.CacheEnabled {
		if c.CacheMiB < 0 || c.CacheMiB > 65536 {
			return errors.New("cache size must be 0..65536 MiB")
		}
		cache := &cp.CacheOptions{MaxBytes: int64(c.CacheMiB) << 20}
		if c.CacheDir != "" {
			// The core manages and evicts its own files in this directory.
			dir := strings.TrimRight(c.CacheDir, "/\\")
			if dir == "" || dir == "." || dir == ".." {
				return errors.New("expected a dedicated local cache directory")
			}
			p, err := localDestination(dir)
			if err != nil {
				return errors.New("expected a dedicated local cache directory")
			}
			stat, err := os.Lstat(p)
			if err == nil && (!stat.IsDir() || stat.Mode()&os.ModeSymlink != 0) || err != nil && !os.IsNotExist(err) {
				return errors.New("expected a dedicated local cache directory")
			}
			cache.Dir = p
		}
		o.Cache = cache
	}
	return nil
}

func switchOverride(value string) (*bool, error) {
	switch value {
	case "", "inherit":
		return nil, nil
	case "true", "false":
		enabled := value == "true"
		return &enabled, nil
	default:
		return nil, errors.New("expected inherit, true or false")
	}
}

func (c command) requestOverrides(r *cp.Request) error {
	partition, partitionErr := c.coreFields.cookiePartition()
	if partitionErr != nil {
		return partitionErr
	}
	r.CookiePartition = partition
	if c.TotalTimeout < 0 || c.TotalTimeout > 3600 || c.IdleTimeout < 0 || c.IdleTimeout > 3600 ||
		c.RedirectLimit < 0 || c.RedirectLimit > 100 {
		return errors.New("invalid request timeout or redirect limit")
	}
	if c.InheritLimits {
		r.ConnectTimeout, r.ResponseTimeout, r.FollowRedirects = nil, nil, nil
	} else {
		if c.TotalTimeout > 0 {
			d := time.Duration(c.TotalTimeout) * time.Second
			r.Timeout = &d
		}
		if c.IdleTimeout > 0 {
			d := time.Duration(c.IdleTimeout) * time.Second
			r.IdleTimeout = &d
		}
		if c.RedirectLimit > 0 {
			r.MaxRedirects = &c.RedirectLimit
		}
	}
	if c.PageURL != "" {
		r.Page = &c.PageURL
	}
	if c.TopLevel != "" {
		r.TopLevel = &c.TopLevel
	}
	r.HeaderOrder = optionList(c.HeaderOrder)
	r.LocalAddress, r.NewConnection = c.LocalAddress, c.NewConnection
	r.CacheMode, r.Mode, r.Credentials = c.CacheMode, c.RequestMode, c.Credentials
	r.Resource, r.CrossOrigin = c.Resource, c.CrossOrigin
	var err error
	if r.Decompress, err = switchOverride(c.Decompress); err != nil {
		return err
	}
	if r.DefaultHeaders, err = switchOverride(c.ProfileHeaders); err != nil {
		return err
	}
	if r.Preflight, err = switchOverride(c.Preflight); err != nil {
		return err
	}
	return nil
}

// Empty mode inherits the session. Auto explicitly restores automatic site
// selection; explicit contexts retain the complete CHIPS key.
func (c coreFields) cookiePartition() (*cp.CookiePartitionKey, error) {
	switch c.CookiePartitionMode {
	case "", "inherit":
		return nil, nil
	case "auto":
		return &cp.CookiePartitionKey{}, nil
	case "same-site", "cross-site":
		if strings.TrimSpace(c.CookiePartitionSite) == "" {
			return nil, errors.New("cookie partition needs a top-level site")
		}
		return &cp.CookiePartitionKey{TopLevelSite: c.CookiePartitionSite, HasCrossSiteAncestor: c.CookiePartitionMode == "cross-site"}, nil
	case "opaque":
		if strings.TrimSpace(c.CookiePartitionOpaque) == "" {
			return nil, errors.New("opaque cookie partition needs a context ID")
		}
		return &cp.CookiePartitionKey{OpaqueID: c.CookiePartitionOpaque, HasCrossSiteAncestor: true}, nil
	default:
		return nil, errors.New("unknown cookie partition context")
	}
}
