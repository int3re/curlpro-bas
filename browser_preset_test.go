package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	cp "github.com/curlpro/curlpro"
)

func TestPrivateBrowserPresets(t *testing.T) {
	var th thread
	defer th.close()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, r.UserAgent())
	}))
	defer server.Close()
	before, err := profiles()
	if err != nil {
		t.Fatal(err)
	}
	const label = "firefox-133-windows"
	check := func(want string) {
		t.Helper()
		v := th.clients[th.index]
		r, err := v.session.Do(&cp.Request{Method: "GET", URL: server.URL})
		if err != nil {
			t.Fatal(err)
		}
		if string(r.Body) != want || v.config.preset == nil || v.config.Profile != label || v.config.BrowserPreset != "" {
			t.Fatalf("client %d: unexpected preset", th.index)
		}
	}
	path := filepath.Join(t.TempDir(), "settings.json")
	for i, ua := range []string{"Local-1", "Local-2"} {
		th.index = i
		data := `{"profile":{"name":"` + label + `","based_on":"chrome-158-windows","headers":{"user_agent":"` + ua + `"}},"notes":["[[literal]]"]}`
		c := command{Op: "settings", Profile: "random", settingsFields: settingsFields{
			BrowserPreset: data, CustomPreset: `{"Timeout":12}`, ProfileFilePath: path}}
		reply, err := th.run(t.Context(), c)
		if err != nil || reply["profile"] != label || reply["random"] != false {
			t.Fatalf("import: %v %v", reply, err)
		}
		check(ua)
		v := th.clients[i]
		if v.config.Timeout != 12 {
			t.Fatal("client options lost")
		}
		info, err := json.Marshal(v.inspect(i))
		if err != nil || strings.Contains(string(info), ua) {
			t.Fatal("private preset included in inspection")
		}
		for _, invalid := range []string{" ", "[]", `{"name":"random","based_on":"chrome-158-windows"}`,
			`{"based_on":"absent"}`, `{"based_on":"chrome-158-windows","headers":{"order":[{"key":"authorization","value":"private-test"}]}}`} {
			current := v.session
			c.BrowserPreset = invalid
			if _, err := th.run(t.Context(), c); err == nil || strings.Contains(err.Error(), "private-test") || v.session != current {
				t.Fatal("invalid import changed active session or leaked data")
			}
		}
	}
	if data, err := os.ReadFile(path); err != nil || strings.Contains(string(data), label) || strings.Contains(string(data), "Local-") {
		t.Fatal("private profile included in settings file")
	}
	th.index = 0
	check("Local-1")
	v := th.clients[0]
	var c command
	c.ToolMode = "connections"
	if _, err := v.reset(c); err != nil {
		t.Fatal(err)
	}
	check("Local-1")
	c.ToolMode, c.Scope, c.Patch = "patch", "push", `{"Timeout":22}`
	if _, err := v.tune(c); err != nil {
		t.Fatal(err)
	}
	check("Local-1")
	c.Scope, c.Patch = "client", `{"Profile":"firefox-133-windows"}`
	if _, err := v.tune(c); err != nil || v.config.preset != nil {
		t.Fatal("built-in patch", err)
	}
	c.ToolMode = "pop"
	if _, err := v.tune(c); err != nil {
		t.Fatal(err)
	}
	check("Local-1")
	c.ToolMode, c.Selection = "custom", "profile"
	if _, err := v.reset(c); err != nil || v.config.preset != nil || v.config.Profile != defaultProfile {
		t.Fatal("profile reset", err)
	}
	th.index = 1
	check("Local-2")
	if !slices.Equal(before, cp.Profiles()) {
		t.Fatal("catalog changed")
	}
}

func TestBrowserPresetDevices(t *testing.T) {
	var th thread
	defer th.close()
	c := command{Op: "settings"}
	c.BrowserPreset = `{"name":"Private device","based_on":"chrome-158-android"}`
	c.Device = "random"
	reply, err := th.run(t.Context(), c)
	if err != nil {
		t.Fatal(err)
	}
	names := th.clients[0].config.preset.DeviceNames()
	if !slices.Contains(names, reply["device"].(string)) {
		t.Fatal("wrong device")
	}
	c.Device = names[0]
	if reply, err = th.run(t.Context(), c); err != nil || reply["device"] != names[0] {
		t.Fatal("named device", err)
	}
}
