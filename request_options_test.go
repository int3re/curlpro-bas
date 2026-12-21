package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	cp "github.com/curlpro/curlpro"
)

func TestRequestOptionFields(t *testing.T) {
	var c command
	if err := json.Unmarshal([]byte(`{"useproxy":false,"useheaders":false,"usecookies":false,"follow":true,"connecttimeout":5,"responsetimeout":60,"contenttype":"application/json"}`), &c); err != nil {
		t.Fatal(err)
	}
	var r cp.Request
	if err := applyRequestOptions(&r, c); err != nil {
		t.Fatal(err)
	}
	if r.Proxy == nil || *r.Proxy != "" || r.Cookies == nil || *r.Cookies || r.SessionHeaders == nil || *r.SessionHeaders || r.FollowRedirects == nil || !*r.FollowRedirects {
		t.Fatal("request switches not applied")
	}
	if r.ConnectTimeout == nil || *r.ConnectTimeout != 5*time.Second || r.ResponseTimeout == nil || *r.ResponseTimeout != time.Minute || r.Headers["Content-Type"] != "application/json" {
		t.Fatal("timeouts or content type not applied")
	}
	var plain cp.Request
	if err := applyRequestOptions(&plain, command{}); err != nil || plain.Proxy != nil || plain.Cookies != nil || plain.SessionHeaders != nil || plain.FollowRedirects != nil || plain.ConnectTimeout != nil || plain.ResponseTimeout != nil || plain.Headers != nil {
		t.Fatal("unset options must inherit session defaults")
	}
	for _, bad := range []command{{ResponseTimeout: 3601}, {ConnectTimeout: -1}, {ContentType: "text/plain\r\nBad: x"}} {
		if err := applyRequestOptions(&cp.Request{}, bad); err == nil {
			t.Fatalf("invalid options accepted: %+v", bad)
		}
	}
}

func TestRequestIsolationAndContent(t *testing.T) {
	// "Привет" in Windows-1251 is deliberately invalid UTF-8.
	const greeting = "\xcf\xf0\xe8\xe2\xe5\xf2"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/set":
			http.SetCookie(w, &http.Cookie{Name: "theme", Value: "blue", Path: "/"})
		case "/redirect":
			http.Redirect(w, r, "/inspect", http.StatusFound)
		case "/charset":
			w.Header().Set("Content-Type", "text/plain; charset=windows-1251")
			_, _ = w.Write([]byte(greeting))
		default:
			fmt.Fprintf(w, "%s|%s|%s", r.Header.Get("X-Example"), r.Header.Get("Cookie"), r.Header.Get("Content-Type"))
		}
	}))
	defer server.Close()
	var th thread
	defer th.close()
	call := func(c command) result {
		t.Helper()
		if c.Op == "request" {
			c.URL = server.URL + c.URL
		}
		out, err := th.run(context.Background(), c)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	off := false
	call(command{Op: "setheader", Name: "X-Example", Value: "stored"})
	call(command{Op: "request", Method: "GET", URL: "/set", UseCookies: &off})
	if got := call(command{Op: "request", Method: "GET", URL: "/inspect"})["body"]; got != "stored||" {
		t.Fatal(got)
	}
	call(command{Op: "request", Method: "GET", URL: "/set"})
	if got := call(command{Op: "request", Method: "GET", URL: "/redirect", Follow: &off})["status"]; got != 302 {
		t.Fatal(got)
	}
	if got := call(command{Op: "request", Method: "POST", URL: "/inspect", UseCookies: &off, UseHeaders: &off, ContentType: "application/json", Body: "{}"})["body"]; got != "||application/json" {
		t.Fatal(got)
	}
	if got := call(command{Op: "request", Method: "POST", URL: "/inspect", ContentType: "application/json", Headers: "content-type: text/plain", Body: "hello"})["body"]; got != "stored|theme=blue|text/plain" {
		t.Fatal(got)
	}
	if got := call(command{Op: "request", Method: "POST", URL: "/inspect", ContentType: "text/plain", Headers: "Content-Type:", Body: "hello"})["body"]; got != "stored|theme=blue|" {
		t.Fatal("an explicitly suppressed Content-Type must not be reintroduced", got)
	}
	if got := call(command{Op: "request", Method: "GET", URL: "/redirect"})["body"]; got != "stored|theme=blue|" {
		t.Fatal(got)
	}
	for _, encoding := range []string{"utf8", "base64"} {
		call(command{Op: "request", Method: "GET", URL: "/charset", Encoding: encoding})
		for _, label := range []string{"auto", "windows-1251"} {
			if got := call(command{Op: "content", Charset: label})["body"]; got != "Привет" {
				t.Fatalf("%s: %v", label, got)
			}
		}
		if got := call(command{Op: "content", Charset: "base64"})["body"]; got != base64.StdEncoding.EncodeToString([]byte(greeting)) {
			t.Fatal(got)
		}
		for _, label := range []string{"utf-8", "unknown-charset"} {
			if _, err := th.run(context.Background(), command{Op: "content", Charset: label}); err == nil {
				t.Fatalf("accepted %s", label)
			}
		}
	}
}
