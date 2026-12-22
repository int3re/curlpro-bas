package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	cp "github.com/curlpro/curlpro"
	"golang.org/x/net/websocket"
)

func panelTestClient(t *testing.T) *client {
	t.Helper()
	if _, err := profiles(); err != nil {
		t.Fatal(err)
	}
	v := new(client)
	t.Cleanup(func() { v.close() })
	if err := v.configure(command{Profile: defaultProfile}); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestPanelCookiePartition(t *testing.T) {
	v := &client{config: command{settingsFields: settingsFields{coreFields: coreFields{
		CookiePartitionMode: "cross-site", CookiePartitionSite: "https://a.test"}}}}
	for _, r := range []cp.Request{{}, {CookiePartition: &cp.CookiePartitionKey{OpaqueID: "private-context", HasCrossSiteAncestor: true}}} {
		data := v.panelOptions(r)
		var report map[string]any
		if json.Unmarshal([]byte(strings.TrimPrefix(data, "Options: ")), &report) != nil {
			t.Fatal("invalid panel metadata")
		}
		ctx, ok := report["configured_cookie_partition"].(map[string]any)
		if !ok || ctx["has_cross_site_ancestor"] != true || strings.Contains(data, "private-context") {
			t.Fatal("partition metadata lost or exposed ID")
		}
		if r.CookiePartition != nil && (ctx["source"] != "request" || ctx["opaque"] != true) {
			t.Fatal("request context missing")
		}
	}
}

func TestPanelLocalRedirect(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/redirect" {
			w.Header().Add("Set-Cookie", "redirect_cookie=transferred; Path=/; HttpOnly")
			http.Redirect(w, r, "/ok", http.StatusSeeOther)
			return
		}
		w.Header().Add("X-Answer", "one")
		w.Header().Add("X-Answer", "two")
		w.Header().Add("Set-Cookie", "session=visible; Path=/; HttpOnly")
		w.Header().Add("Set-Cookie", "second=two; Path=/; SameSite=Lax")
		w.Header().Set("Content-Type", "text/plain")
		w.WriteHeader(201)
		w.Write([]byte("ready"))
	}))
	defer server.Close()
	if _, err := profiles(); err != nil {
		t.Fatal(err)
	}
	for _, stream := range []bool{false, true} {
		v := new(client)
		defer v.close()
		if err := v.configure(command{Profile: "random"}); err != nil {
			t.Fatal(err)
		}
		r := cp.Request{Method: "POST", URL: server.URL + "/redirect?token=hidden", Body: []byte("sample"), Ctx: context.Background(), TrackCookies: stream, CaptureRequestHeaders: true}
		v.session.SetHeader("X-Test", "demo")
		var rows []panelRow
		c := command{panelClient: 3, panelJob: 12, Attempts: 3}
		_, err := v.panelAttempt(c, r, 11, 2, func(row panelRow) { rows = append(rows, row) })
		if err != nil {
			t.Fatal(err)
		}
		if len(rows) != 2 {
			t.Fatalf("stream=%v: got %d rows", stream, len(rows))
		}
		a, b := rows[0], rows[1]
		if a.Status != 303 || a.Method != "POST" || string(a.SentData) != "sample" || !strings.Contains(strings.ToLower(a.SentHeaders), "x-test: demo") {
			t.Error("wrong initial request")
		}
		if b.Status != 201 || b.Method != "GET" || b.SentBytes != 0 || b.Mime != "text/plain" || string(b.ReceivedData) != "ready" {
			t.Error("wrong redirected request")
		}
		for _, token := range []string{"client 3", "job 12", "attempt 2/3", v.config.Profile, v.config.Device} {
			if token == "" || !strings.Contains(b.SentHeaders, token) {
				t.Errorf("missing request metadata %q", token)
			}
		}
		for _, token := range []string{"connection:", "timing:", "x-answer: one", "x-answer: two", "set-cookie: session=visible; path=/; httponly", "set-cookie: second=two; path=/; samesite=lax"} {
			if !strings.Contains(strings.ToLower(b.ReceivedHeaders), token) {
				t.Errorf("missing response metadata %q", token)
			}
		}
		if !strings.Contains(a.SentHeaders, "token=hidden") || !strings.Contains(b.SentHeaders, "redirect_cookie=transferred") {
			t.Error("lost request URL or actual redirected cookie")
		}
		if strings.Index(b.ReceivedHeaders, "Set-Cookie:") > strings.Index(b.ReceivedHeaders, "--- CurlPro ---") {
			t.Error("diagnostics precede the HTTP headers")
		}
	}
}

func TestPanelBodyAndError(t *testing.T) {
	const url = "https://example.test/a?z=1&z=2&b=%20"
	if panelURL(url) != url {
		t.Error("lost original URL spelling")
	}
	if strings.Contains(panelURL("https://hidden:hidden@example.test/a?access_token=hidden#hidden"), "hidden") {
		t.Error("proxy metadata leaked")
	}
	fail := exchangeRow(cp.Exchange{Method: "GET", Kind: "failure", Err: errors.New("hidden")}, "")
	if fail.Status != 0 || strings.Contains(fail.ReceivedHeaders, "hidden") {
		t.Error("wrong failure report")
	}
	for _, b := range [][]byte{bytes.Repeat([]byte("long 🐋"), 50000), {0, 1, 2, 255}, {255, 254, 1}} {
		row := exchangeRow(cp.Exchange{Response: cp.Response{RequestHeaders: [][2]string{{"Host", "test"}}, Body: b}, RequestBody: b}, "")
		if !bytes.Equal(row.SentData, b) || !bytes.Equal(row.ReceivedData, b) || row.SentBytes != len(b) || row.ReceivedBytes != len(b) || binaryBody(b) != (b[0] != 'l') {
			t.Fatal("body was lost or mislabeled")
		}
	}
}

func TestPanelFullHeaders(t *testing.T) {
	long := strings.Repeat("cookie-value-", 7000)
	fields := [][2]string{{"Cookie", "session=one; empty=; long=" + long}, {"Cookie", "scoped=two"},
		{"Authorization", "Bearer test-only"}, {"X-API-Key", "test-key"}, {"Referer", "https://example.test/?token=sample"}}
	text := panelSent("GET", "https://example.test/", "HTTP/2.0", fields, "Options: {}\n")
	for _, field := range fields {
		if !strings.Contains(text, field[0]+": "+field[1]+"\n") {
			t.Errorf("lost full %s", field[0])
		}
	}
	if !strings.Contains(text, "--- Cookies (4) ---\nsession=one\nempty=\nlong="+long+"\nscoped=two\n") {
		t.Fatal("cookie list incomplete")
	}
	if strings.Contains(text, "[redacted]") {
		t.Fatal("masked local headers")
	}
	response := [][2]string{{"Set-Cookie", "same=root; Path=/; HttpOnly"}, {"set-cookie", "same=nested; Path=/api; SameSite=None; Secure; Partitioned"}}
	if got := panelHeaders(response, nil); got != "Set-Cookie: same=root; Path=/; HttpOnly\nset-cookie: same=nested; Path=/api; SameSite=None; Secure; Partitioned\n" {
		t.Fatalf("merged or altered cookies: %q", got)
	}
	if got := panelHeaders(nil, map[string][]string{"Set-Cookie": {"one=1", "two=2"}}); strings.Count(got, "Set-Cookie:") != 2 {
		t.Fatal("merged map values")
	}
}

func TestPanelCrossOriginHeaders(t *testing.T) {
	seen := make(chan http.Header, 1)
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen <- r.Header.Clone()
		w.Write([]byte("ok"))
	}))
	defer target.Close()
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Add("Set-Cookie", "origin_only=one; Path=/; HttpOnly")
		http.Redirect(w, r, strings.Replace(target.URL, "127.0.0.1", "localhost", 1), 302)
	}))
	defer origin.Close()
	v := panelTestClient(t)
	r := cp.Request{Method: "GET", URL: origin.URL, CaptureRequestHeaders: true,
		Headers: map[string]string{"Authorization": "Bearer local-test"}}
	var rows []panelRow
	_, err := v.panelAttempt(command{}, r, 1, 1, func(row panelRow) { rows = append(rows, row) })
	if err != nil {
		t.Fatal(err)
	}
	wire := <-seen
	if len(rows) != 2 || !strings.Contains(rows[0].SentHeaders, "Bearer local-test") {
		t.Fatal("initial authorization missing")
	}
	if wire.Get("Authorization") != "" || wire.Get("Cookie") != "" || strings.Contains(rows[1].SentHeaders, "Bearer local-test") || strings.Contains(rows[1].SentHeaders, "origin_only=") {
		t.Fatal("reported another origin's credentials")
	}
}

func TestPanelInterruptedResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, rw, _ := w.(http.Hijacker).Hijack()
		defer conn.Close()
		rw.WriteString("HTTP/1.1 200 OK\r\nSet-Cookie: interrupted=value; Path=/\r\nContent-Length: 100\r\n\r\nshort")
		rw.Flush()
	}))
	defer server.Close()
	v := panelTestClient(t)
	r := cp.Request{Method: "GET", URL: server.URL, CaptureRequestHeaders: true}
	var rows []panelRow
	resp, err := v.panelAttempt(command{}, r, 1, 1, func(row panelRow) { rows = append(rows, row) })
	if err == nil || resp == nil {
		t.Fatalf("expected partial response, got %v %v", resp, err)
	}
	if len(rows) != 1 || string(rows[0].ReceivedData) != "short" || !strings.Contains(rows[0].ReceivedHeaders, "Set-Cookie: interrupted=value") || !strings.Contains(rows[0].ReceivedHeaders, "Read error") {
		t.Fatal("lost headers on truncated response")
	}
}

func TestPanelConfiguredLimit(t *testing.T) {
	body := bytes.Repeat([]byte("abcd"), 20000)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write(body)
	}))
	defer server.Close()
	v := panelTestClient(t)
	for _, limit := range []int{len(body), len(body) - 1} {
		var rows []panelRow
		var c command
		c.ContentLengthLimit = limit
		_, err := v.panelAttempt(c, cp.Request{Method: "GET", URL: server.URL}, 1, 1, func(row panelRow) {
			rows = append(rows, row)
		})
		short := limit < len(body)
		if len(rows) != 1 || (err != nil) != short || !bytes.Equal(rows[0].ReceivedData, body[:limit]) ||
			strings.Contains(rows[0].ReceivedHeaders, "Incomplete body") != short {
			t.Fatalf("incorrect body or incomplete flag at limit %d: %v", limit, err)
		}
	}
}

func TestPanelRetryBodies(t *testing.T) {
	large := bytes.Repeat([]byte{0, 255, 1, 3}, 45000)
	var count atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if count.Add(1) == 1 {
			w.Header().Set("X-Answer", "temporary")
			w.WriteHeader(503)
			w.Write(large)
			return
		}
		w.Write([]byte("ready"))
	}))
	defer server.Close()
	v := panelTestClient(t)
	var rows []panelRow
	r := cp.Request{Method: "GET", URL: server.URL, Retry: &cp.RetryPolicy{Attempts: 2, Backoff: time.Millisecond}}
	resp, err := v.panelAttempt(command{}, r, 2, 1, func(row panelRow) { rows = append(rows, row) })
	if err != nil || len(rows) != 2 || count.Load() != 2 || resp.Status != 200 {
		t.Fatal("unexpected attempts", len(rows), err)
	}
	if rows[0].Status != 503 || !bytes.Equal(rows[0].ReceivedData, large) || !strings.Contains(rows[0].ReceivedHeaders, "retry-status") ||
		!strings.Contains(rows[0].ReceivedHeaders, "retry delay") || !strings.Contains(rows[0].ReceivedHeaders, "temporary") ||
		!strings.Contains(rows[1].SentHeaders, "Exchange #2") || string(rows[1].ReceivedData) != "ready" {
		t.Fatal("retry and terminal response were mixed")
	}
}

func TestSocketPanelEcho(t *testing.T) {
	server := httptest.NewServer(websocket.Server{Handler: func(ws *websocket.Conn) {
		defer ws.Close()
		var data []byte
		if websocket.Message.Receive(ws, &data) == nil {
			websocket.Message.Send(ws, data)
		}
		websocket.Message.Receive(ws, &data)
	}})
	defer server.Close()
	v := panelTestClient(t)
	var rows []panelRow
	address := "ws" + strings.TrimPrefix(server.URL, "http") + "/"
	ws, err := v.session.DialWebSocket(address, cp.WebSocketOptions{Timeout: 3 * time.Second,
		OnTrace: socketPanel(address, defaultProfile, 3, func(row panelRow) { rows = append(rows, row) })})
	if err != nil {
		t.Fatal(err)
	}
	b := []byte{0, 255, 2}
	if err = ws.Send(true, b); err != nil {
		t.Fatal(err)
	}
	if _, err = ws.Recv(); err != nil {
		t.Fatal(err)
	}
	ws.Close(1000, "ok")
	if len(rows) != 4 || rows[0].Status != 101 || !strings.Contains(strings.ToLower(rows[0].SentHeaders), "sec-websocket-key:") ||
		!strings.Contains(strings.ToLower(rows[0].ReceivedHeaders), "sec-websocket-accept:") ||
		!bytes.Equal(rows[1].SentData, b) || !bytes.Equal(rows[2].ReceivedData, b) || !rows[2].ReceivedBinary ||
		!strings.Contains(rows[3].SentHeaders, "Close: 1000") {
		t.Fatalf("incorrect WebSocket trace: %d rows", len(rows))
	}
}

func TestRandomSessionProfile(t *testing.T) {
	catalog, err := deviceProfiles()
	if err != nil {
		t.Fatal(err)
	}
	if len(catalog.h3) == 0 || len(catalog.all) == 0 {
		t.Fatal("empty built-in device catalog")
	}
	for _, name := range catalog.h3 {
		p, err := cp.GetProfile(name)
		if err != nil || !p.HasDevices() || !p.HTTP3.Enabled() {
			t.Errorf("incompatible HTTP/3 candidate %q", name)
		}
	}
	t.Logf("%d installed profiles with devices, %d support HTTP/3", len(catalog.all), len(catalog.h3))
	v := new(client)
	defer v.close()
	if err := v.configure(command{Profile: "random"}); err != nil {
		t.Fatal(err)
	}
	profile, device := v.config.Profile, v.config.Device
	p, err := cp.GetProfile(profile)
	if err != nil {
		t.Fatal(err)
	}
	if d, err := p.PickDevice(device); err != nil || d.Name != device || device == "" {
		t.Error("incompatible selected device")
	}
	if _, err := v.execute(context.Background(), command{Op: "proxy"}); err != nil {
		t.Fatal(err)
	}
	if profile != v.config.Profile || device != v.config.Device {
		t.Error("client changed device without a new session")
	}
	if err := v.configure(command{Profile: defaultProfile}); err != nil {
		t.Fatal(err)
	}
	if v.config.randomProfile || v.config.Device != "" || v.config.Profile != defaultProfile {
		t.Error("manual profile retained random device")
	}
}
