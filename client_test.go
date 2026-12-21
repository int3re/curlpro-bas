package main

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestVersions(t *testing.T) {
	for _, tc := range []struct {
		tag, installed string
		want, bad      bool
	}{
		{"v1.0.0", "1.0", false, false},
		{"v1.10.0", "1.9", true, false},
		{"v1.1.0", "2.0", false, false},
		{"v2.0.0", "1.99", true, false},
		{"../unknown", "1.0", false, true},
		{"v1.1.0-beta", "1.0", false, true},
	} {
		got, err := newer(tc.tag, tc.installed)
		if got != tc.want || (err != nil) != tc.bad {
			t.Fatalf("%v: %v %v", tc, got, err)
		}
	}
}

type fakeAPI struct{ t *testing.T }

func (a fakeAPI) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.URL.String() != "https://api.github.com/repos/int3re/curlpro-bas/releases/latest" || len(req.Header) != 0 {
		a.t.Fatal("unexpected update request")
	}
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"tag_name":"v1.12.0","html_url":"wrong"}`))}, nil
}

func TestUpdateAction(t *testing.T) {
	original, installed := http.DefaultTransport, version
	defer func() { http.DefaultTransport = original; version = installed }()
	http.DefaultTransport = fakeAPI{t}
	version = "1.11"
	out, err := checkUpdate(context.Background())
	if err != nil || out["available"] != true || out["link"] != "https://github.com/int3re/curlpro-bas/releases/tag/v1.12.0" {
		t.Fatalf("%v %v", out, err)
	}
}
