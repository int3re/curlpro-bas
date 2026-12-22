package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	cp "github.com/curlpro/curlpro"
)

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
		resp, err := v.attempt(r, 0)
		if err != nil {
			t.Fatal(err)
		}
		var rows []panelRow
		c := command{panelClient: 3, panelJob: 12, Attempts: 3}
		v.reportAttempt(c, r, resp, nil, 2, time.Millisecond, func(row panelRow) { rows = append(rows, row) })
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

func TestPanelBodyLimitsAndError(t *testing.T) {
	const url = "https://example.test/a?z=1&z=2&b=%20"
	if panelURL(url) != url {
		t.Error("lost original URL spelling")
	}
	for _, s := range []string{
		panelURL("https://hidden:hidden@example.test/a?access_token=hidden#hidden"),
		string(panelBody(bytes.Repeat([]byte("hidden"), panelLimit))),
		string(panelBody([]byte("hidden\xff"))),
		string(panelBody([]byte("hidden\x00"))),
	} {
		if strings.Contains(s, "hidden") {
			t.Error("sensitive data not removed")
		}
	}
	var rows []panelRow
	v := new(client)
	v.reportAttempt(command{}, cp.Request{Method: "GET", URL: url}, nil, errors.New("hidden"), 1, time.Millisecond, func(r panelRow) { rows = append(rows, r) })
	if len(rows) != 1 || rows[0].Status != 0 || strings.Contains(rows[0].ReceivedHeaders, "hidden") {
		t.Error("wrong failure report")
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
	if string(panelBody([]byte(`{"cookies":"one=1"}`))) != `{"cookies":"one=1"}` {
		t.Fatal("ordinary JSON response hidden")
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
	v := new(client)
	defer v.close()
	if err := v.configure(command{Profile: defaultProfile}); err != nil {
		t.Fatal(err)
	}
	r := cp.Request{Method: "GET", URL: origin.URL, CaptureRequestHeaders: true,
		Headers: map[string]string{"Authorization": "Bearer local-test"}}
	response, err := v.attempt(r, 0)
	if err != nil {
		t.Fatal(err)
	}
	var rows []panelRow
	v.reportAttempt(command{}, r, response, nil, 1, time.Millisecond, func(row panelRow) { rows = append(rows, row) })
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
	v := new(client)
	defer v.close()
	if err := v.configure(command{Profile: defaultProfile}); err != nil {
		t.Fatal(err)
	}
	r := cp.Request{Method: "GET", URL: server.URL, CaptureRequestHeaders: true}
	resp, err := v.attempt(r, 0)
	if err == nil || resp == nil {
		t.Fatalf("expected partial response, got %v %v", resp, err)
	}
	var rows []panelRow
	v.reportAttempt(command{}, r, resp, err, 1, time.Millisecond, func(row panelRow) { rows = append(rows, row) })
	if len(rows) != 1 || !strings.Contains(rows[0].ReceivedHeaders, "Set-Cookie: interrupted=value") || !strings.Contains(rows[0].ReceivedHeaders, "Read error") {
		t.Fatal("lost headers on truncated response")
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
