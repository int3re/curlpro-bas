package main

import (
	"net/url"
	"testing"
)

func TestProxyAndHeaders(t *testing.T) {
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
