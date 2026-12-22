package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	cp "github.com/curlpro/curlpro"
)

// A snapshot never leaves the active BAS client. Only the slot name is exposed.
var slotName = regexp.MustCompile(`^[A-Za-z0-9_-]{1,48}$`)
var prefName = regexp.MustCompile(`^curlpro_pref_[a-zA-Z0-9_]{1,64}$`)

func (v *client) cookies(c command) (result, error) {
	if c.Op == "frombrowser" || c.Op == "tobrowser" {
		if c.Op == "frombrowser" && c.AllCookies {
			return v.importBrowserCookies(c)
		}
		return v.preference(c)
	}
	if !slotName.MatchString(c.Snapshot) {
		return nil, errors.New("invalid snapshot name")
	}
	data, found := v.snapshots[c.Snapshot]
	if c.Op == "savecookies" {
		if v.snapshots == nil {
			v.snapshots = make(map[string][]cp.Cookie)
		}
		if !found && len(v.snapshots) >= 16 {
			return nil, errors.New("maximum 16 cookie snapshots per client")
		}
		data = v.session.Cookies()
		v.snapshots[c.Snapshot] = data
	} else {
		if !found {
			return nil, errors.New("no snapshot in this client")
		}
		switch c.Mode {
		case "replace", "":
			if err := v.session.ClearCookies(); err != nil {
				return nil, err
			}
		case "merge":
		default:
			return nil, errors.New("expected replace or merge")
		}
		if err := v.session.SetCookies(data); err != nil {
			return nil, err
		}
	}
	return result{"snapshot": c.Snapshot, "count": len(data)}, nil
}

// Compatibility for projects saved before bulk import, and for writing a
// single project preference back to the browser.
func (v *client) preference(c command) (result, error) {
	if !prefName.MatchString(c.Name) {
		return nil, errors.New("expected curlpro_pref_ followed by a preference name")
	}
	u, err := url.Parse(c.Origin)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") ||
		(u.Scheme != "https" && !(u.Scheme == "http" && (u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1" || u.Hostname() == "::1"))) {
		return nil, errors.New("expected an HTTPS origin or a local test origin")
	}
	origin := u.Scheme + "://" + u.Host
	secure := u.Scheme == "https"
	if c.Op == "frombrowser" {
		var pref struct {
			Origin, Name, Value string
			Found               bool
		}
		if json.Unmarshal([]byte(c.Page), &pref) != nil || pref.Origin != origin || pref.Name != c.Name || !pref.Found {
			return nil, errors.New("preference not found on the specified origin")
		}
		hc := http.Cookie{Name: c.Name, Value: pref.Value}
		if hc.Valid() != nil || len(pref.Value) > 2048 {
			return nil, errors.New("invalid preference")
		}
		err := v.session.SetCookies([]cp.Cookie{{Name: c.Name, Value: pref.Value, Domain: u.Hostname(), HostOnly: true, Path: "/", Secure: secure, SameSite: "Strict"}})
		return result{}, err
	}
	for _, pref := range v.session.Cookies() {
		if pref.Name != c.Name || !strings.EqualFold(pref.Domain, u.Hostname()) || !pref.HostOnly || pref.HTTPOnly || pref.Partition != "" || pref.PartitionKey != nil ||
			pref.Path != "/" || (!secure && pref.Secure) || (pref.Expires != 0 && pref.Expires <= time.Now().Unix()) {
			continue
		}
		hc := http.Cookie{Name: c.Name, Value: pref.Value, Path: "/", Secure: secure, SameSite: http.SameSiteStrictMode}
		if hc.Valid() != nil || len(pref.Value) > 2048 {
			return nil, errors.New("invalid preference")
		}
		if pref.Expires > 0 {
			hc.Expires = time.Unix(pref.Expires, 0).UTC()
		}
		return result{"origin": origin, "preference": hc.String()}, nil
	}
	return nil, errors.New("no eligible project preference on the specified origin")
}
