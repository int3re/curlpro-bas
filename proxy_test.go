package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"golang.org/x/net/websocket"
)

func TestProxyChangeKeepsClientState(t *testing.T) {
	// Both routes terminate here. The second fixture answers CONNECT and
	// processes the tunneled requests itself, without forwarding any traffic.
	endpoint := func(route string) *httptest.Server {
		mux := http.NewServeMux()
		mux.Handle("/ws", websocket.Server{Handler: func(ws *websocket.Conn) {
			defer ws.Close()
			var data string
			if websocket.Message.Receive(ws, &data) == nil {
				_ = websocket.Message.Send(ws, route+":"+data)
			}
		}})
		mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
			_, _ = io.WriteString(w, route+":"+r.Header.Get("X-Bas-Test"))
		})
		return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodConnect {
				w.Header().Set("Content-Length", "0")
				w.WriteHeader(200)
				return
			}
			mux.ServeHTTP(w, r)
		}))
	}
	origin, relay := endpoint("origin"), endpoint("relay")
	defer origin.Close()
	defer relay.Close()
	var th thread
	defer th.close()
	call := func(c command) result {
		t.Helper()
		r, err := th.run(t.Context(), c)
		if err != nil {
			t.Fatalf("%s: %v", c.Op, err)
		}
		return r
	}
	call(command{Op: "settings", Proxy: relay.URL, Timeout: 5})
	call(command{Op: "setheader", Name: "X-Bas-Test", Value: "kept"})
	session := th.clients[0].session
	get := command{Op: "request", Method: "GET", URL: origin.URL}
	if call(get)["body"] != "relay:kept" {
		t.Fatal("configured route not used")
	}
	call(command{Op: "proxy"})
	if th.clients[0].session != session || call(command{Op: "content"})["body"] != "relay:kept" {
		t.Fatal("proxy change replaced the session or last response")
	}
	if call(get)["body"] != "origin:kept" {
		t.Fatal("clearing the proxy did not restore a direct route and keep headers")
	}
	call(command{Op: "proxy", Proxy: relay.URL})
	direct := get
	off := false
	direct.UseProxy = &off
	if call(direct)["body"] != "origin:kept" || call(get)["body"] != "relay:kept" {
		t.Fatal("incorrect per-request routing")
	}
	open := command{Op: "wsopen", URL: "ws" + strings.TrimPrefix(origin.URL, "http") + "/ws", Timeout: 3}
	call(open)
	background := get
	background.AsyncMode = true
	call(background)
	call(command{Op: "proxy"})
	if call(command{Op: "request", WaitAsync: true})["body"] != "relay:kept" {
		t.Fatal("a pending request lost its original route")
	}
	for _, route := range []string{"relay", "origin"} {
		if route == "origin" {
			call(open)
		}
		call(command{Op: "wssend", Body: "sample", Timeout: 3})
		if call(command{Op: "wsrecv", Timeout: 3})["body"] != route+":sample" {
			t.Fatalf("expected %s WebSocket", route)
		}
	}
}
