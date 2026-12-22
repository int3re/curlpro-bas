package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	cp "github.com/curlpro/curlpro"
)

// This data goes only to Studio's HTTP panel. The separate debug log never
// receives URLs, headers, request bodies, response bodies or credentials.
type panelRow struct {
	Method, URL, Mime, SentHeaders, ReceivedHeaders string
	Status, SentBytes, ReceivedBytes                int
	SentData, ReceivedData                          []byte
}

const panelLimit = 64 << 10

var privateName = regexp.MustCompile("(?i)auth|cookie|secret|token|key|passw|passwd|session|signature|credential|bearer|csrf|xsrf|(^|[-_])sid($|[-_])")

func panelURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return "[invalid URL]"
	}
	u.User, u.Fragment, u.RawFragment = nil, "", ""
	if u.RawQuery != "" {
		values, err := url.ParseQuery(u.RawQuery)
		if err != nil {
			u.RawQuery = "redacted"
		} else {
			changed := false
			for name := range values {
				if privateName.MatchString(name) {
					values.Set(name, "redacted")
					changed = true
				}
			}
			if changed {
				u.RawQuery = values.Encode()
			}
		}
	}
	return u.String()
}

func panelField(name, value string) string {
	// This is the user's local HTTP inspector, not the debug log. Preserve
	// every value and every repeated field, including Cookie / Set-Cookie.
	return name + ": " + value + "\n"
}

func panelHeaders(raw [][2]string, h map[string][]string) string {
	var buf strings.Builder
	for _, pair := range raw {
		buf.WriteString(panelField(pair[0], pair[1]))
	}
	if len(raw) == 0 {
		for _, name := range slices.Sorted(maps.Keys(h)) {
			for _, value := range h[name] {
				buf.WriteString(panelField(name, value))
			}
		}
	}
	return buf.String()
}

func panelBody(body []byte) []byte {
	// Don't retain the source buffers of large downloads or multipart uploads.
	if len(body) > panelLimit {
		return []byte("[body larger than 64 KiB]")
	}
	if !utf8.Valid(body) || bytes.IndexByte(body, 0) >= 0 {
		return []byte("[binary body]")
	}
	return body
}

// Serializing the command or options would include proxy credentials,
// filenames and other fields that do not belong in the panel.
func (v *client) panelOptions(r cp.Request) string {
	seconds := func(value *time.Duration, fallback int) float64 {
		if value != nil {
			return value.Seconds()
		}
		return float64(fallback)
	}
	options := map[string]any{
		"protocol": r.Protocol, "new_connection": r.NewConnection,
		"total_s": seconds(r.Timeout, v.config.Timeout), "connect_s": seconds(r.ConnectTimeout, v.config.ConnectTimeout),
		"response_s": seconds(r.ResponseTimeout, v.config.ResponseTimeout), "idle_s": seconds(r.IdleTimeout, v.config.IdleTimeout),
		"cache": v.config.CacheEnabled, "cache_mode": r.CacheMode, "transport_retries": v.config.CoreRetries,
		"request_mode": r.Mode, "resource": r.Resource, "cross_origin": r.CrossOrigin,
		"tls_verify": !v.config.InsecureSkipVerify, "client_cert": v.config.ClientCert != "",
	}
	key, _ := v.config.coreFields.cookiePartition()
	source := "session"
	if r.CookiePartition != nil {
		key, source = r.CookiePartition, "request"
	}
	if key != nil {
		context := map[string]any{"source": source, "has_cross_site_ancestor": key.HasCrossSiteAncestor,
			"opaque": key.OpaqueID != "", "automatic": key.OpaqueID == "" && key.TopLevelSite == ""}
		if site, err := url.Parse(key.TopLevelSite); err == nil && site.Hostname() != "" {
			context["top_level_site"] = site.Scheme + "://" + site.Hostname()
		}
		// Report the configured scope without exposing an opaque context ID.
		options["configured_cookie_partition"] = context
	}
	for k, value := range map[string]*bool{
		"cookies": r.Cookies, "session_headers": r.SessionHeaders, "default_headers": r.DefaultHeaders,
		"follow_redirects": r.FollowRedirects, "decompress": r.Decompress, "preflight": r.Preflight,
	} {
		if value != nil {
			options[k] = *value
		}
	}
	if r.MaxRedirects != nil {
		options["max_redirects"] = *r.MaxRedirects
	}
	if r.Retry != nil {
		options["transport_retries"] = r.Retry.Attempts
	}
	data, _ := json.Marshal(options)
	return "Options: " + string(data) + "\n"
}

func panelSent(method, address, proto string, fields [][2]string, info string) string {
	var text strings.Builder
	fmt.Fprintf(&text, "%s %s %s\n", method, address, proto)
	text.WriteString(panelHeaders(fields, nil))
	if len(fields) == 0 {
		text.WriteString("[No outgoing header block recorded; cached or not sent]\n")
	}
	var cookies []string
	for _, field := range fields {
		if strings.EqualFold(field[0], "Cookie") {
			for _, pair := range strings.Split(field[1], ";") {
				if pair = strings.TrimSpace(pair); pair != "" {
					cookies = append(cookies, pair)
				}
			}
		}
	}
	if len(cookies) > 0 {
		fmt.Fprintf(&text, "\n--- Cookies (%d) ---\n%s\n", len(cookies), strings.Join(cookies, "\n"))
	}
	text.WriteString("\n--- CurlPro ---\n" + info)
	return text.String()
}

func (v *client) reportAttempt(c command, r cp.Request, response *cp.Response, failure error, attempt int, elapsed time.Duration, send func(panelRow)) {
	info := fmt.Sprintf("CurlPro %s · client %d · profile %s · attempt %d/%d", cp.Version, c.panelClient, v.config.Profile, attempt, max(c.Attempts, 1))
	if v.config.Device != "" {
		info += " · device " + v.config.Device
	}
	if c.panelJob != 0 {
		info += fmt.Sprintf(" · job %d", c.panelJob)
	}
	info += "\n" + v.panelOptions(r)
	method, body := r.Method, r.Body
	makeRow := func(address string, status int, proto string, fields [][2]string) panelRow {
		return panelRow{Method: method, URL: address, Status: status,
			SentHeaders: panelSent(method, address, proto, fields, info),
			SentData:    panelBody(body), SentBytes: len(body)}
	}
	if response == nil {
		row := makeRow(r.URL, 0, "", nil)
		row.ReceivedHeaders = fmt.Sprintf("CurlPro · %s · %v", cp.Code(failure), elapsed.Round(time.Microsecond))
		var cors *cp.CORSError
		if errors.As(failure, &cors) {
			row.Method, row.Status = "OPTIONS", cors.Status
			row.SentHeaders = panelSent("OPTIONS", cors.URL, "", nil, info)
			row.ReceivedHeaders = fmt.Sprintf("HTTP %d\n", cors.Status) + panelHeaders(nil, cors.Headers) + "\n--- CORS preflight refused ---\n"
		}
		send(row)
		return
	}
	pre := response.Preflights
	preflight := func(address string) {
		if len(pre) == 0 || pre[0].URL != address {
			return
		}
		p := pre[0]
		pre = pre[1:]
		if !p.Cached {
			send(panelRow{Method: "OPTIONS", URL: p.URL, Status: p.Status,
				SentHeaders:     panelSent("OPTIONS", p.URL, p.Proto, p.RequestHeaders, info+"CORS preflight\n"),
				ReceivedHeaders: fmt.Sprintf("%s %d\n", p.Proto, p.Status) + panelHeaders(p.RawHeaders, p.Headers)})
		}
	}
	for i, hop := range response.History {
		preflight(hop.URL)
		row := makeRow(hop.URL, hop.Status, hop.Proto, hop.RequestHeaders)
		row.ReceivedHeaders = fmt.Sprintf("%s %d\n", hop.Proto, hop.Status) + panelHeaders(hop.RawHeaders, hop.Headers) + fmt.Sprintf("\n--- Redirect %d ---\n", i+1)
		send(row)
		if hop.Status == 303 && method != "HEAD" || (hop.Status == 301 || hop.Status == 302) && method == "POST" {
			method, body = "GET", nil
		}
	}
	preflight(response.URL)
	row := makeRow(response.URL, response.Status, response.Proto, response.RequestHeaders)
	row.ReceivedBytes = len(response.Body)
	row.ReceivedData = panelBody(response.Body)
	for name, values := range response.Headers {
		if strings.EqualFold(name, "Content-Type") && len(values) > 0 {
			row.Mime = values[0]
			break
		}
	}
	var headers strings.Builder
	fmt.Fprintf(&headers, "%s %d\n", response.Proto, response.Status)
	headers.WriteString(panelHeaders(response.RawHeaders, response.Headers))
	if len(response.Trailers) > 0 {
		headers.WriteString("\n--- Trailers ---\n" + panelHeaders(response.TrailersRaw, response.Trailers))
	}
	for _, interim := range response.Interim {
		fmt.Fprintf(&headers, "\n--- Interim HTTP %d ---\n%s", interim.Status, panelHeaders(nil, interim.Headers))
	}
	fmt.Fprintf(&headers, "\n--- CurlPro ---\nElapsed: %v\n", elapsed.Round(time.Microsecond))
	if failure != nil {
		fmt.Fprintf(&headers, "Read error · %s\n", cp.Code(failure))
	}
	if response.Cache != "" {
		fmt.Fprintf(&headers, "Cache: %s\n", response.Cache)
	}
	if response.Conn != nil {
		conn := *response.Conn
		fmt.Fprintf(&headers, "Peer certificates: %d\n", len(conn.PeerCerts))
		conn.PeerCerts = nil
		conn.Proxy = panelURL(conn.Proxy)
		data, _ := json.MarshalIndent(conn, "", "  ")
		fmt.Fprintf(&headers, "Connection: %s\n", data)
	}
	if response.Timing != nil {
		data, _ := json.Marshal(response.Timing)
		fmt.Fprintf(&headers, "Timing: %s\n", data)
	}
	row.ReceivedHeaders = headers.String()
	send(row)
}
