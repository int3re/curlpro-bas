package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	cp "github.com/curlpro/curlpro"
)

type settingsFields struct {
	coreFields
	ClientCert, ClientKey, CACert           string
	PreferredDNS, DNSOverHTTPS, IPVersion   string
	UseKeepAlive, UseChromeHints            *bool
	ProfileFilePath, CustomPreset           string
	BrowserPreset                           string
	preset                                  *cp.Preset
	DebugMode, DebugOnlyErrors              bool
	DebugModeInput, DebugModeResult         *bool
	DebugIgnoreConnectionErrors, DebugToLog bool
	DebugCharLimit                          int
	DebugFilePath                           string
}

// Persist an allow-list of ordinary session options. A preset can never select
// a proxy, point to a key, write a log or import another file.
type profileSettings struct {
	tuningFields
	ResponseTimeout                              int
	Profile                                      string `json:",omitempty"`
	IPVersion                                    string
	Timeout, ConnectTimeout, MaxRedirects, Limit int
	DefaultHeaders, Redirects, UseKeepAlive      *bool
	UseChromeHints                               *bool `json:",omitempty"`
}

func profileOf(c command) profileSettings {
	if c.randomProfile {
		// Save the choice of mode, not the particular device sampled this time.
		c.Profile = "random"
	}
	return profileSettings{
		tuningFields: c.tuningFields, ResponseTimeout: c.ResponseTimeout,
		Profile: c.Profile, IPVersion: c.IPVersion, Timeout: c.Timeout, ConnectTimeout: c.ConnectTimeout,
		MaxRedirects: c.MaxRedirects, Limit: c.Limit, DefaultHeaders: c.DefaultHeaders,
		Redirects: c.Redirects, UseKeepAlive: c.UseKeepAlive, UseChromeHints: c.UseChromeHints,
	}
}

const presetMaxSize = 64 << 10

func overlayPreset(c *command, data []byte) error {
	data = bytes.TrimSpace(bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf}))
	invalid := errors.New("expected a curlPro settings JSON object with supported profile options")
	if len(data) == 0 || data[0] != '{' || len(data) > presetMaxSize {
		return invalid
	}
	p := profileOf(*c)
	// Decode independently so a preset cannot mutate an explicit privacy opt-out.
	p.UseChromeHints = nil
	d := json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	if d.Decode(&p) != nil || d.Decode(new(any)) != io.EOF {
		return invalid
	}
	// A patch selecting a built-in by name must also work if the active
	// private preset has the very same label.
	if c.preset != nil {
		var selection struct{ Profile *string }
		if err := json.Unmarshal(data, &selection); err != nil {
			return invalid
		}
		if selection.Profile != nil {
			c.preset = nil
			c.Device, c.Devices = "", ""
		}
	}
	c.Profile, c.IPVersion, c.Timeout, c.ConnectTimeout = p.Profile, p.IPVersion, p.Timeout, p.ConnectTimeout
	c.tuningFields, c.ResponseTimeout = p.tuningFields, p.ResponseTimeout
	c.MaxRedirects, c.Limit, c.DefaultHeaders, c.Redirects, c.UseKeepAlive = p.MaxRedirects, p.Limit, p.DefaultHeaders, p.Redirects, p.UseKeepAlive
	if p.UseChromeHints != nil && (c.UseChromeHints == nil || *c.UseChromeHints) {
		c.UseChromeHints = p.UseChromeHints
	}
	return nil
}

// curlPro v0.41.1 applies SuppressHeaders after assembling each outgoing
// request, including redirects and Critical-CH retries. Keep this list aligned
// with the optional Accept-CH names supported by the pinned core. The three
// baseline UA hints and ordinary profile headers are intentionally untouched.
func (s settingsFields) applyHintPrivacy(r *cp.Request) {
	if s.UseChromeHints == nil || *s.UseChromeHints {
		return
	}
	r.SuppressHeaders = append(r.SuppressHeaders,
		"Sec-CH-UA-Arch", "Sec-CH-UA-Bitness", "Sec-CH-UA-Form-Factors",
		"Sec-CH-UA-Full-Version", "Sec-CH-UA-Full-Version-List", "Sec-CH-UA-Model",
		"Sec-CH-UA-Platform-Version", "Sec-CH-UA-WoW64",
		"Device-Memory", "Sec-CH-Device-Memory", "DPR", "Sec-CH-DPR",
		"Viewport-Width", "Sec-CH-Viewport-Width", "Sec-CH-Viewport-Height",
		"RTT", "Downlink", "ECT", "Sec-CH-Prefers-Color-Scheme",
		"Sec-CH-Prefers-Reduced-Motion", "Sec-CH-Prefers-Reduced-Transparency",
	)
}

// localDestination rejects remote volumes, device names and alternate streams,
// and resolves the parent. Do not follow a link at the destination itself.
func settingsPath(path string, allowNew bool, maxSize int64) (string, bool, error) {
	p, err := localDestination(path)
	if err != nil {
		return "", false, err
	}
	st, err := os.Lstat(p)
	if allowNew && errors.Is(err, os.ErrNotExist) {
		return p, false, nil
	}
	if err != nil || !st.Mode().IsRegular() || (maxSize > 0 && st.Size() > maxSize) {
		return "", false, errors.New("expected a regular local file within the size limit")
	}
	return p, true, nil
}

func prepareSettings(c *command) error {
	if c.ProfileFilePath != "" {
		path, exists, err := settingsPath(c.ProfileFilePath, true, presetMaxSize)
		if err != nil || !strings.EqualFold(filepath.Ext(path), ".json") {
			return errors.New("expected a local .json profile up to 64 KiB")
		}
		c.ProfileFilePath = path
		if exists {
			data, err := os.ReadFile(path)
			if err != nil {
				return errors.New("could not read local profile")
			}
			if err := overlayPreset(c, data); err != nil {
				return err
			}
			c.ProfileFilePath = ""
		}
	}
	if strings.TrimSpace(c.CustomPreset) != "" {
		if err := overlayPreset(c, []byte(c.CustomPreset)); err != nil {
			return err
		}
	}
	c.CustomPreset = ""
	if c.BrowserPreset != "" {
		p, err := cp.ImportPreset([]byte(c.BrowserPreset))
		if err != nil {
			return err
		}
		if strings.EqualFold(p.Name(), "random") {
			return errors.New("browser preset name 'random' is reserved")
		}
		c.Profile, c.preset, c.BrowserPreset, c.randomProfile = p.Name(), p.ForClient(), "", false
	}
	c.IPVersion = strings.TrimSpace(c.IPVersion)
	switch c.IPVersion {
	case "auto", "":
		c.IPVersion = ""
	case "4", "6":
	default:
		return errors.New("expected IP version auto, 4 or 6")
	}
	c.PreferredDNS = strings.TrimSpace(c.PreferredDNS)
	c.DNSOverHTTPS = strings.TrimSpace(c.DNSOverHTTPS)
	if c.DNSOverHTTPS != "" {
		u, err := url.Parse(c.DNSOverHTTPS)
		if err != nil || !strings.HasPrefix(c.DNSOverHTTPS, "https://") || u.Hostname() == "" || u.User != nil || u.Fragment != "" {
			return errors.New("expected an HTTPS resolver URL without credentials or fragment")
		}
		if c.PreferredDNS != "" && c.PreferredDNS != "system" {
			return errors.New("choose either DNS servers or DNS over HTTPS")
		}
	} else if strings.HasPrefix(c.PreferredDNS, "https://") {
		return errors.New("use the DNS over HTTPS field for an HTTPS resolver")
	}
	if (c.ClientCert == "") != (c.ClientKey == "") {
		return errors.New("mTLS requires both a client certificate and a private key")
	}
	for _, name := range []*string{&c.ClientCert, &c.ClientKey, &c.CACert} {
		if *name != "" {
			p, _, err := settingsPath(*name, false, 16<<20)
			if err != nil {
				return errors.New("expected existing local PEM certificate and key files up to 16 MiB")
			}
			*name = p
		}
	}
	return prepareDebug(c)
}

func newConfiguredSession(c command, o cp.Options) (*cp.Session, error) {
	if err := c.applyCore(&o); err != nil {
		return nil, err
	}
	o.ClientCert, o.ClientKey, o.CACert = c.ClientCert, c.ClientKey, c.CACert
	o.IPVersion = c.IPVersion
	o.DNS = c.PreferredDNS
	if c.DNSOverHTTPS != "" {
		o.DNS = c.DNSOverHTTPS
	}
	if c.UseKeepAlive != nil {
		o.DisableKeepAlive = !*c.UseKeepAlive
	}
	var next *cp.Session
	var err error
	if c.preset != nil {
		next, err = c.preset.NewSession(o)
	} else {
		next, err = cp.NewSession(c.Profile, o)
	}
	if err != nil {
		// Parser errors can contain the file path or a raw resolver URL.
		if o.ClientCert != "" || o.CACert != "" || o.DNS != "" {
			return nil, errors.New("cannot start session, check the profile, DNS and PEM settings")
		}
		return nil, err
	}
	if c.ProfileFilePath != "" {
		settings := profileOf(c)
		if c.preset != nil {
			// A private label is not a reusable catalog reference.
			settings.Profile = ""
		}
		data, err := json.MarshalIndent(settings, "", "  ")
		if err != nil || saveResponse(c.ProfileFilePath, append(data, '\n')) != nil {
			next.Close()
			return nil, errors.New("cannot create new profile file")
		}
	}
	return next, nil
}
