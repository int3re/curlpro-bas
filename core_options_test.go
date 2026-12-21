package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	cp "github.com/curlpro/curlpro"
)

func decodeOptions(t *testing.T, data string) command {
	t.Helper()
	var c command
	if err := json.Unmarshal([]byte(data), &c); err != nil {
		t.Fatal(err)
	}
	return c
}

func TestCoreFields(t *testing.T) {
	c := decodeOptions(t, `{"sessionprotocol":"http1","maxidleconns":9,"idleconntimeout":40,
    "responsetimeout":11,"idletimeout":12,"expectcontinuetimeout":-1,"disablealtsvc":true,
    "disabledecompression":true,"resume":false,"cookies":false,"trustenv":true,"requestmode":"fetch",
    "headerorder":"x-first, ..., x-last","pageurl":"https://example.test/","toplevel":"https://example.test/",
    "credentials":"omit","resolve":"example.test:443=127.0.0.1:1234\nother.test=::1","resolveviaproxy":"ip",
    "localaddress":"127.0.0.1","cacheenabled":true,"cachemib":2,"device":"demo","devices":"[{\"name\":\"demo\"}]",
    "coreretries":2,"retrystatuses":"429,503","retrymethods":"get, HEAD","respectretryafter":true,
    "backoff":11,"maxbackoff":20}`)
	o := cp.DefaultOptions()
	if err := c.applyCore(&o); err != nil {
		t.Fatal(err)
	}
	if !o.ForceHTTP1 || o.HTTP3 || o.Cookies || o.Resume || !o.TrustEnv || !o.DisableAltSvc || !o.DisableDecompression ||
		o.IdleTimeout != 12*time.Second || o.ResponseTimeout != 11*time.Second || o.ExpectContinueTimeout != -time.Millisecond ||
		o.MaxIdleConns != 9 || o.IdleConnTimeout != 40*time.Second || o.LocalAddress != "127.0.0.1" ||
		o.Resolve["example.test:443"] != "127.0.0.1:1234" || o.Resolve["other.test"] != "::1" || o.ResolveViaProxy != "ip" ||
		o.Page != c.PageURL || o.TopLevel != c.TopLevel || o.Credentials != "omit" || o.Mode != "fetch" ||
		!reflect.DeepEqual(o.HeaderOrder, []string{"x-first", "...", "x-last"}) || o.Cache.MaxBytes != 2<<20 ||
		o.Devices[0].Name != o.Device || o.Device != "demo" || o.InsecureSkipVerify {
		t.Fatal("session mapping")
	}
	if !reflect.DeepEqual(o.Retry, &cp.RetryPolicy{Attempts: 2, Methods: []string{"GET", "HEAD"}, Statuses: []int{429, 503},
		Backoff: 11 * time.Millisecond, MaxBackoff: 20 * time.Millisecond, RespectRetryAfter: true}) {
		t.Fatal("retry policy")
	}
	c = command{}
	o = cp.DefaultOptions()
	if err := c.applyCore(&o); err != nil {
		t.Fatal(err)
	}
	want := cp.DefaultOptions()
	want.TrustEnv = false
	if !reflect.DeepEqual(o, want) {
		t.Fatal("legacy defaults changed")
	}
}

func TestCoreSettingsRejectMistakes(t *testing.T) {
	for _, data := range []string{
		`{"cacheenabled":true,"cachemib":-1}`, `{"cacheenabled":true,"cachedir":"//server/dir"}`,
		`{"resolve":"one=127.0.0.1\nONE=127.0.0.2"}`, `{"resolve":"example:66666=127.0.0.1"}`,
		`{"resolve":"example.test=not_an_ip"}`, `{"sessionprotocol":"missing"}`, `{"postquantum":"missing"}`,
		`{"devices":"[{}]"}`, `{"devices":"[]"}`, `{"idletimeout":3601}`, `{"expectcontinuetimeout":-2}`,
		`{"coreretries":10}`, `{"coreretries":2,"retrystatuses":"999"}`, `{"coreretries":2,"retrymethods":"oops"}`,
	} {
		c := decodeOptions(t, data)
		o := cp.DefaultOptions()
		if c.applyCore(&o) == nil {
			t.Errorf("accepted %s", data)
		}
	}
	for _, data := range []string{`{"cachedir":"test"}`, `{"trustenv":true}`, `{"insecureskipverify":true}`,
		`{"resolve":"example.test=127.0.0.1"}`, `{"ticketcache":"other"}`} {
		var c command
		if overlayPreset(&c, []byte(data)) == nil {
			t.Errorf("accepted %s in portable preset", data)
		}
	}
}

func TestCorePerRequest(t *testing.T) {
	c := decodeOptions(t, `{"decompress":"false","profileheaders":"true","preflight":"inherit","totaltimeout":20,
        "idletimeout":3,"redirectlimit":7,"newconnection":true,"cachemode":"no-store","requestmode":"fetch",
        "pageurl":"http://example.test/page","toplevel":"http://example.test/","resource":"script",
        "crossorigin":"anonymous","credentials":"omit","localaddress":"127.0.0.1","headerorder":"Accept,..."}`)
	var r cp.Request
	if err := c.requestOverrides(&r); err != nil {
		t.Fatal(err)
	}
	if *r.Decompress || !*r.DefaultHeaders || r.Preflight != nil || !r.NewConnection || *r.MaxRedirects != 7 ||
		*r.Timeout != 20*time.Second || *r.IdleTimeout != 3*time.Second || *r.Page != c.PageURL ||
		*r.TopLevel != c.TopLevel || r.LocalAddress != c.LocalAddress || r.CrossOrigin != "anonymous" ||
		r.Resource != "script" || r.Credentials != "omit" || r.Mode != "fetch" || r.CacheMode != "no-store" ||
		len(r.HeaderOrder) != 2 {
		t.Fatal("request overrides")
	}
	c = decodeOptions(t, `{"inheritlimits":true,"follow":true,"connecttimeout":5,"responsetimeout":60}`)
	r = cp.Request{}
	if applyRequestOptions(&r, c) != nil || c.requestOverrides(&r) != nil ||
		r.ConnectTimeout != nil || r.ResponseTimeout != nil || r.FollowRedirects != nil {
		t.Fatal("did not inherit client settings")
	}
	for _, data := range []string{`{"decompress":"?"}`, `{"preflight":"1"}`, `{"redirectlimit":500}`, `{"totaltimeout":3601}`} {
		if decodeOptions(t, data).requestOverrides(&r) == nil {
			t.Errorf("accepted %s", data)
		}
	}
}

func TestCoreLocalHTTP(t *testing.T) {
	var cacheHits, retries atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/cached":
			w.Header().Set("Cache-Control", "public, max-age=3600")
			fmt.Fprint(w, cacheHits.Add(1))
		case "/retry":
			if retries.Add(1) == 1 {
				w.WriteHeader(503)
				return
			}
			fmt.Fprint(w, "ready")
		case "/cookie":
			http.SetCookie(w, &http.Cookie{Name: "test", Value: "one"})
			fmt.Fprint(w, r.Header.Get("Cookie"))
		case "/go":
			http.Redirect(w, r, "/retry", 302)
		}
	}))
	defer s.Close()
	var th thread
	defer th.close()
	c := decodeOptions(t, `{"op":"settings","sessionprotocol":"http1","cookies":false,
        "cacheenabled":true,"cachemib":4,"coreretries":2,"retrymethods":"GET","retrystatuses":"503",
        "backoff":1,"redirects":false,"resolve":"local.test=127.0.0.1","localaddress":"127.0.0.1"}`)
	c.CacheDir = filepath.Join(t.TempDir(), "cache")
	if _, err := th.run(context.Background(), c); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(c.CacheDir); err != nil {
		t.Fatal(err)
	}
	req := decodeOptions(t, `{"op":"request","method":"GET","usecookies":true,"follow":true,"inheritlimits":true,"rollback":true}`)
	get := func(path string) result {
		t.Helper()
		req.URL = strings.Replace(s.URL, "127.0.0.1", "local.test", 1) + path
		out, err := th.run(context.Background(), req)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	if get("/go")["status"] != 302 {
		t.Fatal("redirect policy ignored")
	}
	if get("/retry")["body"] != "ready" || retries.Load() != 2 {
		t.Fatal("retry policy ignored")
	}
	if get("/cookie")["body"] != "" || get("/cookie")["body"] != "" {
		t.Fatal("cookies not disabled")
	}
	if get("/cached")["body"] != "1" || get("/cached")["body"] != "1" || cacheHits.Load() != 1 {
		t.Fatal("disk cache miss")
	}
	req.CacheMode = "no-store"
	if get("/cached")["body"] != "2" {
		t.Fatal("cache override ignored")
	}
}
