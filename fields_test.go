package main

import (
	"net/url"
	"testing"
)

func TestProxyAndHeaders(t *testing.T) {
	if addr, err := proxyAddress(command{Proxy: "127.0.0.1:8080", ProxyType: "SOCKS5A"}); err != nil || addr != "socks5h://127.0.0.1:8080" {
		t.Fatal(addr, err)
	}
	changes, drop, err := headerEdits("X-Drop: a\r\nx-drop:\nX-Blank;\nX-Test: hello:world")
	if err != nil || len(changes) != 2 || len(drop) != 1 || drop[0] != "X-Drop" || changes["X-Test"] != "hello:world" {
		t.Fatal(changes, drop, err)
	}
	if v, ok := changes["X-Blank"]; !ok || v != "" {
		t.Fatal("empty header lost")
	}
	if _, _, err := headerEdits("X-Drop:\ninvalid"); err == nil {
		t.Fatal("invalid header line accepted")
	}
	addr, err := proxyAddress(command{Proxy: "127.0.0.1:8080", ProxyType: "socks5", ProxyLogin: "A@B", ProxyPassword: "a:b /+"})
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(addr)
	if err != nil {
		t.Fatal(err)
	}
	pwd, ok := u.User.Password()
	if u.Scheme != "socks5" || u.User.Username() != "A@B" || !ok || pwd != "a:b /+" {
		t.Fatal("proxy fields changed")
	}
	if _, err := proxyAddress(command{Proxy: "ftp://invalid"}); err == nil {
		t.Fatal("invalid proxy accepted")
	}
	h, err := parseHeaders("X-Example: test\r\nX-Second: a:b")
	if err != nil || h["X-Second"] != "a:b" || h["X-Example"] != "test" {
		t.Fatal(h, err)
	}
	if _, err := parseHeaders("X-Test: ok\ninvalid"); err == nil {
		t.Fatal("partially invalid header list accepted")
	}
}
