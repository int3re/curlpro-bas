package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestHintPrivacyRequests(t *testing.T) {
	for _, tc := range []struct {
		name, settings string
		optOut         bool
	}{
		{"existing-project", "{}", false},
		{"enabled", "{\"usechromehints\":true}", false},
		{"disabled", "{\"usechromehints\":false}", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var optional, baseline, redirected atomic.Bool
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Sec-CH-UA") != "" && r.Header.Get("Sec-CH-UA-Platform") != "" {
					baseline.Store(true)
				}
				for key := range r.Header {
					switch strings.ToLower(key) {
					case "sec-ch-ua-platform-version", "sec-ch-ua-arch", "sec-ch-device-memory", "dpr", "rtt":
						optional.Store(true)
					}
				}
				switch r.URL.Path {
				case "/opt-in":
					w.Header().Set("Accept-CH", "Sec-CH-UA-Platform-Version, Sec-CH-UA-Arch, Sec-CH-Device-Memory, DPR, RTT")
					w.Header().Set("Critical-CH", "Sec-CH-UA-Platform-Version")
				case "/redirect":
					http.Redirect(w, r, "/end", http.StatusFound)
				case "/end":
					redirected.Store(true)
				}
			}))
			defer server.Close()
			var th thread
			defer th.close()
			var settings command
			if err := json.Unmarshal([]byte(tc.settings), &settings); err != nil {
				t.Fatal(err)
			}
			settings.Op = "settings"
			settings.CACert = testPEM(t, t.TempDir(), "server.pem", "CERTIFICATE", server.Certificate().Raw)
			settings.Timeout = 5
			if _, err := th.run(t.Context(), settings); err != nil {
				t.Fatal(err)
			}
			yes, no := true, false
			for _, path := range []string{"/opt-in", "/redirect"} {
				out, err := th.run(t.Context(), command{Op: "request", Method: "GET", URL: server.URL + path, Follow: &yes, UseHeaders: &no})
				if err != nil || out["status"] != 200 {
					t.Fatalf("%s returned %v, %v", path, out["status"], err)
				}
			}
			if !redirected.Load() || !baseline.Load() {
				t.Fatal("expected redirect and ordinary profile headers on loopback")
			}
			if optional.Load() == tc.optOut {
				t.Fatalf("unexpected optional hints after Accept-CH: sent=%v", optional.Load())
			}
		})
	}
}

func TestHintPrivacyPresets(t *testing.T) {
	off := false
	c := command{settingsFields: settingsFields{UseChromeHints: &off}}
	if err := overlayPreset(&c, []byte("{\"UseChromeHints\":true}")); err != nil || c.UseChromeHints == nil || *c.UseChromeHints || off {
		t.Fatal("a preset must never override an explicit opt-out")
	}
	data, err := json.Marshal(profileOf(c))
	if err != nil {
		t.Fatal(err)
	}
	var restored command
	if err := overlayPreset(&restored, data); err != nil || restored.UseChromeHints == nil || *restored.UseChromeHints {
		t.Fatalf("privacy choice lost on preset round trip: %v", err)
	}
}
