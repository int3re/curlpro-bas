package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	cp "github.com/curlpro/curlpro"
)

// This data goes only to Studio's HTTP panel. The separate debug log never
// receives URLs, headers, request bodies, response bodies or credentials.
type panelRow struct {
	Dashboard                                       string
	Times                                           [5]float64
	Method, URL, Mime, SentHeaders, ReceivedHeaders string
	Status, SentBytes, ReceivedBytes                int
	SentData, ReceivedData                          []byte `json:"-"`
	SentBinary, ReceivedBinary                      bool
}

var panelSequence atomic.Uint64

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

func binaryBody(body []byte) bool {
	return !utf8.Valid(body) || bytes.IndexByte(body, 0) >= 0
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

// Consume intermediate exchanges as they happen. Only the final header event
// waits for the response body. Replaying Response.History would duplicate rows.
func (v *client) panelAttempt(c command, r cp.Request, requestID uint64, attempt int, send func(panelRow)) (*cp.Response, error) {
	info := fmt.Sprintf("CurlPro %s · client %d · profile %s · request #%d · attempt %d/%d", cp.Version, c.panelClient, v.config.Profile, requestID, attempt, max(c.Attempts, 1))
	if v.config.Device != "" {
		info += " · device " + v.config.Device
	}
	if c.panelJob != 0 {
		info += fmt.Sprintf(" · job %d", c.panelJob)
	}
	info += "\n" + v.panelOptions(r)
	start := time.Now()
	var final cp.Exchange
	r.TraceBodyLimit = v.responseLimit(c.ContentLengthLimit)
	r.OnExchange = func(e cp.Exchange) {
		if e.Kind == "response" || e.Kind == "failure" {
			final = e
			return
		}
		send(exchangeRow(e, info))
	}
	resp, err := v.attempt(r, c.ContentLengthLimit)
	if final.Kind == "" {
		// Validation may fail before the first network event.
		final = cp.Exchange{Method: r.Method, Kind: "failure", Err: err, Elapsed: time.Since(start)}
		final.URL = r.URL
	}
	if resp != nil {
		final.Response = *resp
		final.Err = err
		final.BodyIncomplete = err != nil
	}
	info += fmt.Sprintf("Total elapsed: %v\n", time.Since(start).Round(time.Microsecond))
	send(exchangeRow(final, info))
	return resp, err
}

func panelError(err error) string {
	if code := cp.Code(err); code != "" {
		return string(code)
	}
	return "transport error"
}

func exchangeRow(e cp.Exchange, info string) panelRow {
	label := fmt.Sprintf("Exchange #%d · %s", e.Sequence, e.Kind)
	if e.RetryDelay > 0 {
		label += fmt.Sprintf(" · retry delay %v", e.RetryDelay.Round(time.Microsecond))
	}
	row := panelRow{Method: e.Method, URL: e.URL, Status: e.Status,
		SentHeaders:  panelSent(e.Method, e.URL, e.Proto, e.RequestHeaders, info+label+"\n"),
		ReceivedData: e.Body, ReceivedBytes: len(e.Body)}
	if len(e.RequestHeaders) > 0 {
		row.SentData = e.RequestBody
		row.SentBytes = len(e.RequestBody)
	}
	response := &e.Response
	for name, values := range response.Headers {
		if strings.EqualFold(name, "Content-Type") && len(values) > 0 {
			row.Mime = values[0]
			break
		}
	}
	var headers strings.Builder
	if response.Status != 0 {
		fmt.Fprintf(&headers, "%s %d\n", response.Proto, response.Status)
	}
	headers.WriteString(panelHeaders(response.RawHeaders, response.Headers))
	if len(response.Trailers) > 0 {
		headers.WriteString("\n--- Trailers ---\n" + panelHeaders(response.TrailersRaw, response.Trailers))
	}
	for _, interim := range response.Interim {
		fmt.Fprintf(&headers, "\n--- Interim HTTP %d ---\n%s", interim.Status, panelHeaders(nil, interim.Headers))
	}
	fmt.Fprintf(&headers, "\n--- CurlPro ---\n%s\nElapsed: %v\n", label, e.Elapsed.Round(time.Microsecond))
	if e.BodyIncomplete {
		headers.WriteString("Incomplete body · read interrupted or configured limit reached\n")
	}
	if e.Err != nil {
		prefix := "Error"
		if e.Kind == "response" {
			prefix = "Read error"
		}
		if cp.Code(e.Err) == cp.CodeCORS {
			prefix = "CORS preflight refused"
		}
		fmt.Fprintf(&headers, "%s · %s\n", prefix, panelError(e.Err))
	}
	if response.Cache != "" {
		fmt.Fprintf(&headers, "Cache: %s\n", response.Cache)
	}
	if response.Conn != nil {
		conn := *response.Conn
		row.Times[0], row.Times[1], row.Times[2] = conn.DNSMS, max(0, conn.ConnectMS-conn.DNSMS), conn.TLSMS
		fmt.Fprintf(&headers, "Peer certificates: %d\n", len(conn.PeerCerts))
		conn.PeerCerts = nil
		conn.Proxy = panelURL(conn.Proxy)
		data, _ := json.MarshalIndent(conn, "", "  ")
		fmt.Fprintf(&headers, "Connection: %s\n", data)
	}
	if response.Timing != nil {
		row.Times[3] = response.Timing.WaitMS
		if response.Timing.BodyMS != nil {
			row.Times[4] = *response.Timing.BodyMS
		}
		data, _ := json.Marshal(response.Timing)
		fmt.Fprintf(&headers, "Timing: %s\n", data)
	}
	row.ReceivedHeaders = headers.String()
	return row
}

// The connection owns the callback. Reset, replacement, cancellation and
// automatic control frames all use it, even outside a standalone WS action.
func socketPanel(address, profile string, clientID int, send func(panelRow)) func(cp.WebSocketEvent) {
	id := panelSequence.Add(1)
	start := time.Now()
	var mu sync.Mutex
	seq := 0
	return func(e cp.WebSocketEvent) {
		mu.Lock()
		defer mu.Unlock()
		seq++
		info := fmt.Sprintf("WebSocket #%d · client %d · profile %s · event %d", id, clientID, profile, seq)
		if e.Handshake != nil {
			kind := "upgrade"
			if e.Err != nil {
				kind = "upgrade failed"
			}
			row := exchangeRow(cp.Exchange{Response: *e.Handshake, Sequence: seq, Kind: kind, Method: "GET", Elapsed: time.Since(start), Err: e.Err, BodyIncomplete: e.BodyIncomplete}, info+"\n")
			row.ReceivedHeaders += info + "\n"
			send(row)
			return
		}
		direction, arrow := "received", "←"
		if e.Outgoing {
			direction, arrow = "sent", "→"
		}
		op := map[byte]string{0: "CONT", 1: "TEXT", 2: "BINARY", 8: "CLOSE", 9: "PING", 10: "PONG"}[e.Opcode]
		if op == "" {
			op = fmt.Sprintf("0x%X", e.Opcode)
		}
		label := op
		switch e.Kind {
		case "message":
			label = "MSG"
		case "error":
			label = "ERROR"
		}
		details := fmt.Sprintf("%s\n+%v · %s · %s · %s · %d bytes\n", info, time.Since(start).Round(time.Microsecond), direction, e.Kind, op, len(e.Payload))
		if e.Kind == "frame" {
			details += fmt.Sprintf("Opcode: 0x%X · FIN: %t · RSV1: %t · MASK: %t\n", e.Opcode, e.FIN, e.RSV1, e.Masked)
		}
		if e.Kind == "message" {
			details += "Decoded message · not an additional frame\n"
		}
		if e.Opcode == 8 {
			details += fmt.Sprintf("Close: %d %q\n", e.CloseCode, e.CloseReason)
		}
		if e.Err != nil {
			details += "Error: " + panelError(e.Err) + "\n"
		}
		row := panelRow{Method: arrow + " " + label, URL: address, SentHeaders: details, ReceivedHeaders: details}
		binary := e.Opcode == 2 || e.Opcode == 8 || e.RSV1
		if e.Outgoing {
			row.SentData, row.SentBytes, row.SentBinary = e.Payload, len(e.Payload), binary
		} else {
			row.ReceivedData, row.ReceivedBytes, row.ReceivedBinary = e.Payload, len(e.Payload), binary
		}
		send(row)
	}
}
