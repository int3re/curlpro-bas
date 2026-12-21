package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	cp "github.com/curlpro/curlpro"
)

func TestHeaderPairMustMatchTheNamedHeader(t *testing.T) {
	h := map[string][]string{"X-Note": {"X-Expected: yes"}, "X-Expected": {"no"}}
	if checkHeaders(h, "X-Expected: yes", false) || !checkHeaders(h, "X-Expected: yes", true) {
		t.Fatal("a header value was mistaken for a different header")
	}
	if !checkHeaders(h, "x-EXPECTED: no", false) || !checkHeaders(h, "yes", false) {
		t.Fatal("case-insensitive name or plain fragment did not match")
	}
}

func TestContentReadJSONValidation(t *testing.T) {
	var th thread
	defer th.close()
	read := command{Op: "content", Charset: "auto", requestFields: requestFields{ContentAsJson: true}}
	th.clients[0] = &client{last: result{"body": "not-json"}}
	if _, err := th.run(context.Background(), read); err == nil {
		t.Fatal("invalid JSON returned as a successful response")
	}
	if got := asyncCall(t, &th, command{Op: "content"})["body"]; got != "not-json" {
		t.Fatal("failed conversion lost the stored response")
	}
	th.clients[0].last = result{"body": "false"}
	if got := asyncCall(t, &th, read)["body"]; got != "false" {
		t.Fatal("JSON false must survive parsing")
	}
	read.Charset = "base64"
	if _, err := th.run(context.Background(), read); err == nil {
		t.Fatal("Base64 is not a JSON encoding")
	}
}

func TestRequestStatusAndTextChecks(t *testing.T) {
	for _, bad := range []string{"099", "600", "200-199", "200-", "2xx", "400-450-499", ",;", "200,+204"} {
		if _, err := parseStatusList(bad); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
	resp := &cp.Response{Status: 203, Body: []byte(`{"a":"one,two"}`), Headers: map[string][]string{"X-Multi": {"one", "two"}}}
	var c command
	if err := json.Unmarshal([]byte(`{"inputvalidcodes":"200,201;202 – 204\n300 400","inputvalidbody":"missing\none,two","inputvalidheaders":"x-multi: two","contentasjson":true,"contentnotempty":true}`), &c); err != nil {
		t.Fatal(err)
	}
	codes, err := parseStatusList(c.InputValidCodes)
	if err != nil || len(codes) != 5 || !c.ContentAsJson || !c.ContentNotEmpty {
		t.Fatal("input settings", c, codes, err)
	}
	if _, err := responseResult(resp, c, codes); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []requestFields{
		{InputValidCodes: "401"},
		{InputValidCodes: "200-299", NotContainsCode: true},
		{InputValidBody: "missing"},
		{InputValidBody: "foo\none,two", NotContainsBodyText: true},
		{InputValidHeaders: "X-Other"},
		{InputValidHeaders: "one\nmissing", NotContainsHeadersText: true},
	} {
		codes, err := parseStatusList(bad.InputValidCodes)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := responseResult(resp, command{requestFields: bad}, codes); err == nil {
			t.Errorf("passed with %+v", bad)
		}
	}
	c.NotContainsCode, c.NotContainsBodyText, c.NotContainsHeadersText = true, true, true
	c.InputValidBody, c.InputValidHeaders = "none", "X-Other"
	codes, _ = parseStatusList("300-599")
	if _, err := responseResult(resp, c, codes); err != nil {
		t.Fatal(err)
	}
	resp.Body = []byte(`{"incomplete":`)
	if _, err := responseResult(resp, c, codes); err == nil {
		t.Fatal("invalid JSON passed")
	}
	c.ContentAsJson = false
	resp.Body = nil
	if _, err := responseResult(resp, c, codes); err == nil {
		t.Fatal("empty body passed")
	}
}

func TestRequestRedirectHeadersAndTranscoding(t *testing.T) {
	const raw = "{\"word\":\"\xcf\xf0\xe8\xe2\xe5\xf2\"}"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/first":
			w.Header().Set("X-Example", "first")
			http.Redirect(w, r, "/second", 302)
		case "/second":
			w.Header().Set("X-Example", "second")
			http.Redirect(w, r, "/final", 307)
		default:
			w.Header().Set("Content-Type", "application/json; charset=windows-1251")
			w.Header().Add("X-Example", "third")
			w.Header().Add("X-Example", "fourth")
			_, _ = w.Write([]byte(raw))
		}
	}))
	defer server.Close()
	var th thread
	defer th.close()
	c := command{Op: "request", URL: server.URL + "/first", Method: "GET", Charset: "auto"}
	c.GetAllRedirectHeaders, c.ContentAsJson, c.InputValidBody = true, true, "Привет"
	for _, rollback := range []bool{false, true} {
		c.Rollback = rollback
		c.FilePath = filepath.Join(t.TempDir(), "raw.bin")
		out, err := th.run(context.Background(), c)
		if err != nil {
			t.Fatal(err)
		}
		if out["body"] != `{"word":"Привет"}` {
			t.Fatal("decoded body")
		}
		chain := out["allheaders"].([]result)
		if len(chain) != 3 || chain[0]["status"] != 302 || chain[1]["status"] != 307 || chain[2]["status"] != 200 {
			t.Fatal("missing redirect history")
		}
		for i, label := range []string{"first", "second", "third"} {
			headers := http.Header(chain[i]["headers"].(map[string][]string))
			if headers.Get("X-Example") != label {
				t.Fatal("wrong hop headers", i)
			}
		}
		if chain[2]["raw"] == nil || chain[0]["raw"] != nil {
			t.Fatal("incorrect raw headers")
		}
		if b, err := os.ReadFile(c.FilePath); err != nil || string(b) != raw {
			t.Fatal("original bytes")
		}
		for label, want := range map[string]string{"windows-1251": `{"word":"Привет"}`, "auto": `{"word":"Привет"}`, "base64": base64.StdEncoding.EncodeToString([]byte(raw))} {
			body, err := th.run(context.Background(), command{Op: "content", Charset: label})
			if err != nil || body["body"] != want {
				t.Fatal("re-decoding", label, err)
			}
		}
	}
}

func TestRequestRetryAndLimits(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) < 3 {
			w.WriteHeader(503)
		}
		_, _ = w.Write([]byte("abcd"))
	}))
	defer server.Close()
	var th thread
	defer th.close()
	c := command{Op: "request", Method: "GET", URL: server.URL + "/private?private=true", Attempts: 3, RetryDelay: 1}
	c.InputValidCodes, c.ContentLengthLimit = "200", 4
	c.DelayPow, c.LogRetryErrors, c.ActionName = true, true, "Request name"
	out, err := th.run(context.Background(), c)
	if err != nil {
		t.Fatal(err)
	}
	log := out["retrylog"].([]string)
	if calls.Load() != 3 || len(log) != 2 || !strings.Contains(log[0], "1 ms") || !strings.Contains(log[1], "2 ms") || strings.Contains(strings.Join(log, " "), "private") {
		t.Fatal("incorrect retry report")
	}
	c.ContentLengthLimit = 3
	c.Attempts = 2
	out, err = th.run(context.Background(), c)
	if err == nil || !strings.HasPrefix(err.Error(), "Request name: ") || len(out["retrylog"].([]string)) != 1 || out["body"] != nil {
		t.Fatal("expected byte limit error with retry report")
	}
	count := calls.Load()
	for _, bad := range []command{
		{Charset: "unknown-encoding"},
		{Charset: "base64", requestFields: requestFields{ContentAsJson: true}},
		{requestFields: requestFields{InputValidCodes: "2xx"}},
		{requestFields: requestFields{ContentLengthLimit: -1}},
	} {
		bad.Op, bad.Method, bad.URL = "request", "POST", server.URL
		if _, err := th.run(context.Background(), bad); err == nil {
			t.Fatal("accepted invalid request")
		}
	}
	if count != calls.Load() {
		t.Fatal("invalid settings sent a POST")
	}
}
