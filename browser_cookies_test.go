package main

import (
	"context"
	"encoding/json"
	cp "github.com/curlpro/curlpro"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestBrowserCookieImport(t *testing.T) {
	if _, err := profiles(); err != nil {
		t.Fatal(err)
	}
	v := new(client)
	defer v.close()
	if err := v.configure(command{Profile: defaultProfile, settingsFields: settingsFields{coreFields: coreFields{InsecureSkipVerify: true}}}); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(r.Header.Get("Cookie"))) }))
	defer server.Close()
	data := `{"cookies":[
        {"name":"session_id","value":"session-test","domain":"127.0.0.1","path":"/","httpOnly":true,"session":true,"expires":-1},
        {"name":"empty","value":"\"\"","domain":"127.0.0.1","path":"/","session":true},
        {"name":"same","value":"root","domain":"127.0.0.1","path":"/"},
        {"name":"same","value":"nested","domain":"127.0.0.1","path":"/nested"},
        {"name":"secure","value":"tls","domain":"127.0.0.1","path":"/","secure":true,"sameSite":"None"},
        {"name":"expired","value":"old","domain":"127.0.0.1","expires":1},
        {"name":"other","value":"isolated","domain":"other.test","path":"/"},
        {"name":"domain","value":"all","domain":".example.test","path":"/","expires":2500000000.9,"sameSite":"Lax"},
        {"name":"partition","value":"separate","domain":".example.test","path":"/","secure":true,"partitionKey":{"topLevelSite":"https://example.test","hasCrossSiteAncestor":false}}
    ]}`
	out, err := v.importBrowserCookies(command{browserCookieFields: browserCookieFields{AllCookies: true}, Page: data})
	if err != nil {
		t.Fatal(err)
	}
	if out["count"] != 8 || out["expired"] != 1 {
		t.Fatal(out)
	}
	encoded, _ := json.Marshal(out)
	if strings.Contains(string(encoded), "session-test") {
		t.Fatal("cookie value in result")
	}
	got := v.session.Cookies()
	if len(got) != 8 {
		t.Fatal(len(got))
	}
	for _, c := range got {
		if c.Name == "session_id" && (!c.HTTPOnly || !c.HostOnly || c.Expires != 0) {
			t.Fatal("lost session flags")
		}
		if c.Name == "domain" && (c.HostOnly || c.Expires != 2500000000 || c.SameSite != "Lax") {
			t.Fatal("lost domain attributes")
		}
		if c.Name == "partition" && c.Partition != "https://example.test" {
			t.Fatal("lost partition")
		}
	}
	for _, path := range []string{"/", "/nested/proof"} {
		resp, err := v.session.Do(&cp.Request{Method: "GET", URL: server.URL + path, Ctx: context.Background()})
		if err != nil {
			t.Fatal(err)
		}
		body := string(resp.Body)
		for _, value := range []string{"session_id=session-test", "empty=", "same=root", "secure=tls"} {
			if !strings.Contains(body, value) {
				t.Errorf("missing %s", value)
			}
		}
		if strings.Contains(body, "same=nested") != (path != "/") || strings.Contains(body, "other=") || strings.Contains(body, "expired=") {
			t.Fatal("wrong cookie scope")
		}
	}
	for _, bad := range []string{
		"{}", "null", "[{}]", "[] trailing",
		`[{"name":"bad","value":"hidden
","domain":"example.test"}]`,
		`[{"name":"x","domain":"example.test","partitionKey":{"hasCrossSiteAncestor":true}}]`,
	} {
		_, err := v.importBrowserCookies(command{browserCookieFields: browserCookieFields{AllCookies: true, CookieMode: "replace"}, Page: bad})
		if err == nil || strings.Contains(err.Error(), "hidden") || len(v.session.Cookies()) != 8 {
			t.Fatal("invalid import changed jar or leaked data")
		}
	}
	_, err = v.importBrowserCookies(command{browserCookieFields: browserCookieFields{AllCookies: true, CookieMode: "replace"}, Page: "[]"})
	if err != nil || len(v.session.Cookies()) != 0 {
		t.Fatal("replace with empty export failed")
	}
}
func TestBrowserCookieExpiryAndPartition(t *testing.T) {
	raw := `[{"name":"x","value":"","domain":"localhost","session":true,"expires":0,"partitionKey":"https://example.test"},{"name":"future","domain":"localhost","expires":2500000000.99}]`
	cs, expired, err := parseBrowserCookies(raw)
	if err != nil || expired != 0 || len(cs) != 2 || cs[0].Expires != 0 || cs[1].Expires <= time.Now().Unix() {
		t.Fatal("expiry conversion")
	}
	if cs[0].Partition != "https://example.test" {
		t.Fatal("string partition")
	}
}

func TestCompleteBrowserPartitions(t *testing.T) {
	if _, err := profiles(); err != nil {
		t.Fatal(err)
	}
	v := new(client)
	defer v.close()
	if err := v.configure(command{Profile: defaultProfile}); err != nil {
		t.Fatal(err)
	}
	data := `[
	{"name":"same","value":"first","domain":"a.test","secure":true,"sameSite":"None","partitionKey":{"topLevelSite":"https://a.test","hasCrossSiteAncestor":false}},
	{"name":"same","value":"nested","domain":"a.test","partitionKeyOpaque":false,"secure":true,"sameSite":"None","partitionKey":{"topLevelSite":"https://a.test","hasCrossSiteAncestor":true}},
	{"name":"same","value":"opaque-one","domain":"a.test","secure":true,"sameSite":"None","partitionKeyOpaque":true},
	{"name":"same","value":"opaque-two","domain":"a.test","secure":true,"sameSite":"None","partitionKeyOpaque":false},
	{"name":"plain","value":"kept","domain":"a.test"}]`
	out, err := v.importBrowserCookies(command{Page: data})
	if err != nil || out["count"] != 5 || out["partitioned"] != 4 || out["opaque"] != 2 {
		t.Fatalf("import: %v %v", out, err)
	}
	stored := v.session.Cookies()
	if len(stored) != 5 {
		t.Fatal("partition collision")
	}
	ids := map[string]bool{}
	for _, c := range stored {
		if c.PartitionKey == nil || c.PartitionKey.OpaqueID == "" {
			continue
		}
		if ids[c.PartitionKey.OpaqueID] {
			t.Fatal("opaque contexts merged")
		}
		ids[c.PartitionKey.OpaqueID] = true
	}
	if len(ids) != 2 {
		t.Fatal("opaque keys missing")
	}
	_, err = v.cookies(command{Op: "savecookies", Snapshot: "partition"})
	if err != nil {
		t.Fatal(err)
	}
	v.session.ClearCookies()
	_, err = v.cookies(command{Op: "restorecookies", Snapshot: "partition"})
	if err != nil || len(v.session.Cookies()) != 5 {
		t.Fatal("snapshot lost partitions", err)
	}
	for _, mode := range []string{"same-site", "cross-site", "opaque", "auto"} {
		c := coreFields{CookiePartitionMode: mode, CookiePartitionSite: "https://a.test", CookiePartitionOpaque: "owned-context"}
		k, err := c.cookiePartition()
		if err != nil || k == nil {
			t.Fatalf("context %s: %v", mode, err)
		}
	}
}
