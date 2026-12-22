package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/net/websocket"
)

func newWorkspace(t *testing.T) (*thread, func(command) result) {
	t.Helper()
	var th thread
	t.Cleanup(th.close)
	return &th, func(c command) result {
		t.Helper()
		out, err := th.run(t.Context(), c)
		if err != nil {
			t.Fatalf("%s/%s: %v", c.Op, c.ToolMode, err)
		}
		return out
	}
}

func TestClientIsolationAndScopes(t *testing.T) {
	th, run := newWorkspace(t)
	_, other := newWorkspace(t)
	var n atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n.Add(1)
		fmt.Fprint(w, r.URL.Query().Get("env"), "/", r.Header.Get("X-Example"))
	}))
	defer server.Close()
	run(command{Op: "tune", toolFields: toolFields{Selection: "base,query", Scope: "next", defaults: defaults{BaseAddress: server.URL, CommonQuery: "env=one"}}})
	q := command{Op: "request", Method: "GET", URL: "/demo"}
	q.PreviewOnly = true
	if run(q)["preview"] != true || n.Load() != 0 {
		t.Fatal("preview was sent")
	}
	q.PreviewOnly = false
	if run(q)["body"] != "one/" || n.Load() != 1 {
		t.Fatal("one-shot config was not used")
	}
	if _, err := th.run(t.Context(), q); err == nil {
		t.Fatal("one-shot config leaked")
	}
	run(command{Op: "manage", toolFields: toolFields{ToolMode: "rename", Alias: "QA"}})
	run(command{Op: "setheader", Name: "X-Example", Value: "kept"})
	c := command{Op: "tune", toolFields: toolFields{Selection: "base,query", defaults: defaults{BaseAddress: server.URL, CommonQuery: "env=two"}}}
	old := th.slot(0).session
	run(c)
	if old != th.slot(0).session {
		t.Fatal("base URL discarded transport")
	}
	c.Selection = "timeout"
	c.Timeout = 10
	c.Scope = "push"
	run(c)
	if run(q)["body"] != "two/kept" {
		t.Fatal("lost header")
	}
	run(command{Op: "tune", toolFields: toolFields{ToolMode: "pop"}})
	run(command{Op: "preset", toolFields: toolFields{ToolMode: "save", ConfigName: "test"}})
	run(command{Op: "manage", toolFields: toolFields{ToolMode: "select", Target: "2"}})
	run(command{Op: "preset", toolFields: toolFields{ToolMode: "load", ConfigName: "test"}})
	if run(q)["body"] != "two/" {
		t.Fatal("named config should exclude headers")
	}
	run(command{Op: "manage", toolFields: toolFields{ToolMode: "select", Target: "QA"}})
	run(command{Op: "reset", toolFields: toolFields{ToolMode: "custom", Selection: "headers,stats"}})
	if run(command{Op: "getstatus"})["status"] != 200 || th.slot(0).meter.Requests.Load() != 0 || run(q)["body"] != "two/" {
		t.Fatal("partial reset")
	}
	if other(command{Op: "manage", toolFields: toolFields{ToolMode: "inspect"}})["value"].(result)["alias"] != "" {
		t.Fatal("alias crossed threads")
	}
	if len(other(command{Op: "preset", toolFields: toolFields{ToolMode: "list"}})["value"].([]string)) != 0 {
		t.Fatal("preset crossed threads")
	}
	for _, bad := range []command{
		{Op: "tune", toolFields: toolFields{Selection: "profile"}, Profile: "missing-profile"},
		{Op: "reset", toolFields: toolFields{ToolMode: "custom", Selection: "base,typo"}},
		{Op: "settings", toolFields: toolFields{defaults: defaults{PerMinute: -1}}},
		{Op: "settings", toolFields: toolFields{defaults: defaults{BaseAddress: "broken"}}},
	} {
		if _, err := th.run(t.Context(), bad); err == nil {
			t.Fatalf("bad settings accepted for %s", bad.Op)
		}
	}
	if run(q)["body"] != "two/" {
		t.Fatal("invalid changes took effect")
	}
	run(command{Op: "reset", toolFields: toolFields{Target: "all", ToolMode: "full"}})
	for _, v := range th.clients {
		if v != nil && (v.session != nil || v.alias != "") {
			t.Fatal("full reset missed a client")
		}
	}
}

func TestComposeAndDocument(t *testing.T) {
	d := defaults{BaseAddress: "https://example.test/api/", CommonQuery: "z=last"}
	c := command{URL: "sample?b=1#test", toolFields: toolFields{DropEmpty: true, SortQuery: true, QueryPairs: "{\"a\":[\"test &?\",2,null],\"id\":9007199254740993}"}}
	if got, e := compose(d, c); e != nil || got != "https://example.test/api/sample?a=test+%26%3F&a=2&b=1&id=9007199254740993&z=last#test" {
		t.Fatal(got, e)
	}
	if got, e := compose(d, command{URL: "https://other.test/x"}); e != nil || got != "https://other.test/x" {
		t.Fatal(got, e)
	}
	for _, s := range []string{"bad", "key=x&b=2", "x=#test", "{\"a\":{}}"} {
		if _, e := queryLines(s, command{toolFields: toolFields{RawQuery: true}}); e == nil {
			t.Fatalf("accepted %q", s)
		}
	}
	th, run := newWorkspace(t)
	doc := command{Op: "document", toolFields: toolFields{Document: "{\"items\":[{\"id\":1},{\"id\":2}]}", PathQuery: "$.items[*].id", Schema: "{\"required\":[\"items\"]}"}}
	if fmt.Sprint(run(doc)["value"]) != "[1 2]" {
		t.Fatal("invalid selection")
	}
	for _, schema := range []string{"{\"$ref\":\"https://invalid.test/schema\"}", "{\"required\":[\"no\"]}", "["} {
		doc.Schema = schema
		if _, e := th.run(t.Context(), doc); e == nil {
			t.Fatal("expected invalid schema or validation failure")
		}
	}
}

func TestGroupAndPacing(t *testing.T) {
	th, run := newWorkspace(t)
	s := run(command{Op: "mock", toolFields: toolFields{ToolMode: "http", Items: "[{\"path\":\"/ok\",\"body\":\"ok\"},{\"path\":\"/bad\",\"status\":400},{\"path\":\"/delay\",\"delayMS\":800}]"}})["value"].(string)
	batch := command{Op: "batch", toolFields: toolFields{ToolMode: "success", Items: s + "/bad\n" + s + "/ok"}}
	if a := run(batch)["value"].([]result); len(a) != 1 || a[0]["body"] != "ok" {
		t.Fatal(a)
	}
	all := command{Op: "jobs", toolFields: toolFields{ToolMode: "all"}}
	if a := run(all)["value"].([]result); len(a) != 1 || a[0]["status"] != 400 {
		t.Fatal(a)
	}
	batch.ToolMode = "first"
	batch.Items = s + "/delay\n" + s + "/ok"
	if run(batch)["value"].([]result)[0]["body"] != "ok" {
		t.Fatal("wrong winner")
	}
	ids := th.slot(0).jobIDs()
	if len(ids) != 1 {
		t.Fatal(ids)
	}
	run(command{Op: "jobs", toolFields: toolFields{ToolMode: "cancel", JobList: fmt.Sprint(ids[0])}})
	if len(th.slot(0).jobs) > 0 {
		t.Fatal("cancel failed")
	}
	run(command{Op: "tune", toolFields: toolFields{Selection: "rate", defaults: defaults{PerSecond: 25}}})
	batch.ToolMode = "all"
	batch.Items = s + "/ok\n" + s + "/ok"
	start := time.Now()
	run(batch)
	if time.Since(start) < 35*time.Millisecond {
		t.Fatal("jobs bypassed gate")
	}
}

func TestDownloadContinuation(t *testing.T) {
	_, run := newWorkspace(t)
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("ETag", "\"object\"")
		switch calls.Add(1) {
		case 1:
			w.Header().Set("Content-Length", "10")
			io.WriteString(w, "0123")
		case 2:
			w.Header().Set("ETag", "\"different\"")
			w.Header().Set("Content-Range", "bytes 4-9/10")
			w.WriteHeader(206)
			io.WriteString(w, "456789")
		default:
			if r.Header.Get("Range") != "bytes=4-" || r.Header.Get("If-Range") != "\"object\"" {
				t.Error("wrong resume headers")
			}
			w.Header().Set("Content-Range", "bytes 4-9/10")
			w.WriteHeader(206)
			io.WriteString(w, "456789")
		}
	}))
	defer server.Close()
	c := command{Op: "download", URL: server.URL, FilePath: filepath.Join(t.TempDir(), "example.bin")}
	var w thread
	defer w.close()
	if _, e := w.run(t.Context(), c); e == nil {
		t.Fatal("truncated file")
	}
	c.ResumeDownload = true
	if _, e := w.run(t.Context(), c); e == nil {
		t.Fatal("different ETag")
	}
	if p := run(c)["value"].(progress); p.Percent != 100 || p.Bytes != 10 {
		t.Fatal(p)
	}
	b, e := os.ReadFile(c.FilePath)
	if e != nil || string(b) != "0123456789" {
		t.Fatal(string(b), e)
	}
	if _, e := w.run(t.Context(), c); e == nil {
		t.Fatal("overwriting destination")
	}
}

func TestRPCAndStream(t *testing.T) {
	_, run := newWorkspace(t)
	msg, e := readEvents(strings.NewReader("\ufeff: hello\r\nid: 1\r\nevent: test\r\ndata: a\r\ndata: b\r\n\r\ndata: skip\n\n"), 1)
	if e != nil || len(msg) != 1 || msg[0]["data"] != "a\nb" || msg[0]["id"] != "1" {
		t.Fatal(msg, e)
	}
	url := run(command{Op: "mock", toolFields: toolFields{ToolMode: "grpc"}})["value"].(string)
	data := run(command{Op: "grpc", URL: url, toolFields: toolFields{RPCMethod: "/grpc.health.v1.Health/Check", WaitSeconds: 3}})["value"].(result)
	if data["code"] != "OK" || data["base64"] != "CAE=" {
		t.Fatal("unexpected health response")
	}
}

func TestListenerReopensAndFilters(t *testing.T) {
	_, run := newWorkspace(t)
	var n atomic.Int32
	s := httptest.NewServer(websocket.Server{Handler: func(ws *websocket.Conn) {
		if n.Add(1) == 1 {
			websocket.Message.Send(ws, "ignore")
			return
		}
		websocket.Message.Send(ws, "event:2")
		var frame string
		websocket.Message.Receive(ws, &frame)
	}})
	defer s.Close()
	run(command{Op: "wsopen", URL: "ws" + strings.TrimPrefix(s.URL, "http"), Timeout: 3})
	run(command{Op: "listen", toolFields: toolFields{ToolMode: "start", AutoReconnect: true, Reconnects: 1}})
	x := run(command{Op: "listen", toolFields: toolFields{ToolMode: "wait", WaitSeconds: 5, Pattern: "^event:"}})
	if x["value"].(result)["body"] != "event:2" || n.Load() != 2 {
		t.Fatal(x)
	}
	run(command{Op: "listen", toolFields: toolFields{ToolMode: "stop"}})
}

func TestDashboardBoundaryAndRetention(t *testing.T) {
	th, run := newWorkspace(t)
	c := command{Op: "monitor", toolFields: toolFields{ToolMode: "start", MemoryMiB: 1, MaxRows: 2}}
	u, secret, _ := strings.Cut(run(c)["value"].(string), "#")
	v := th.slot(0)
	for i := 0; i < 3; i++ {
		v.reporter(command{}, 42)(panelRow{URL: "http://example.test/item?token=private", Method: "GET", Status: 200, SentHeaders: "X-Test: hello\nAuthorization: private\n", ReceivedData: []byte("body")})
	}
	read := func(key, origin string, status int) string {
		t.Helper()
		req, _ := http.NewRequest("GET", u+"rows", nil)
		req.Header.Set("Authorization", "Bearer "+key)
		req.Header.Set("Origin", origin)
		resp, e := http.DefaultClient.Do(req)
		if e != nil {
			t.Fatal(e)
		}
		defer resp.Body.Close()
		if resp.StatusCode != status {
			t.Fatal(resp.StatusCode)
		}
		b, _ := io.ReadAll(resp.Body)
		return string(b)
	}
	read("", "", 403)
	read(secret, "https://other.test", 403)
	body := read(secret, "", 200)
	var data struct {
		Rows []traceItem
		Used int
	}
	if json.Unmarshal([]byte(body), &data) != nil || strings.Contains(body, "private") || len(data.Rows) != 2 || data.Rows[0].ID != 2 || !data.Rows[0].MetadataOnly || data.Rows[0].In != "" || data.Used > 1<<20 {
		t.Fatal("dashboard retention or redaction failed")
	}
	c.ToolMode = "clear"
	run(c)
	if !strings.Contains(read(secret, "", 200), "\"rows\":[]") {
		t.Fatal("clear")
	}
	c.ToolMode = "stop"
	run(c)
	if watching(v.meter) {
		t.Fatal("dashboard still active")
	}
}
